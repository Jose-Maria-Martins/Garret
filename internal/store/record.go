package store

import (
	"database/sql"
	"time"
)

// Step is one derived event with the columns the pages need.
type Step struct {
	ID, RawID                                     int64
	TS                                            time.Time
	Agent, SessionID, Cwd, Phase, Kind            string
	ToolName, Target, Domain                      string
	OK                                            *bool
	DurationMS                                    *int64
	ToolUseID, PromptID, Mode, AgentID, AgentType string
	SpawnedID, MCPSource                          string
	Partial                                       bool
}

// Steps returns every event, oldest first.
func (s *Store) Steps() ([]Step, error) {
	rows, err := s.db.Query(`SELECT id, raw_id, ts, agent, session_id, cwd, phase, kind, tool_name, target, domain, ok, duration_ms,
tool_use_id, prompt_id, mode, agent_id, agent_type, spawned_id, mcp_source, partial FROM events ORDER BY ts, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Step
	for rows.Next() {
		var r Step
		var ts string
		var ok, d sql.NullInt64
		if err := rows.Scan(&r.ID, &r.RawID, &ts, &r.Agent, &r.SessionID, &r.Cwd, &r.Phase, &r.Kind, &r.ToolName, &r.Target, &r.Domain, &ok, &d,
			&r.ToolUseID, &r.PromptID, &r.Mode, &r.AgentID, &r.AgentType, &r.SpawnedID, &r.MCPSource, &r.Partial); err != nil {
			return nil, err
		}
		r.TS, _ = time.Parse(TimeFormat, ts)
		if ok.Valid {
			b := ok.Int64 != 0
			r.OK = &b
		}
		if d.Valid {
			r.DurationMS = &d.Int64
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// SearchPaths returns, by raw row id, the folder each Glob and Grep call searched.
func (s *Store) SearchPaths() (map[int64]string, error) {
	rows, err := s.db.Query(`SELECT e.raw_id, CASE WHEN json_valid(r.payload) THEN json_extract(r.payload,'$.tool_input.path') END
FROM events e JOIN events_raw r ON r.id = e.raw_id WHERE e.tool_name IN ('Glob','Grep')`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]string{}
	for rows.Next() {
		var id int64
		var path sql.NullString
		if err := rows.Scan(&id, &path); err != nil {
			return nil, err
		}
		out[id] = path.String
	}
	return out, rows.Err()
}

// HookMeta returns the title and starting model of every session, as SessionMeta does,
// but reads only the raw rows that events points at.
func (s *Store) HookMeta() (map[string]SessionMeta, error) {
	rows, err := s.db.Query(`SELECT e.session_id, e.kind,
CASE WHEN json_valid(r.payload) THEN json_extract(r.payload,'$.session_title') END,
CASE WHEN json_valid(r.payload) THEN json_extract(r.payload,'$.model') END
FROM events e JOIN events_raw r ON r.id = e.raw_id
WHERE e.agent = 'claude-code' AND e.kind IN ('session_start','prompt','app_message') ORDER BY e.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]SessionMeta{}
	for rows.Next() {
		var id, kind string
		var title, model sql.NullString
		if err := rows.Scan(&id, &kind, &title, &model); err != nil {
			return nil, err
		}
		m := out[id]
		if title.String != "" {
			m.Title = title.String
		}
		if kind == "session_start" && model.String != "" {
			m.Model = model.String
		}
		out[id] = m
	}
	return out, rows.Err()
}

// Request is one model request.
type Request struct {
	TS                                      time.Time
	SessionID, AgentID, PromptID, Service   string
	Model, Effort, Source                   string
	CostUSD                                 float64
	Input, Output, CacheRead, CacheCreation int64
	DurationMS                              int64
}

// RequestsSince returns the model requests from a time on, oldest first.
func (s *Store) RequestsSince(from time.Time) ([]Request, error) {
	rows, err := s.db.Query(`SELECT ts, session_id, agent_id, prompt_id, service, model, effort, query_source, cost_usd,
input_tokens, output_tokens, cache_read_tokens, cache_creation_tokens, duration_ms FROM api_requests WHERE ts >= ? ORDER BY ts, id`, FormatTime(from))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Request
	for rows.Next() {
		var r Request
		var ts string
		if err := rows.Scan(&ts, &r.SessionID, &r.AgentID, &r.PromptID, &r.Service, &r.Model, &r.Effort, &r.Source, &r.CostUSD,
			&r.Input, &r.Output, &r.CacheRead, &r.CacheCreation, &r.DurationMS); err != nil {
			return nil, err
		}
		r.TS, _ = time.Parse(TimeFormat, ts)
		out = append(out, r)
	}
	return out, rows.Err()
}

// InventoryRow is one stored inventory, or a link to an identical earlier one.
type InventoryRow struct {
	ID      int64
	At      time.Time
	Payload string
}

// Inventories returns every inventory row, oldest first.
func (s *Store) Inventories() ([]InventoryRow, error) {
	rows, err := s.db.Query(`SELECT id, received_at, payload FROM events_raw WHERE agent='inventory' ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []InventoryRow
	for rows.Next() {
		var r InventoryRow
		var ts string
		if err := rows.Scan(&r.ID, &ts, &r.Payload); err != nil {
			return nil, err
		}
		r.At, _ = time.Parse(TimeFormat, ts)
		out = append(out, r)
	}
	return out, rows.Err()
}

// Looks returns the ids of the finds marked as fine.
func (s *Store) Looks() ([]string, error) {
	rows, err := s.db.Query(`SELECT id FROM looks ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// SetLook marks a find as fine, or puts it back.
func (s *Store) SetLook(id string, fine bool, at time.Time) error {
	var err error
	if fine {
		_, err = s.db.Exec(`INSERT OR IGNORE INTO looks(id, at) VALUES(?,?)`, id, FormatTime(at))
	} else {
		_, err = s.db.Exec(`DELETE FROM looks WHERE id=?`, id)
	}
	return err
}

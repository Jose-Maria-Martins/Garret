package store

import (
	"database/sql"
	"time"
)

// EventsForSession returns every event of one session over all time, oldest first.
func (s *Store) EventsForSession(id string) ([]Row, error) {
	rows, err := s.db.Query(`SELECT id, raw_id, ts, agent, session_id, cwd, phase, kind, tool_name, target, domain, ok, bytes_in, bytes_out, duration_ms
FROM events WHERE session_id = ? ORDER BY ts, id`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanRows(rows)
}

// UsageForSession sums the model requests of one session over all time, per model and
// agent name.
func (s *Store) UsageForSession(id string) ([]UsageRow, error) {
	rows, err := s.db.Query(`SELECT session_id, model, agent_name, MAX(service), COUNT(*), SUM(cost_usd), SUM(input_tokens), SUM(output_tokens), SUM(cache_read_tokens), SUM(cache_creation_tokens)
FROM api_requests WHERE session_id = ? GROUP BY session_id, model, agent_name ORDER BY model, agent_name`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []UsageRow
	for rows.Next() {
		var u UsageRow
		if err := rows.Scan(&u.SessionID, &u.Model, &u.AgentName, &u.Service, &u.Requests, &u.CostUSD, &u.InputTokens, &u.OutputTokens, &u.CacheReadTokens, &u.CacheCreationTokens); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

// Span is the first and last event time of one session, over all time.
type Span struct {
	Start string
	End   string
}

// SessionSpans returns the true first and last event time of every session that has an
// event with from <= ts < to.
func (s *Store) SessionSpans(from, to time.Time) (map[string]Span, error) {
	rows, err := s.db.Query(`SELECT session_id, MIN(ts), MAX(ts) FROM events
WHERE session_id IN (SELECT DISTINCT session_id FROM events WHERE ts >= ? AND ts < ?)
GROUP BY session_id`, FormatTime(from), FormatTime(to))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]Span{}
	for rows.Next() {
		var id string
		var sp Span
		if err := rows.Scan(&id, &sp.Start, &sp.End); err != nil {
			return nil, err
		}
		out[id] = sp
	}
	return out, rows.Err()
}

// FirstSeenDomains returns, for every domain fetched or named in a shell command, the
// time it was first seen.
func (s *Store) FirstSeenDomains() (map[string]string, error) {
	return s.firstSeen(`SELECT domain, MIN(ts) FROM events WHERE domain <> '' AND kind IN ('web_fetch','shell') GROUP BY domain`)
}

// FirstSeenFiles returns, for every file an agent read or wrote, the time it was first
// seen. Glob and Grep targets are patterns, not files.
func (s *Store) FirstSeenFiles() (map[string]string, error) {
	return s.firstSeen(`SELECT target, MIN(ts) FROM events WHERE target <> '' AND kind IN ('file_read','file_write') AND tool_name NOT IN ('Glob','Grep') GROUP BY target`)
}

func (s *Store) firstSeen(query string) (map[string]string, error) {
	rows, err := s.db.Query(query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var name, ts string
		if err := rows.Scan(&name, &ts); err != nil {
			return nil, err
		}
		out[name] = ts
	}
	return out, rows.Err()
}

// LastEventOfKind returns the time of the newest event of one kind, or "".
func (s *Store) LastEventOfKind(kind string) (string, error) {
	var ts sql.NullString
	if err := s.db.QueryRow(`SELECT MAX(ts) FROM events WHERE kind = ?`, kind).Scan(&ts); err != nil {
		return "", err
	}
	return ts.String, nil
}

// NewestInventory returns the payload of the newest stored inventory, following a
// same_as link, or "" if there is none.
func (s *Store) NewestInventory() (string, error) {
	var id int64
	err := s.db.QueryRow(`SELECT id FROM events_raw WHERE agent='inventory' ORDER BY id DESC LIMIT 1`).Scan(&id)
	if err == sql.ErrNoRows {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return s.resolveInventory(id)
}

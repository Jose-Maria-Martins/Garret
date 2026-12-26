package store

import "time"

// The queries only Agents Wrapped needs. All of them read.

// Stamp says how much is stored for a span of time. It changes when events or model
// requests of that span are added or removed.
type Stamp struct {
	Events, LastEvent, Requests, LastRequest int64
}

// StampBetween counts the events and model requests with from <= ts < to.
func (s *Store) StampBetween(from, to time.Time) (Stamp, error) {
	var x Stamp
	lo, hi := FormatTime(from), FormatTime(to)
	if err := s.db.QueryRow(`SELECT COUNT(*), COALESCE(MAX(id),0) FROM events WHERE ts >= ? AND ts < ?`, lo, hi).Scan(&x.Events, &x.LastEvent); err != nil {
		return x, err
	}
	err := s.db.QueryRow(`SELECT COUNT(*), COALESCE(MAX(id),0) FROM api_requests WHERE ts >= ? AND ts < ?`, lo, hi).Scan(&x.Requests, &x.LastRequest)
	return x, err
}

// AgentIDsBetween returns, by event id, the subagent that made each event with
// from <= ts < to. Events of the main loop are left out.
func (s *Store) AgentIDsBetween(from, to time.Time) (map[int64]string, error) {
	rows, err := s.db.Query(`SELECT id, agent_id FROM events WHERE ts >= ? AND ts < ? AND agent_id <> ''`, FormatTime(from), FormatTime(to))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]string{}
	for rows.Next() {
		var id int64
		var agent string
		if err := rows.Scan(&id, &agent); err != nil {
			return nil, err
		}
		out[id] = agent
	}
	return out, rows.Err()
}

// RequestCost is the cost of one model request.
type RequestCost struct {
	TS              time.Time
	PromptID, Model string
	CostUSD         float64
}

// RequestCostsBetween returns the cost of each model request with from <= ts < to.
func (s *Store) RequestCostsBetween(from, to time.Time) ([]RequestCost, error) {
	rows, err := s.db.Query(`SELECT ts, prompt_id, model, cost_usd FROM api_requests WHERE ts >= ? AND ts < ? ORDER BY ts, id`, FormatTime(from), FormatTime(to))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []RequestCost
	for rows.Next() {
		var r RequestCost
		var ts string
		if err := rows.Scan(&ts, &r.PromptID, &r.Model, &r.CostUSD); err != nil {
			return nil, err
		}
		r.TS, _ = time.Parse(TimeFormat, ts)
		out = append(out, r)
	}
	return out, rows.Err()
}

// FirstToolUses returns when each tool was first used.
func (s *Store) FirstToolUses() (map[string]time.Time, error) {
	return s.firstUses(`SELECT tool_name, MIN(ts) FROM events WHERE tool_name <> '' GROUP BY tool_name`)
}

// FirstModelUses returns when each model was first asked.
func (s *Store) FirstModelUses() (map[string]time.Time, error) {
	return s.firstUses(`SELECT model, MIN(ts) FROM api_requests GROUP BY model`)
}

func (s *Store) firstUses(query string) (map[string]time.Time, error) {
	rows, err := s.db.Query(query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]time.Time{}
	for rows.Next() {
		var name, ts string
		if err := rows.Scan(&name, &ts); err != nil {
			return nil, err
		}
		out[name], _ = time.Parse(TimeFormat, ts)
	}
	return out, rows.Err()
}

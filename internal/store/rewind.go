package store

import (
	"database/sql"
	"encoding/json"
	"strings"
	"time"
)

// FirstEvent returns the time of the oldest event, or the zero time when there is none.
func (s *Store) FirstEvent() (time.Time, error) {
	var ts sql.NullString
	if err := s.db.QueryRow(`SELECT MIN(ts) FROM events`).Scan(&ts); err != nil {
		return time.Time{}, err
	}
	if !ts.Valid {
		return time.Time{}, nil
	}
	return time.Parse(TimeFormat, ts.String)
}

// FirstFolders returns the first folder recorded for each session.
func (s *Store) FirstFolders() (map[string]string, error) {
	// With MIN, SQLite takes cwd from the row that holds the minimum.
	rows, err := s.db.Query(`SELECT session_id, cwd, MIN(ts) FROM events WHERE session_id != '' AND cwd != '' GROUP BY session_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var id, cwd, ts string
		if err := rows.Scan(&id, &cwd, &ts); err != nil {
			return nil, err
		}
		out[id] = cwd
	}
	return out, rows.Err()
}

// PayloadCounts are numbers read out of stored hook payloads. Only counts and skill
// names leave this package, never any payload text.
type PayloadCounts struct {
	Lines       int            // lines written by Write, Edit and MultiEdit calls
	Screenshots int            // calls that took a screenshot
	Skills      map[string]int // uses per skill name, from Skill calls
}

// PayloadCountsBetween reads the payloads of finished tool calls with from <= ts < to.
func (s *Store) PayloadCountsBetween(from, to time.Time) (PayloadCounts, error) {
	out := PayloadCounts{Skills: map[string]int{}}
	rows, err := s.db.Query(`SELECT e.kind, e.tool_name, e.phase, r.payload
FROM events e JOIN events_raw r ON r.id = e.raw_id
WHERE e.ts >= ? AND e.ts < ? AND e.phase IN ('after','failed') AND e.tool_name <> ''
AND (e.kind = 'file_write' OR e.tool_name = 'Skill' OR e.tool_name LIKE '%screenshot%' OR r.payload LIKE '%screenshot%')`,
		FormatTime(from), FormatTime(to))
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var kind, tool, phase, payload string
		if err := rows.Scan(&kind, &tool, &phase, &payload); err != nil {
			return out, err
		}
		lines, shots, skill := countPayload(kind, tool, phase, []byte(payload))
		out.Lines += lines
		out.Screenshots += shots
		if skill != "" {
			out.Skills[skill]++
		}
	}
	return out, rows.Err()
}

// countPayload counts, for one finished tool call, the lines it wrote, the screenshots
// it took (0 or 1) and the skill it used. It keeps no text.
func countPayload(kind, tool, phase string, payload []byte) (lines, shots int, skill string) {
	var p struct {
		ToolInput struct {
			Content   *string `json:"content"`
			NewString *string `json:"new_string"`
			Edits     []struct {
				NewString *string `json:"new_string"`
			} `json:"edits"`
			Action  string `json:"action"`
			Skill   string `json:"skill"`
			Actions []struct {
				Action string `json:"action"`
				Input  struct {
					Action string `json:"action"`
				} `json:"input"`
			} `json:"actions"`
		} `json:"tool_input"`
	}
	_ = json.Unmarshal(payload, &p)
	in := p.ToolInput
	if kind == "file_write" && phase == "after" {
		for _, s := range []*string{in.Content, in.NewString} {
			if s != nil {
				lines += countLines(*s)
			}
		}
		for _, e := range in.Edits {
			if e.NewString != nil {
				lines += countLines(*e.NewString)
			}
		}
	}
	if strings.Contains(strings.ToLower(tool), "screenshot") || in.Action == "screenshot" {
		shots = 1
	}
	for _, a := range in.Actions {
		if a.Action == "screenshot" || a.Input.Action == "screenshot" {
			shots++
		}
	}
	if tool == "Skill" {
		skill = in.Skill
	}
	return lines, shots, skill
}

// countLines counts newline-separated lines; a final newline does not start a new one.
func countLines(s string) int {
	if s == "" {
		return 0
	}
	n := strings.Count(s, "\n")
	if !strings.HasSuffix(s, "\n") {
		n++
	}
	return n
}

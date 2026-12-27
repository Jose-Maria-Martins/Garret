// Package store keeps the SQLite database: raw payloads and derived events.
package store

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Jose-Maria-Martins/Garret/internal/adapter"
	"github.com/Jose-Maria-Martins/Garret/internal/telemetry"
	_ "modernc.org/sqlite"
)

// TimeFormat is RFC 3339 in UTC with milliseconds. It sorts as text.
const TimeFormat = "2006-01-02T15:04:05.000Z"

const schema = `
CREATE TABLE IF NOT EXISTS events_raw (
  id INTEGER PRIMARY KEY,
  received_at TEXT NOT NULL,
  agent TEXT NOT NULL,
  payload TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS events (
  id INTEGER PRIMARY KEY,
  raw_id INTEGER NOT NULL,
  ts TEXT NOT NULL,
  agent TEXT NOT NULL,
  session_id TEXT NOT NULL DEFAULT '',
  cwd TEXT NOT NULL DEFAULT '',
  phase TEXT NOT NULL,
  kind TEXT NOT NULL,
  tool_name TEXT NOT NULL DEFAULT '',
  target TEXT NOT NULL DEFAULT '',
  domain TEXT NOT NULL DEFAULT '',
  ok INTEGER,
  bytes_in INTEGER,
  bytes_out INTEGER,
  duration_ms INTEGER
);
CREATE TABLE IF NOT EXISTS looks (
  id TEXT PRIMARY KEY,
  at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS toolbox (
  kind TEXT NOT NULL,
  scope TEXT NOT NULL,
  place TEXT NOT NULL,
  path TEXT NOT NULL,
  project TEXT NOT NULL,
  name TEXT NOT NULL,
  descr TEXT NOT NULL,
  only_you INTEGER NOT NULL,
  model TEXT NOT NULL,
  effort TEXT NOT NULL,
  tools TEXT,
  files INTEGER NOT NULL,
  scripts INTEGER NOT NULL,
  newest INTEGER NOT NULL,
  fingerprint TEXT NOT NULL,
  stamp TEXT NOT NULL,
  partly INTEGER NOT NULL,
  removed INTEGER NOT NULL,
  signs TEXT NOT NULL,
  first INTEGER NOT NULL,
  changed INTEGER NOT NULL,
  checked INTEGER NOT NULL,
  PRIMARY KEY (kind, scope, place, path)
);
CREATE INDEX IF NOT EXISTS events_ts ON events(ts);
CREATE INDEX IF NOT EXISTS events_session ON events(session_id);
CREATE INDEX IF NOT EXISTS events_raw_agent ON events_raw(agent, id);
CREATE TABLE IF NOT EXISTS telemetry (
  id INTEGER PRIMARY KEY,
  received_at TEXT NOT NULL,
  ts TEXT NOT NULL,
  name TEXT NOT NULL DEFAULT '',
  session_id TEXT NOT NULL DEFAULT '',
  service TEXT NOT NULL DEFAULT '',
  attrs TEXT NOT NULL DEFAULT '{}'
);
CREATE INDEX IF NOT EXISTS telemetry_received ON telemetry(received_at);
CREATE TABLE IF NOT EXISTS api_requests (
  id INTEGER PRIMARY KEY,
  telemetry_id INTEGER NOT NULL,
  ts TEXT NOT NULL,
  session_id TEXT NOT NULL DEFAULT '',
  service TEXT NOT NULL DEFAULT '',
  model TEXT NOT NULL DEFAULT '',
  cost_usd REAL NOT NULL DEFAULT 0,
  input_tokens INTEGER NOT NULL DEFAULT 0,
  output_tokens INTEGER NOT NULL DEFAULT 0,
  cache_read_tokens INTEGER NOT NULL DEFAULT 0,
  cache_creation_tokens INTEGER NOT NULL DEFAULT 0,
  duration_ms INTEGER NOT NULL DEFAULT 0,
  query_source TEXT NOT NULL DEFAULT '',
  speed TEXT NOT NULL DEFAULT '',
  effort TEXT NOT NULL DEFAULT '',
  agent_name TEXT NOT NULL DEFAULT '',
  prompt_id TEXT NOT NULL DEFAULT '',
  request_id TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS api_requests_ts ON api_requests(ts);
CREATE INDEX IF NOT EXISTS api_requests_session ON api_requests(session_id);
CREATE UNIQUE INDEX IF NOT EXISTS api_requests_request ON api_requests(request_id) WHERE request_id <> '';
`

// added lists the columns that came after the first schema. Open adds the missing ones;
// the rows already there get their values from Migrate.
var added = []struct{ table, column, def string }{
	{"events", "tool_use_id", "TEXT NOT NULL DEFAULT ''"},
	{"events", "prompt_id", "TEXT NOT NULL DEFAULT ''"},
	{"events", "mode", "TEXT NOT NULL DEFAULT ''"},
	{"events", "agent_id", "TEXT NOT NULL DEFAULT ''"},
	{"events", "agent_type", "TEXT NOT NULL DEFAULT ''"},
	{"events", "spawned_id", "TEXT NOT NULL DEFAULT ''"},
	{"events", "mcp_name", "TEXT NOT NULL DEFAULT ''"},
	{"events", "mcp_source", "TEXT NOT NULL DEFAULT ''"},
	{"events", "partial", "INTEGER NOT NULL DEFAULT 0"},
	{"api_requests", "agent_id", "TEXT NOT NULL DEFAULT ''"},
}

func addColumns(db *sql.DB) error {
	for _, c := range added {
		var n int
		if err := db.QueryRow(`SELECT COUNT(*) FROM pragma_table_info(?) WHERE name=?`, c.table, c.column).Scan(&n); err != nil {
			return err
		}
		if n > 0 {
			continue
		}
		_, err := db.Exec(`ALTER TABLE ` + c.table + ` ADD COLUMN ` + c.column + ` ` + c.def)
		// Two commands may open an old database at once; the other one won.
		if err != nil && !strings.Contains(err.Error(), "duplicate column") {
			return err
		}
	}
	return nil
}

// Store is the database handle.
type Store struct {
	db   *sql.DB
	path string
}

// Open creates the data folder and database if needed and returns a Store.
// Unix modes are set (0700 folder, 0600 file); on Windows they are advisory.
func Open(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	_ = os.Chmod(dir, 0o700)
	path := filepath.Join(dir, "garret.db")
	if f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600); err == nil {
		f.Close()
	}
	_ = os.Chmod(path, 0o600)
	dsn := path + "?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=synchronous(NORMAL)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	// A database with no table yet is new, and has nothing to migrate.
	var tables int
	err = db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type='table'`).Scan(&tables)
	if err == nil {
		_, err = db.Exec(schema)
	}
	if err == nil {
		err = addColumns(db)
	}
	if err == nil && tables == 0 {
		_, err = db.Exec(fmt.Sprintf(`PRAGMA user_version = %d`, schemaVersion))
	}
	if err != nil {
		db.Close()
		return nil, err
	}
	return &Store{db: db, path: path}, nil
}

// Close closes the database.
func (s *Store) Close() error { return s.db.Close() }

// FormatTime formats t as stored.
func FormatTime(t time.Time) string { return t.UTC().Format(TimeFormat) }

// InsertRaw stores one payload exactly as received.
func (s *Store) InsertRaw(agent string, receivedAt time.Time, payload []byte) (int64, error) {
	res, err := s.db.Exec(`INSERT INTO events_raw(received_at, agent, payload) VALUES(?,?,?)`,
		FormatTime(receivedAt), agent, string(payload))
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// InsertEvents stores derived events for one raw row.
func (s *Store) InsertEvents(rawID int64, evs []adapter.Event) error {
	if len(evs) == 0 {
		return nil
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := insertEvents(tx, rawID, evs); err != nil {
		return err
	}
	return tx.Commit()
}

func insertEvents(tx *sql.Tx, rawID int64, evs []adapter.Event) error {
	for _, e := range evs {
		var ok any
		if e.OK != nil {
			if *e.OK {
				ok = 1
			} else {
				ok = 0
			}
		}
		_, err := tx.Exec(`INSERT INTO events(raw_id, ts, agent, session_id, cwd, phase, kind, tool_name, target, domain, ok, bytes_in, bytes_out, duration_ms,
tool_use_id, prompt_id, mode, agent_id, agent_type, spawned_id, mcp_name, mcp_source, partial)
VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
			rawID, FormatTime(e.TS), e.Agent, e.SessionID, e.Cwd, e.Phase, e.Kind, e.ToolName, e.Target, e.Domain,
			ok, ptr(e.BytesIn), ptr(e.BytesOut), ptr(e.DurationMS),
			e.ToolUseID, e.PromptID, e.Mode, e.AgentID, e.AgentType, e.SpawnedID, e.MCPName, e.MCPSource, e.Partial)
		if err != nil {
			return err
		}
	}
	return nil
}

func ptr(p *int64) any {
	if p == nil {
		return nil
	}
	return *p
}

// Raw is one stored payload.
type Raw struct {
	ID         int64
	ReceivedAt time.Time
	Agent      string
	Payload    string
}

// GetRaw returns one raw row.
func (s *Store) GetRaw(id int64) (Raw, error) {
	var r Raw
	var ts string
	err := s.db.QueryRow(`SELECT id, received_at, agent, payload FROM events_raw WHERE id=?`, id).Scan(&r.ID, &ts, &r.Agent, &r.Payload)
	if err != nil {
		return r, err
	}
	r.ReceivedAt, _ = time.Parse(TimeFormat, ts)
	return r, nil
}

// Totals are whole-database counts.
type Totals struct {
	Raw       int64  `json:"raw_events"`
	Events    int64  `json:"events"`
	LastEvent string `json:"last_event"`
	// FirstEvent is the time of the oldest event, or "".
	FirstEvent string `json:"first_event"`
	// LastTelemetry is when the last telemetry record arrived, or "".
	LastTelemetry string `json:"last_telemetry"`
	// CoworkSessions is the number of distinct Cowork sessions recorded, and LastCowork the
	// time of the newest Cowork row (or "").
	CoworkSessions int    `json:"cowork_sessions"`
	LastCowork     string `json:"last_cowork"`
}

// Totals returns counts and the time of the last stored event.
func (s *Store) Totals() (Totals, error) {
	var t Totals
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM events_raw`).Scan(&t.Raw); err != nil {
		return t, err
	}
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM events`).Scan(&t.Events); err != nil {
		return t, err
	}
	var last sql.NullString
	if err := s.db.QueryRow(`SELECT MAX(received_at) FROM events_raw`).Scan(&last); err != nil {
		return t, err
	}
	t.LastEvent = last.String
	var first sql.NullString
	if err := s.db.QueryRow(`SELECT MIN(ts) FROM events`).Scan(&first); err != nil {
		return t, err
	}
	t.FirstEvent = first.String
	var lastTel sql.NullString
	if err := s.db.QueryRow(`SELECT MAX(received_at) FROM telemetry`).Scan(&lastTel); err != nil {
		return t, err
	}
	t.LastTelemetry = lastTel.String
	var lastCowork sql.NullString
	if err := s.db.QueryRow(`SELECT COUNT(DISTINCT json_extract(payload,'$.session_id')), MAX(received_at) FROM events_raw WHERE agent='cowork'`).Scan(&t.CoworkSessions, &lastCowork); err != nil {
		return t, err
	}
	t.LastCowork = lastCowork.String
	return t, nil
}

// Row is one derived event as read back.
type Row struct {
	ID         int64  `json:"id"`
	RawID      int64  `json:"raw_id"`
	TS         string `json:"ts"`
	Agent      string `json:"agent"`
	SessionID  string `json:"session_id"`
	Cwd        string `json:"cwd"`
	Phase      string `json:"phase"`
	Kind       string `json:"kind"`
	ToolName   string `json:"tool_name"`
	Target     string `json:"target"`
	Domain     string `json:"domain"`
	OK         *bool  `json:"ok"`
	BytesIn    *int64 `json:"bytes_in"`
	BytesOut   *int64 `json:"bytes_out"`
	DurationMS *int64 `json:"duration_ms"`
}

// EventsBetween returns events with from <= ts < to, oldest first.
func (s *Store) EventsBetween(from, to time.Time) ([]Row, error) {
	rows, err := s.db.Query(`SELECT id, raw_id, ts, agent, session_id, cwd, phase, kind, tool_name, target, domain, ok, bytes_in, bytes_out, duration_ms
FROM events WHERE ts >= ? AND ts < ? ORDER BY ts, id`, FormatTime(from), FormatTime(to))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanRows(rows)
}

// EventsForRaw returns the events derived from one raw row, oldest first.
func (s *Store) EventsForRaw(rawID int64) ([]Row, error) {
	rows, err := s.db.Query(`SELECT id, raw_id, ts, agent, session_id, cwd, phase, kind, tool_name, target, domain, ok, bytes_in, bytes_out, duration_ms
FROM events WHERE raw_id = ? ORDER BY id`, rawID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanRows(rows)
}

func scanRows(rows *sql.Rows) ([]Row, error) {
	var out []Row
	for rows.Next() {
		var r Row
		var ok, bi, bo, d sql.NullInt64
		if err := rows.Scan(&r.ID, &r.RawID, &r.TS, &r.Agent, &r.SessionID, &r.Cwd, &r.Phase, &r.Kind, &r.ToolName, &r.Target, &r.Domain, &ok, &bi, &bo, &d); err != nil {
			return nil, err
		}
		if ok.Valid {
			b := ok.Int64 != 0
			r.OK = &b
		}
		if bi.Valid {
			r.BytesIn = &bi.Int64
		}
		if bo.Valid {
			r.BytesOut = &bo.Int64
		}
		if d.Valid {
			r.DurationMS = &d.Int64
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// AllEvents returns every event ordered by id (used by tests).
func (s *Store) AllEvents() ([]Row, error) {
	return s.EventsBetween(time.Unix(0, 0), time.Date(9999, 1, 1, 0, 0, 0, 0, time.UTC))
}

// schemaVersion is the user_version of a database whose events carry every column.
const schemaVersion = 2

// rawBatch is how many raw rows Rebuild holds in memory at once.
const rawBatch = 500

// Migrate derives the events of a database written by an older Garret again, so that
// the columns added since are filled. It does nothing once that has been done. Only the
// recorder calls it, from its writer, before the first write.
func (s *Store) Migrate() error {
	var v int
	if err := s.db.QueryRow(`PRAGMA user_version`).Scan(&v); err != nil {
		return err
	}
	if v >= schemaVersion {
		return nil
	}
	_, _, err := s.Rebuild()
	return err
}

// Rebuild empties events and derives it again from events_raw, in one transaction, so a
// failure or a crash leaves the old table whole.
// It returns the number of raw rows read and events written.
func (s *Store) Rebuild() (rawRows, events int, err error) {
	tx, err := s.db.Begin()
	if err != nil {
		return 0, 0, err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM events`); err != nil {
		return 0, 0, err
	}
	for last := int64(0); ; {
		batch, err := rawAfter(tx, last)
		if err != nil {
			return 0, 0, err
		}
		if len(batch) == 0 {
			break
		}
		for _, r := range batch {
			last = r.ID
			rawRows++
			evs, derr := adapter.Derive(r.Agent, r.ReceivedAt, []byte(r.Payload))
			if derr != nil {
				log.Printf("rebuild: raw event %d (%s) not normalised: %v", r.ID, r.Agent, derr)
				continue
			}
			events += len(evs)
			if err := insertEvents(tx, r.ID, evs); err != nil {
				return 0, 0, err
			}
		}
	}
	// Model requests are not derived from raw rows; their new column comes from telemetry.
	if _, err := tx.Exec(`UPDATE api_requests SET agent_id = COALESCE((SELECT json_extract(attrs,'$.agent_id') FROM telemetry WHERE telemetry.id = api_requests.telemetry_id), '') WHERE agent_id = ''`); err != nil {
		return 0, 0, err
	}
	if _, err := tx.Exec(fmt.Sprintf(`PRAGMA user_version = %d`, schemaVersion)); err != nil {
		return 0, 0, err
	}
	return rawRows, events, tx.Commit()
}

// rawAfter returns the next batch of raw rows after id, in id order.
func rawAfter(tx *sql.Tx, id int64) ([]Raw, error) {
	rows, err := tx.Query(`SELECT id, received_at, agent, payload FROM events_raw WHERE id > ? ORDER BY id LIMIT ?`, id, rawBatch)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Raw
	for rows.Next() {
		var r Raw
		var ts string
		if err := rows.Scan(&r.ID, &ts, &r.Agent, &r.Payload); err != nil {
			return nil, err
		}
		r.ReceivedAt, _ = time.Parse(TimeFormat, ts)
		out = append(out, r)
	}
	return out, rows.Err()
}

// LatestInventory returns the newest full inventory row (not a same_as link) for a
// working folder, or id 0 if there is none.
func (s *Store) LatestInventory(cwd string) (id int64, payload string, err error) {
	err = s.db.QueryRow(`SELECT id, payload FROM events_raw
WHERE agent='inventory' AND json_extract(payload,'$.cwd')=? AND json_extract(payload,'$.same_as') IS NULL
ORDER BY id DESC LIMIT 1`, cwd).Scan(&id, &payload)
	if err == sql.ErrNoRows {
		return 0, "", nil
	}
	return id, payload, err
}

// InventoryFor returns the inventory payload of a session, following a same_as link,
// or "" if the session has none.
func (s *Store) InventoryFor(session string) (string, error) {
	var rawID int64
	err := s.db.QueryRow(`SELECT raw_id FROM events WHERE agent='inventory' AND session_id=? ORDER BY id DESC LIMIT 1`, session).Scan(&rawID)
	if err == sql.ErrNoRows {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return s.resolveInventory(rawID)
}

// resolveInventory returns the payload of an inventory raw row, following a same_as link.
func (s *Store) resolveInventory(rawID int64) (string, error) {
	r, err := s.GetRaw(rawID)
	if err != nil {
		return "", err
	}
	var link struct {
		SameAs int64 `json:"same_as"`
	}
	if json.Unmarshal([]byte(r.Payload), &link) == nil && link.SameAs > 0 {
		if r, err = s.GetRaw(link.SameAs); err != nil {
			return "", err
		}
	}
	return r.Payload, nil
}

// InsertTelemetry stores sanitised telemetry records. An api_request whose request_id
// is already stored is skipped whole (exporters retry), so it is stored once.
func (s *Store) InsertTelemetry(receivedAt time.Time, recs []telemetry.Record) error {
	if len(recs) == 0 {
		return nil
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, r := range recs {
		a := r.API
		if a != nil && a.RequestID != "" {
			var one int
			err := tx.QueryRow(`SELECT 1 FROM api_requests WHERE request_id=?`, a.RequestID).Scan(&one)
			if err == nil {
				continue
			}
			if err != sql.ErrNoRows {
				return err
			}
		}
		attrs, err := json.Marshal(r.Attrs)
		if err != nil {
			return err
		}
		res, err := tx.Exec(`INSERT INTO telemetry(received_at, ts, name, session_id, service, attrs) VALUES(?,?,?,?,?,?)`,
			FormatTime(receivedAt), FormatTime(r.TS), r.Name, r.SessionID, r.Service, string(attrs))
		if err != nil {
			return err
		}
		if a == nil {
			continue
		}
		id, err := res.LastInsertId()
		if err != nil {
			return err
		}
		if _, err := tx.Exec(`INSERT OR IGNORE INTO api_requests(telemetry_id, ts, session_id, service, model, cost_usd, input_tokens, output_tokens, cache_read_tokens, cache_creation_tokens, duration_ms, query_source, speed, effort, agent_name, prompt_id, request_id, agent_id)
VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
			id, FormatTime(r.TS), r.SessionID, r.Service, a.Model, a.CostUSD, a.InputTokens, a.OutputTokens, a.CacheReadTokens, a.CacheCreationTokens,
			a.DurationMS, a.QuerySource, a.Speed, a.Effort, a.AgentName, a.PromptID, a.RequestID, a.AgentID); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// UsageRow is the model requests of one session, model and agent name, summed.
// AgentName is "" for the main loop and the subagent's name for its requests.
type UsageRow struct {
	SessionID           string
	Model               string
	AgentName           string
	Service             string
	Requests            int64
	CostUSD             float64
	InputTokens         int64
	OutputTokens        int64
	CacheReadTokens     int64
	CacheCreationTokens int64
}

// UsageBetween sums api_requests with from <= ts < to per session, model and agent name.
func (s *Store) UsageBetween(from, to time.Time) ([]UsageRow, error) {
	rows, err := s.db.Query(`SELECT session_id, model, agent_name, MAX(service), COUNT(*), SUM(cost_usd), SUM(input_tokens), SUM(output_tokens), SUM(cache_read_tokens), SUM(cache_creation_tokens)
FROM api_requests WHERE ts >= ? AND ts < ? GROUP BY session_id, model, agent_name ORDER BY session_id, model, agent_name`, FormatTime(from), FormatTime(to))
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

// SessionMeta is what Claude Code's own hooks say about a session.
type SessionMeta struct {
	Title string // the last non-empty session_title sent with SessionStart or UserPromptSubmit
	Model string // the last non-empty model sent with SessionStart
}

// SessionMeta reads the title and model of each session from the stored hook payloads
// received with from <= received_at < to. Only three fields are extracted, never the
// whole payload.
func (s *Store) SessionMeta(from, to time.Time) (map[string]SessionMeta, error) {
	rows, err := s.db.Query(`SELECT json_extract(payload,'$.hook_event_name'), json_extract(payload,'$.session_id'), json_extract(payload,'$.session_title'), json_extract(payload,'$.model')
FROM events_raw
WHERE agent='claude-code' AND received_at >= ? AND received_at < ?
AND CASE WHEN json_valid(payload) THEN json_extract(payload,'$.hook_event_name') END IN ('SessionStart','UserPromptSubmit')
ORDER BY id`, FormatTime(from), FormatTime(to))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]SessionMeta{}
	for rows.Next() {
		var event, id, title, model sql.NullString
		if err := rows.Scan(&event, &id, &title, &model); err != nil {
			return nil, err
		}
		if id.String == "" {
			continue
		}
		m := out[id.String]
		if title.String != "" {
			m.Title = title.String
		}
		if event.String == "SessionStart" && model.String != "" {
			m.Model = model.String
		}
		out[id.String] = m
	}
	return out, rows.Err()
}

// PayloadsByAgent returns the raw payloads of one source, oldest first.
func (s *Store) PayloadsByAgent(agent string) ([]string, error) {
	rows, err := s.db.Query(`SELECT payload FROM events_raw WHERE agent=? ORDER BY id`, agent)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

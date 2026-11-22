// Package store keeps the SQLite database: raw payloads and derived events.
package store

import (
	"database/sql"
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/Jose-Maria-Martins/Garret/internal/adapter"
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
CREATE INDEX IF NOT EXISTS events_ts ON events(ts);
CREATE INDEX IF NOT EXISTS events_session ON events(session_id);
CREATE INDEX IF NOT EXISTS events_raw_agent ON events_raw(agent, id);
`

// Store is the database handle.
type Store struct {
	db *sql.DB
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
	if _, err := db.Exec(schema); err != nil {
		db.Close()
		return nil, err
	}
	return &Store{db: db}, nil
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
	for _, e := range evs {
		var ok any
		if e.OK != nil {
			if *e.OK {
				ok = 1
			} else {
				ok = 0
			}
		}
		_, err := tx.Exec(`INSERT INTO events(raw_id, ts, agent, session_id, cwd, phase, kind, tool_name, target, domain, ok, bytes_in, bytes_out, duration_ms)
VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
			rawID, FormatTime(e.TS), e.Agent, e.SessionID, e.Cwd, e.Phase, e.Kind, e.ToolName, e.Target, e.Domain,
			ok, ptr(e.BytesIn), ptr(e.BytesOut), ptr(e.DurationMS))
		if err != nil {
			return err
		}
	}
	return tx.Commit()
}

func ptr(p *int64) any {
	if p == nil {
		return nil
	}
	return *p
}

// ClearEvents empties the derived table.
func (s *Store) ClearEvents() error {
	_, err := s.db.Exec(`DELETE FROM events`)
	return err
}

// Raw is one stored payload.
type Raw struct {
	ID         int64
	ReceivedAt time.Time
	Agent      string
	Payload    string
}

// ForEachRaw walks events_raw in id order. Rows are read first so fn may write.
func (s *Store) ForEachRaw(fn func(Raw) error) error {
	rows, err := s.db.Query(`SELECT id, received_at, agent, payload FROM events_raw ORDER BY id`)
	if err != nil {
		return err
	}
	var all []Raw
	for rows.Next() {
		var r Raw
		var ts string
		if err := rows.Scan(&r.ID, &ts, &r.Agent, &r.Payload); err != nil {
			rows.Close()
			return err
		}
		r.ReceivedAt, _ = time.Parse(TimeFormat, ts)
		all = append(all, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, r := range all {
		if err := fn(r); err != nil {
			return err
		}
	}
	return nil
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

// Rebuild empties events and derives it again from events_raw.
// It returns the number of raw rows read and events written.
func (s *Store) Rebuild() (rawRows, events int, err error) {
	if err := s.ClearEvents(); err != nil {
		return 0, 0, err
	}
	err = s.ForEachRaw(func(r Raw) error {
		rawRows++
		evs, derr := adapter.Derive(r.Agent, r.ReceivedAt, []byte(r.Payload))
		if derr != nil {
			log.Printf("rebuild: raw event %d (%s) not normalised: %v", r.ID, r.Agent, derr)
			return nil
		}
		events += len(evs)
		return s.InsertEvents(r.ID, evs)
	})
	return rawRows, events, err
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

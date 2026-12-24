package store_test

import (
	"database/sql"
	"path/filepath"
	"testing"

	_ "github.com/Jose-Maria-Martins/Garret/internal/adapter/claudecode"
	"github.com/Jose-Maria-Martins/Garret/internal/store"
)

// oldDatabase writes a database as the first schema left it: no added column, events
// derived the old way.
func oldDatabase(t *testing.T, dir string) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", filepath.Join(dir, "garret.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	for _, q := range []string{
		`CREATE TABLE events_raw (id INTEGER PRIMARY KEY, received_at TEXT NOT NULL, agent TEXT NOT NULL, payload TEXT NOT NULL)`,
		`CREATE TABLE events (id INTEGER PRIMARY KEY, raw_id INTEGER NOT NULL, ts TEXT NOT NULL, agent TEXT NOT NULL, session_id TEXT NOT NULL DEFAULT '', cwd TEXT NOT NULL DEFAULT '', phase TEXT NOT NULL, kind TEXT NOT NULL, tool_name TEXT NOT NULL DEFAULT '', target TEXT NOT NULL DEFAULT '', domain TEXT NOT NULL DEFAULT '', ok INTEGER, bytes_in INTEGER, bytes_out INTEGER, duration_ms INTEGER)`,
		`CREATE TABLE telemetry (id INTEGER PRIMARY KEY, received_at TEXT NOT NULL, ts TEXT NOT NULL, name TEXT NOT NULL DEFAULT '', session_id TEXT NOT NULL DEFAULT '', service TEXT NOT NULL DEFAULT '', attrs TEXT NOT NULL DEFAULT '{}')`,
		`CREATE TABLE api_requests (id INTEGER PRIMARY KEY, telemetry_id INTEGER NOT NULL, ts TEXT NOT NULL, session_id TEXT NOT NULL DEFAULT '', service TEXT NOT NULL DEFAULT '', model TEXT NOT NULL DEFAULT '', cost_usd REAL NOT NULL DEFAULT 0, input_tokens INTEGER NOT NULL DEFAULT 0, output_tokens INTEGER NOT NULL DEFAULT 0, cache_read_tokens INTEGER NOT NULL DEFAULT 0, cache_creation_tokens INTEGER NOT NULL DEFAULT 0, duration_ms INTEGER NOT NULL DEFAULT 0, query_source TEXT NOT NULL DEFAULT '', speed TEXT NOT NULL DEFAULT '', effort TEXT NOT NULL DEFAULT '', agent_name TEXT NOT NULL DEFAULT '', prompt_id TEXT NOT NULL DEFAULT '', request_id TEXT NOT NULL DEFAULT '')`,
		`INSERT INTO events_raw VALUES (1,'2026-11-20T10:00:00.000Z','claude-code','{"hook_event_name":"PostToolUse","session_id":"s","tool_name":"Skill","tool_use_id":"t1","prompt_id":"p1","agent_id":"a1","tool_input":{"skill":"demo"}}')`,
		`INSERT INTO events_raw VALUES (2,'2026-11-20T10:00:01.000Z','claude-code','not json')`,
		`INSERT INTO events_raw VALUES (3,'2026-11-20T10:00:02.000Z','claude-code','{"hook_event_name":"SessionEnd","session_id":"s"}')`,
		`INSERT INTO events(raw_id,ts,agent,session_id,phase,kind,tool_name,target) VALUES (1,'2026-11-20T10:00:00.000Z','claude-code','s','after','other','Skill','Skill')`,
		`INSERT INTO events(raw_id,ts,agent,session_id,phase,kind) VALUES (3,'2026-11-20T10:00:02.000Z','claude-code','s','none','session_end')`,
		`INSERT INTO telemetry VALUES (7,'2026-11-20T10:00:00.000Z','2026-11-20T10:00:00.000Z','api_request','s','claude-code','{"agent_id":"a1"}')`,
		`INSERT INTO api_requests(telemetry_id,ts,session_id) VALUES (7,'2026-11-20T10:00:00.000Z','s')`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	return db
}

func one(t *testing.T, db *sql.DB, q string) (out string) {
	t.Helper()
	if err := db.QueryRow(q).Scan(&out); err != nil {
		t.Fatal(err)
	}
	return out
}

const counts = `SELECT (SELECT COUNT(*) FROM events_raw)||' '||(SELECT COUNT(*) FROM events)||' '||(SELECT COUNT(*) FROM api_requests)`

func TestMigrateFillsTheNewColumnsOnce(t *testing.T) {
	dir := t.TempDir()
	db := oldDatabase(t, dir)
	st, err := store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.Migrate(); err != nil {
		t.Fatal(err)
	}
	if got := one(t, db, counts); got != "3 2 1" {
		t.Errorf("counts = %s, want 3 2 1", got)
	}
	if got := one(t, db, `SELECT kind||' '||target||' '||tool_use_id||' '||prompt_id||' '||agent_id FROM events WHERE raw_id=1`); got != "skill demo t1 p1 a1" {
		t.Errorf("derived again = %q", got)
	}
	if got := one(t, db, `SELECT agent_id FROM api_requests`); got != "a1" {
		t.Errorf("request agent id = %q", got)
	}
	if got := one(t, db, `PRAGMA user_version`); got != "2" {
		t.Errorf("user_version = %s", got)
	}
	ids := `SELECT group_concat(id) FROM events`
	before := one(t, db, ids)
	if _, err := db.Exec(`UPDATE events SET target='marked'`); err != nil {
		t.Fatal(err)
	}
	if err := st.Migrate(); err != nil {
		t.Fatal(err)
	}
	if got := one(t, db, `SELECT group_concat(DISTINCT target) FROM events`); got != "marked" || one(t, db, ids) != before {
		t.Errorf("a second run changed the events: %q", got)
	}
}

func TestFailedMigrationLeavesTheOldEvents(t *testing.T) {
	dir := t.TempDir()
	db := oldDatabase(t, dir)
	st, err := store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	// Fails on the last row, after the others were written.
	if _, err := db.Exec(`CREATE TRIGGER boom BEFORE INSERT ON events WHEN NEW.kind='session_end' BEGIN SELECT RAISE(ABORT,'boom'); END`); err != nil {
		t.Fatal(err)
	}
	if err := st.Migrate(); err == nil {
		t.Fatal("Migrate succeeded")
	}
	if got := one(t, db, `SELECT group_concat(kind||':'||target||':'||tool_use_id) FROM events`); got != "other:Skill:,session_end::" {
		t.Errorf("events = %q", got)
	}
	if got := one(t, db, `PRAGMA user_version`); got != "0" {
		t.Errorf("user_version = %s", got)
	}
}

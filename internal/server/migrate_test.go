package server

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"

	"github.com/Jose-Maria-Martins/Garret/internal/app"
	"github.com/Jose-Maria-Martins/Garret/internal/store"
)

func TestHooksAreAnsweredWhileTheDatabaseMigrates(t *testing.T) {
	dir := t.TempDir()
	st, err := store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	db, err := sql.Open("sqlite", filepath.Join(dir, "garret.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := context.Background()
	other, err := db.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	version := func() (v int) {
		if err := other.QueryRowContext(ctx, `PRAGMA user_version`).Scan(&v); err != nil {
			t.Fatal(err)
		}
		return v
	}
	exec := func(q string) {
		if _, err := other.ExecContext(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	// A database from an older Garret, held so that the migration cannot finish.
	exec(`PRAGMA user_version = 0`)
	exec(`BEGIN IMMEDIATE`)

	s := New(st, app.Port)
	s.StartWriter()
	rec := post(s, "/hooks/claude-code", `{"session_id":"s1","hook_event_name":"SessionEnd","reason":"x"}`)
	if rec.Code != 200 || rec.Body.String() != "{}" {
		t.Fatalf("reply = %d %q", rec.Code, rec.Body.String())
	}
	if v := version(); v != 0 {
		t.Fatalf("the migration had ended before the reply: user_version %d", v)
	}
	exec(`COMMIT`)
	s.Drain()

	if v := version(); v != 2 {
		t.Errorf("user_version = %d, want 2", v)
	}
	if rows, err := st.AllEvents(); err != nil || len(rows) != 1 || rows[0].SessionID != "s1" {
		t.Errorf("events = %v %v", rows, err)
	}
}

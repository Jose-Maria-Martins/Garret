package store_test

import (
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Jose-Maria-Martins/Garret/internal/adapter"
	"github.com/Jose-Maria-Martins/Garret/internal/store"
)

func pgOpen(t *testing.T) *store.Store {
	t.Helper()
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return st
}

func pgEv(t *testing.T, st *store.Store, ts time.Time, agent, sess, kind, tool, target, domain string) int64 {
	t.Helper()
	id, err := st.InsertRaw(agent, ts, []byte("{}"))
	if err != nil {
		t.Fatal(err)
	}
	e := adapter.Event{TS: ts, Agent: agent, SessionID: sess, Cwd: "/p", Phase: "after", Kind: kind, ToolName: tool, Target: target, Domain: domain}
	if err := st.InsertEvents(id, []adapter.Event{e}); err != nil {
		t.Fatal(err)
	}
	return id
}

func TestEventQueries(t *testing.T) {
	st := pgOpen(t)
	base := time.Date(2026, 11, 20, 10, 0, 0, 0, time.UTC)
	pgEv(t, st, base, "claude-code", "a", "file_read", "Read", "/p/x.go", "")
	pgEv(t, st, base.Add(48*time.Hour), "claude-code", "a", "file_write", "Edit", "/p/x.go", "")
	pgEv(t, st, base.Add(time.Hour), "claude-code", "b", "web_fetch", "WebFetch", "https://x.dev", "x.dev")
	pgEv(t, st, base.Add(2*time.Hour), "claude-code", "b", "shell", "Bash", "curl https://y.dev", "y.dev")
	pgEv(t, st, base.Add(3*time.Hour), "claude-code", "b", "file_read", "Grep", "foo in /p", "")

	last, err := st.LastEventOfKind("web_fetch")
	if err != nil || last != store.FormatTime(base.Add(time.Hour)) {
		t.Errorf("LastEventOfKind: %q %v", last, err)
	}
	if none, _ := st.LastEventOfKind("file_change"); none != "" {
		t.Errorf("no such kind should give empty, got %q", none)
	}
	tot, err := st.Totals()
	if err != nil || tot.FirstEvent != store.FormatTime(base) {
		t.Errorf("Totals.FirstEvent: %q %v", tot.FirstEvent, err)
	}
}

func TestNewestInventoryFollowsSameAs(t *testing.T) {
	st := pgOpen(t)
	if got, err := st.NewestInventory(); err != nil || got != "" {
		t.Fatalf("empty store: %q %v", got, err)
	}
	ts := time.Date(2026, 11, 20, 10, 0, 0, 0, time.UTC)
	// A full inventory, then a link to it from a later session.
	id1, err := st.InsertRaw("inventory", ts, []byte(`{"session_id":"s1","skills":[{"name":"x"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if err := st.InsertEvents(id1, []adapter.Event{{TS: ts, Agent: "inventory", SessionID: "s1", Kind: "inventory", Phase: "none"}}); err != nil {
		t.Fatal(err)
	}
	link := []byte(`{"same_as":` + strconv.FormatInt(id1, 10) + `}`)
	id2, err := st.InsertRaw("inventory", ts.Add(time.Minute), link)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.InsertEvents(id2, []adapter.Event{{TS: ts.Add(time.Minute), Agent: "inventory", SessionID: "s2", Kind: "inventory", Phase: "none"}}); err != nil {
		t.Fatal(err)
	}
	got, err := st.NewestInventory()
	if err != nil || !strings.Contains(got, `"skills"`) {
		t.Errorf("should follow same_as to the full payload: %q %v", got, err)
	}
}

package store_test

import (
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Jose-Maria-Martins/Garret/internal/adapter"
	"github.com/Jose-Maria-Martins/Garret/internal/store"
	"github.com/Jose-Maria-Martins/Garret/internal/telemetry"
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

func TestSessionQueries(t *testing.T) {
	st := pgOpen(t)
	base := time.Date(2026, 11, 20, 10, 0, 0, 0, time.UTC)
	pgEv(t, st, base, "claude-code", "a", "file_read", "Read", "/p/x.go", "")
	pgEv(t, st, base.Add(48*time.Hour), "claude-code", "a", "file_write", "Edit", "/p/x.go", "")
	pgEv(t, st, base.Add(time.Hour), "claude-code", "b", "web_fetch", "WebFetch", "https://x.dev", "x.dev")
	pgEv(t, st, base.Add(2*time.Hour), "claude-code", "b", "shell", "Bash", "curl https://y.dev", "y.dev")
	pgEv(t, st, base.Add(3*time.Hour), "claude-code", "b", "file_read", "Grep", "foo in /p", "")

	rows, err := st.EventsForSession("a")
	if err != nil || len(rows) != 2 || rows[0].Kind != "file_read" {
		t.Fatalf("EventsForSession: %v %v", rows, err)
	}
	spans, err := st.SessionSpans(base.Add(-time.Hour), base.Add(30*time.Minute))
	if err != nil || len(spans) != 1 {
		t.Fatalf("SessionSpans: %v %v", spans, err)
	}
	if sp := spans["a"]; sp.Start != store.FormatTime(base) || sp.End != store.FormatTime(base.Add(48*time.Hour)) {
		t.Errorf("span of a is whole-session: %+v", sp)
	}
	doms, err := st.FirstSeenDomains()
	if err != nil || len(doms) != 2 || doms["x.dev"] != store.FormatTime(base.Add(time.Hour)) {
		t.Errorf("FirstSeenDomains: %v %v", doms, err)
	}
	files, err := st.FirstSeenFiles()
	if err != nil || len(files) != 1 || files["/p/x.go"] != store.FormatTime(base) {
		t.Errorf("FirstSeenFiles: %v %v", files, err)
	}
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

func TestUsageForSession(t *testing.T) {
	st := pgOpen(t)
	ts := time.Date(2026, 11, 20, 10, 0, 0, 0, time.UTC)
	for i, ag := range []string{"", "web"} {
		rec := telemetry.Record{TS: ts, Name: telemetry.APIName, SessionID: "s", Service: "claude-code", Attrs: map[string]any{},
			API: &telemetry.APIRequest{Model: "claude-opus-5-5", CostUSD: 1, AgentName: ag, RequestID: "r" + string(rune('0'+i))}}
		if err := st.InsertTelemetry(ts, []telemetry.Record{rec}); err != nil {
			t.Fatal(err)
		}
	}
	us, err := st.UsageForSession("s")
	if err != nil || len(us) != 2 {
		t.Fatalf("UsageForSession: %v %v", us, err)
	}
	if none, _ := st.UsageForSession("other"); len(none) != 0 {
		t.Errorf("other session: %v", none)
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

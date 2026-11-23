package store_test

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/Jose-Maria-Martins/Garret/internal/adapter"
	_ "github.com/Jose-Maria-Martins/Garret/internal/adapter/claudecode"
	"github.com/Jose-Maria-Martins/Garret/internal/store"
	"github.com/Jose-Maria-Martins/Garret/internal/telemetry"
)

func TestRebuildMatchesLiveIngestion(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	files, _ := filepath.Glob(filepath.Join("..", "..", "testdata", "claude-code", "*.json"))
	if len(files) == 0 {
		t.Fatal("no fixtures")
	}
	at := time.Date(2026, 11, 10, 9, 0, 0, 0, time.UTC)
	for i, f := range files {
		data, _ := os.ReadFile(f)
		ts := at.Add(time.Duration(i) * time.Second)
		id, err := st.InsertRaw("claude-code", ts, data)
		if err != nil {
			t.Fatal(err)
		}
		evs, err := adapter.Derive("claude-code", ts, data) // what the live writer does
		if err != nil {
			t.Fatal(err)
		}
		if err := st.InsertEvents(id, evs); err != nil {
			t.Fatal(err)
		}
	}
	live, err := st.AllEvents()
	if err != nil || len(live) != len(files) {
		t.Fatalf("live events: %d, %v", len(live), err)
	}

	raws, evs, err := st.Rebuild()
	if err != nil || raws != len(files) || evs != len(files) {
		t.Fatalf("rebuild: %d raw, %d events, %v", raws, evs, err)
	}
	rebuilt, _ := st.AllEvents()
	if !reflect.DeepEqual(live, rebuilt) {
		t.Errorf("rebuilt events differ from live events")
	}
}

func TestUsageBetweenSplitsByAgentNameAndKeepsService(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	at := time.Date(2026, 11, 23, 10, 0, 0, 0, time.UTC)
	rec := func(id, agent string, cost float64) telemetry.Record {
		return telemetry.Record{TS: at, Name: "api_request", SessionID: "S", Service: "claude-code-desktop",
			API: &telemetry.APIRequest{Model: "claude-opus-5-5", CostUSD: cost, InputTokens: 10, AgentName: agent, RequestID: id}}
	}
	if err := st.InsertTelemetry(at, []telemetry.Record{rec("r1", "", 1), rec("r2", "", 2), rec("r3", "implementer", 4)}); err != nil {
		t.Fatal(err)
	}
	rows, err := st.UsageBetween(at.Add(-time.Hour), at.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 {
		t.Fatalf("rows = %+v, want one per agent name", rows)
	}
	main, sub := rows[0], rows[1]
	if main.AgentName != "" || main.Requests != 2 || main.CostUSD != 3 || main.Service != "claude-code-desktop" {
		t.Errorf("main row = %+v", main)
	}
	if sub.AgentName != "implementer" || sub.Requests != 1 || sub.CostUSD != 4 || sub.InputTokens != 10 {
		t.Errorf("subagent row = %+v", sub)
	}
}

func TestSessionMeta(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	at := time.Date(2026, 11, 23, 10, 0, 0, 0, time.UTC)
	add := func(agent string, d time.Duration, payload string) {
		t.Helper()
		if _, err := st.InsertRaw(agent, at.Add(d), []byte(payload)); err != nil {
			t.Fatal(err)
		}
	}
	add("claude-code", 0, `{"hook_event_name":"SessionStart","session_id":"A","model":"claude-opus-5-5","session_title":"First"}`)
	add("claude-code", time.Minute, `{"hook_event_name":"UserPromptSubmit","session_id":"A","session_title":"Second","prompt":"secret words"}`)
	add("claude-code", 2*time.Minute, `{"hook_event_name":"UserPromptSubmit","session_id":"A","prompt":"no title here"}`)
	add("claude-code", 3*time.Minute, `{"hook_event_name":"SessionStart","session_id":"A","model":"","session_title":""}`)
	add("claude-code", 4*time.Minute, `{"hook_event_name":"PostToolUse","session_id":"A","model":"claude-haiku-5-5","session_title":"Tool"}`)
	add("claude-code", 5*time.Minute, `{"hook_event_name":"SessionStart","session_id":"B","model":"claude-sonnet-5-5"}`)
	add("cowork", 6*time.Minute, `{"hook_event_name":"SessionStart","session_id":"C","session_title":"not claude code"}`)
	add("claude-code", 26*time.Hour, `{"hook_event_name":"SessionStart","session_id":"D","session_title":"next day"}`)

	got, err := st.SessionMeta(at.Add(-time.Hour), at.Add(24*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]store.SessionMeta{
		"A": {Title: "Second", Model: "claude-opus-5-5"},
		"B": {Model: "claude-sonnet-5-5"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("meta = %+v, want %+v", got, want)
	}
}

func TestEventsForRaw(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	at := time.Date(2026, 11, 23, 10, 0, 0, 0, time.UTC)
	id1, _ := st.InsertRaw("claude-code", at, []byte("{}"))
	id2, _ := st.InsertRaw("claude-code", at, []byte("{}"))
	st.InsertEvents(id1, []adapter.Event{{TS: at, Agent: "claude-code", SessionID: "A", Phase: "none", Kind: "prompt", Target: "one"}})
	st.InsertEvents(id2, []adapter.Event{{TS: at, Agent: "claude-code", SessionID: "A", Phase: "none", Kind: "prompt", Target: "two"}})
	rows, err := st.EventsForRaw(id2)
	if err != nil || len(rows) != 1 || rows[0].Target != "two" || rows[0].RawID != id2 || rows[0].ID == 0 {
		t.Errorf("rows = %+v, %v", rows, err)
	}
}

// A body that is not JSON is stored as received; it must not make the day unreadable.
func TestSessionMetaSkipsPayloadsThatAreNotJSON(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	at := time.Date(2026, 11, 23, 10, 0, 0, 0, time.UTC)
	st.InsertRaw("claude-code", at, []byte(`{"cwd":"C:\Users\x"}`))
	st.InsertRaw("claude-code", at, []byte("not json at all"))
	st.InsertRaw("claude-code", at, []byte(`{"hook_event_name":"SessionStart","session_id":"A","model":"claude-opus-5-5"}`))
	got, err := st.SessionMeta(at.Add(-time.Hour), at.Add(time.Hour))
	if err != nil || len(got) != 1 || got["A"].Model != "claude-opus-5-5" {
		t.Errorf("meta = %+v, %v", got, err)
	}
}

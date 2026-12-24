package summary_test

import (
	"testing"
	"time"

	"github.com/Jose-Maria-Martins/Garret/internal/adapter"
	"github.com/Jose-Maria-Martins/Garret/internal/store"
	"github.com/Jose-Maria-Martins/Garret/internal/summary"
	"github.com/Jose-Maria-Martins/Garret/internal/telemetry"
)

func pgAt(day, hour, min int) time.Time {
	return time.Date(2026, 11, day, hour, min, 0, 0, time.Local)
}

func pgEvent(t *testing.T, st *store.Store, ts time.Time, sess, phase, kind, tool, target, domain string) {
	t.Helper()
	id, err := st.InsertRaw("claude-code", ts, []byte("{}"))
	if err != nil {
		t.Fatal(err)
	}
	e := adapter.Event{TS: ts, Agent: "claude-code", SessionID: sess, Cwd: "/p", Phase: phase, Kind: kind, ToolName: tool, Target: target, Domain: domain}
	if err := st.InsertEvents(id, []adapter.Event{e}); err != nil {
		t.Fatal(err)
	}
}

func pgUsage(t *testing.T, st *store.Store, ts time.Time, sess, service, model, agent string, cost float64) {
	t.Helper()
	rec := telemetry.Record{TS: ts, Name: telemetry.APIName, SessionID: sess, Service: service, Attrs: map[string]any{},
		API: &telemetry.APIRequest{Model: model, CostUSD: cost, InputTokens: 10, OutputTokens: 5, AgentName: agent, RequestID: ts.String() + sess + agent}}
	if err := st.InsertTelemetry(ts, []telemetry.Record{rec}); err != nil {
		t.Fatal(err)
	}
}

func pgStore(t *testing.T) *store.Store {
	t.Helper()
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return st
}

func TestAgentsAndTempNames(t *testing.T) {
	st := pgStore(t)
	pgEvent(t, st, pgAt(23, 9, 5), "s", "after", "mcp_call", "mcp__gh__get", "gh/get", "")
	pgEvent(t, st, pgAt(23, 9, 6), "s", "after", "mcp_call", "mcp__gh__list", "gh/list", "")
	day := pgAt(23, 0, 0)
	av, err := summary.Agents(st, day, day)
	if err != nil {
		t.Fatal(err)
	}
	if len(av.MCP) != 1 || av.MCP[0].Server != "gh" || av.MCP[0].Calls != 2 || len(av.MCP[0].Tools) != 2 {
		t.Errorf("mcp: %+v", av.MCP)
	}
	if len(av.Surfaces) != 1 || av.Surfaces[0].Sessions != 1 {
		t.Errorf("surfaces: %+v", av.Surfaces)
	}
	// Atomic-save temp files are told apart from real ones.
	for name, temp := range map[string]bool{"/p/a.go.tmp.27756.e729dbcab38f": true, "/p/aqzRw9xYb": true, "/p/Makefile": false, "/p/a.go": false} {
		if summary.TempName(name) != temp {
			t.Errorf("TempName(%q) = %v", name, !temp)
		}
	}
}

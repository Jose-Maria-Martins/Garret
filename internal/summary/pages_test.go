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

func TestSessionsAreWholeAndAppearOnce(t *testing.T) {
	st := pgStore(t)
	// "night" starts on the 22nd at 23:50 and ends on the 23rd at 00:20.
	pgEvent(t, st, pgAt(22, 23, 50), "night", "after", "file_read", "Read", "/p/a.go", "")
	pgEvent(t, st, pgAt(23, 0, 20), "night", "after", "file_write", "Edit", "/p/b.go", "")
	pgUsage(t, st, pgAt(22, 23, 55), "night", "claude-code", "claude-opus-5-5", "", 1.5)
	pgEvent(t, st, pgAt(23, 9, 0), "day", "after", "web_fetch", "WebFetch", "https://x.dev/a", "x.dev")

	got, err := summary.Sessions(st, pgAt(23, 12, 0), pgAt(23, 12, 0))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("want 2 sessions, got %d", len(got))
	}
	var night summary.Info
	n := 0
	for _, s := range got {
		if s.ID == "night" {
			night = s
			n++
		}
	}
	if n != 1 {
		t.Fatalf("night appears %d times", n)
	}
	want := store.FormatTime(pgAt(22, 23, 50))
	if night.Start != want {
		t.Errorf("start %s, want the true start %s", night.Start, want)
	}
	if night.Tools != 2 || night.Files != 2 || night.CostUSD != 1.5 {
		t.Errorf("whole-session stats wrong: %+v", night)
	}
	// The 22nd alone also has it, once.
	got, _ = summary.Sessions(st, pgAt(22, 0, 0), pgAt(22, 0, 0))
	if len(got) != 1 || got[0].ID != "night" || got[0].Tools != 2 {
		t.Errorf("22nd: %+v", got)
	}
	// Range edges: 00:00 of the 23rd is inside the 23rd; a day with nothing is empty.
	got, _ = summary.Sessions(st, pgAt(24, 0, 0), pgAt(24, 0, 0))
	if len(got) != 0 {
		t.Errorf("24th should be empty: %+v", got)
	}
}

func TestSessionDetailGroupsPromptsAndCounts(t *testing.T) {
	st := pgStore(t)
	pgEvent(t, st, pgAt(23, 9, 0), "s", "none", "session_start", "", "", "")
	pgEvent(t, st, pgAt(23, 9, 1), "s", "after", "file_read", "Read", "/p/early.go", "")
	pgEvent(t, st, pgAt(23, 9, 2), "s", "none", "prompt", "", "first prompt", "")
	pgEvent(t, st, pgAt(23, 9, 3), "s", "after", "file_read", "Read", "/p/a.go", "")
	pgEvent(t, st, pgAt(23, 9, 4), "s", "after", "file_write", "Edit", "/p/a.go", "")
	pgEvent(t, st, pgAt(23, 9, 5), "s", "after", "shell", "Bash", "FOO=1 /usr/bin/curl https://x.dev", "x.dev")
	pgEvent(t, st, pgAt(23, 9, 6), "s", "none", "prompt", "", "second prompt", "")
	pgEvent(t, st, pgAt(23, 9, 7), "s", "after", "mcp_call", "mcp__gh__get", "gh/get", "")
	pgEvent(t, st, pgAt(23, 9, 8), "s", "after", "file_read", "Grep", "foo in /p", "")

	d, err := summary.SessionDetail(st, "s")
	if err != nil || d == nil {
		t.Fatalf("detail: %v %v", d, err)
	}
	if len(d.Prompts) != 3 || d.Prompts[0].Text != "" || d.Prompts[1].Text != "first prompt" || d.Prompts[2].Text != "second prompt" {
		t.Fatalf("prompts: %+v", d.Prompts)
	}
	if len(d.Prompts[0].Events) != 1 || len(d.Prompts[1].Events) != 3 || len(d.Prompts[2].Events) != 2 {
		t.Errorf("events per prompt: %d %d %d", len(d.Prompts[0].Events), len(d.Prompts[1].Events), len(d.Prompts[2].Events))
	}
	if d.Prompts[1].Events[0].Target != "/p/a.go" {
		t.Errorf("events should be oldest first: %+v", d.Prompts[1].Events)
	}
	for _, f := range d.Files {
		if f.Name == "foo in /p" {
			t.Error("a Grep pattern is not a file")
		}
	}
	if len(d.Files) != 2 {
		t.Errorf("files: %+v", d.Files)
	}
	if len(d.Sites) != 1 || d.Sites[0].Name != "x.dev" || len(d.MCP) != 1 || len(d.Commands) != 1 {
		t.Errorf("sites %+v mcp %+v cmds %+v", d.Sites, d.MCP, d.Commands)
	}
	if missing, err := summary.SessionDetail(st, "nope"); err != nil || missing != nil {
		t.Errorf("unknown session: %v %v", missing, err)
	}
}

func TestModelsListsEveryDay(t *testing.T) {
	st := pgStore(t)
	pgUsage(t, st, pgAt(21, 10, 0), "s", "claude-code", "claude-opus-5-5", "", 2)
	pgUsage(t, st, pgAt(23, 10, 0), "s", "claude-code", "claude-haiku-5-5", "web", 0.5)
	v, err := summary.Models(st, pgAt(21, 0, 0), pgAt(23, 0, 0))
	if err != nil {
		t.Fatal(err)
	}
	if len(v.Days) != 3 || v.Days[1].Date != "2026-11-22" || len(v.Days[1].Models) != 0 {
		t.Fatalf("days: %+v", v.Days)
	}
	if v.Total.Requests != 2 || len(v.ByAgent) != 2 || v.ByAgent[0].Model != "claude-opus-5-5" {
		t.Errorf("total %+v byAgent %+v", v.Total, v.ByAgent)
	}
	long, _ := summary.Models(st, pgAt(23, 0, 0).AddDate(0, 0, -200), pgAt(23, 0, 0))
	if len(long.Days) != 90 {
		t.Errorf("days capped at 90, got %d", len(long.Days))
	}
}

func TestAgentsSitesAndFiles(t *testing.T) {
	st := pgStore(t)
	pgEvent(t, st, pgAt(23, 9, 0), "s", "after", "web_fetch", "WebFetch", "https://pkg.go.dev/x", "pkg.go.dev")
	pgEvent(t, st, pgAt(23, 9, 1), "s", "after", "web_fetch", "WebFetch", "https://pkg.go.dev/y", "pkg.go.dev")
	pgEvent(t, st, pgAt(23, 9, 2), "s", "after", "web_search", "WebSearch", "pkg.go.dev sql", "")
	pgEvent(t, st, pgAt(23, 9, 3), "s", "after", "file_read", "Read", "/p/a.go", "")
	pgEvent(t, st, pgAt(23, 9, 4), "s", "after", "shell", "Bash", "FOO=1 /usr/bin/go test", "")
	pgEvent(t, st, pgAt(23, 9, 5), "s", "after", "mcp_call", "mcp__gh__get", "gh/get", "")
	pgEvent(t, st, pgAt(23, 9, 6), "s", "after", "mcp_call", "mcp__gh__list", "gh/list", "")
	// Atomic-save temp files that only the watcher saw are left out; a Makefile is kept.
	pgEvent(t, st, pgAt(23, 9, 7), "s", "", "file_change", "", "/p/a.go.tmp.27756.e729dbcab38f", "")
	pgEvent(t, st, pgAt(23, 9, 8), "s", "", "file_change", "", "/p/aqzRw9xYb", "")
	pgEvent(t, st, pgAt(23, 9, 9), "s", "", "file_change", "", "/p/Makefile", "")
	pgEvent(t, st, pgAt(10, 9, 0), "old", "after", "web_fetch", "WebFetch", "https://old.dev/", "old.dev")
	pgEvent(t, st, pgAt(10, 9, 1), "old", "after", "file_read", "Read", "/p/old.go", "")
	now := pgAt(23, 12, 0)
	day := pgAt(23, 0, 0)

	sv, err := summary.Sites(st, day, day, now)
	if err != nil {
		t.Fatal(err)
	}
	if len(sv.Sites) != 1 || sv.Sites[0].Visits != 2 || sv.Sites[0].Searches != 1 || !sv.Sites[0].New {
		t.Errorf("sites: %+v", sv.Sites)
	}
	if len(sv.Searches) != 1 {
		t.Errorf("searches: %+v", sv.Searches)
	}
	all, _ := summary.Sites(st, pgAt(1, 0, 0), day, now)
	for _, s := range all.Sites {
		if s.Domain == "old.dev" && s.New {
			t.Error("old.dev was first seen 13 days ago")
		}
	}
	fv, err := summary.Files(st, day, day, now)
	if err != nil {
		t.Fatal(err)
	}
	if len(fv.Files) != 2 || fv.Files[0].Path != "/p/Makefile" || fv.Files[1].Reads != 1 || len(fv.Commands) != 1 || fv.Commands[0].Name != "go" {
		t.Errorf("files %+v commands %+v", fv.Files, fv.Commands)
	}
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
}

func TestSessionIsEndedOnlyWhenItsNewestEventIsSessionEnd(t *testing.T) {
	st := pgStore(t)
	end := func(sess string, ts time.Time) { pgEvent(t, st, ts, sess, "after", "session_end", "", "", "") }
	pgEvent(t, st, pgAt(23, 9, 0), "closed", "after", "file_read", "Read", "/p/a.go", "")
	end("closed", pgAt(23, 9, 5))
	// Resumed after it ended.
	end("resumed", pgAt(23, 10, 0))
	pgEvent(t, st, pgAt(23, 10, 5), "resumed", "after", "file_read", "Read", "/p/a.go", "")

	got, err := summary.Sessions(st, pgAt(23, 12, 0), pgAt(23, 12, 0))
	if err != nil {
		t.Fatal(err)
	}
	ended := map[string]bool{}
	for _, s := range got {
		ended[s.ID] = s.Ended
	}
	if len(got) != 2 || !ended["closed"] || ended["resumed"] {
		t.Errorf("ended = %v, want only closed", ended)
	}
}

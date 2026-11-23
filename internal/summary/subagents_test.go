package summary_test

import (
	"encoding/json"
	"reflect"
	"testing"
	"time"

	"github.com/Jose-Maria-Martins/Garret/internal/adapter"
	"github.com/Jose-Maria-Martins/Garret/internal/store"
	"github.com/Jose-Maria-Martins/Garret/internal/summary"
	"github.com/Jose-Maria-Martins/Garret/internal/telemetry"
)

type fixtureRow struct {
	at           string // HH:MM:SS local on 2026-11-23
	phase, kind  string
	tool, target string
}

func clockAt(t *testing.T, hms string) time.Time {
	t.Helper()
	ts, err := time.ParseInLocation("2006-01-02 15:04:05", "2026-11-23 "+hms, time.Local)
	if err != nil {
		t.Fatal(err)
	}
	return ts
}

func openStore(t *testing.T) *store.Store {
	t.Helper()
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return st
}

func addRows(t *testing.T, st *store.Store, session string, rows []fixtureRow) {
	t.Helper()
	for _, r := range rows {
		ts := clockAt(t, r.at)
		id, err := st.InsertRaw("claude-code", ts, []byte("{}"))
		if err != nil {
			t.Fatal(err)
		}
		ev := adapter.Event{TS: ts, Agent: "claude-code", SessionID: session, Cwd: "/p", Phase: r.phase, Kind: r.kind, ToolName: r.tool, Target: r.target}
		if err := st.InsertEvents(id, []adapter.Event{ev}); err != nil {
			t.Fatal(err)
		}
	}
}

func runsOf(t *testing.T, st *store.Store, session string) []summary.Subagent {
	t.Helper()
	day, err := summary.Day(st, clockAt(t, "12:00:00"))
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range day.Sessions {
		if s.ID == session {
			if s.Subagents == nil {
				t.Fatal("Subagents is nil, want an empty list")
			}
			return s.Subagents
		}
	}
	t.Fatalf("session %s not found", session)
	return nil
}

func utc(t *testing.T, hms string) string { return store.FormatTime(clockAt(t, hms)) }

func TestSubagentRuns(t *testing.T) {
	agent := func(at, phase, target string) fixtureRow {
		return fixtureRow{at, phase, "subagent", "Agent", target}
	}
	typed := func(at, phase, typ string) fixtureRow { return fixtureRow{at, phase, "subagent", "", typ} }
	other := func(at string) fixtureRow { return fixtureRow{at, "none", "prompt", "", "hi"} }

	cases := []struct {
		name string
		rows []fixtureRow
		want func(t *testing.T) []summary.Subagent
	}{
		{
			name: "background implementer that finished",
			rows: []fixtureRow{
				other("15:00:00"),
				agent("15:03:59", "before", "implementer: X"),
				typed("15:04:00", "before", "implementer"),
				agent("15:04:00", "after", "implementer: X"),
				typed("15:08:54", "after", "implementer"),
			},
			want: func(t *testing.T) []summary.Subagent {
				return []summary.Subagent{{Type: "implementer", Description: "X", Start: utc(t, "15:03:59"), End: utc(t, "15:08:54")}}
			},
		},
		{
			name: "background implementer still running",
			rows: []fixtureRow{
				agent("15:03:59", "before", "implementer: X"),
				typed("15:04:00", "before", "implementer"),
				agent("15:04:00", "after", "implementer: X"),
			},
			want: func(t *testing.T) []summary.Subagent {
				return []summary.Subagent{{Type: "implementer", Description: "X", Start: utc(t, "15:03:59"), Running: true}}
			},
		},
		{
			name: "foreground web-fetch with no typed rows",
			rows: []fixtureRow{
				agent("15:45:18", "before", "web-fetch: Y"),
				agent("15:45:31", "after", "web-fetch: Y"),
			},
			want: func(t *testing.T) []summary.Subagent {
				return []summary.Subagent{{Type: "web-fetch", Description: "Y", Start: utc(t, "15:45:18"), End: utc(t, "15:45:31")}}
			},
		},
		{
			name: "agent call still waiting",
			rows: []fixtureRow{agent("15:45:18", "before", "web-fetch: Y")},
			want: func(t *testing.T) []summary.Subagent {
				return []summary.Subagent{{Type: "web-fetch", Description: "Y", Start: utc(t, "15:45:18"), Running: true}}
			},
		},
		{
			name: "failed agent call ends the run",
			rows: []fixtureRow{
				agent("16:00:00", "before", "explore: Z"),
				agent("16:00:05", "failed", "explore: Z"),
			},
			want: func(t *testing.T) []summary.Subagent {
				return []summary.Subagent{{Type: "explore", Description: "Z", Start: utc(t, "16:00:00"), End: utc(t, "16:00:05")}}
			},
		},
		{
			name: "typed pair with no agent call",
			rows: []fixtureRow{
				typed("17:00:00", "before", "Explore"),
				typed("17:01:00", "after", "Explore"),
				typed("17:05:00", "before", "Explore"),
			},
			want: func(t *testing.T) []summary.Subagent {
				return []summary.Subagent{
					{Type: "Explore", Start: utc(t, "17:00:00"), End: utc(t, "17:01:00")},
					{Type: "Explore", Start: utc(t, "17:05:00"), Running: true},
				}
			},
		},
		{
			name: "typed start of another type or far away is not the call's",
			rows: []fixtureRow{
				agent("18:00:00", "before", "implementer: A"),
				typed("18:00:02", "before", "Explore"),
				typed("18:00:30", "before", "implementer"),
				agent("18:00:40", "after", "implementer: A"),
			},
			want: func(t *testing.T) []summary.Subagent {
				return []summary.Subagent{
					{Type: "implementer", Description: "A", Start: utc(t, "18:00:00"), End: utc(t, "18:00:40")},
					{Type: "Explore", Start: utc(t, "18:00:02"), Running: true},
					{Type: "implementer", Start: utc(t, "18:00:30"), Running: true},
				}
			},
		},
		{
			name: "two runs of the same call pair first in, first out",
			rows: []fixtureRow{
				agent("19:00:00", "before", "web-fetch: Q"),
				agent("19:00:01", "before", "web-fetch: Q"),
				agent("19:00:10", "after", "web-fetch: Q"),
			},
			want: func(t *testing.T) []summary.Subagent {
				return []summary.Subagent{
					{Type: "web-fetch", Description: "Q", Start: utc(t, "19:00:00"), End: utc(t, "19:00:10")},
					{Type: "web-fetch", Description: "Q", Start: utc(t, "19:00:01"), Running: true},
				}
			},
		},
		{
			name: "no subagents",
			rows: []fixtureRow{other("09:00:00")},
			want: func(t *testing.T) []summary.Subagent { return []summary.Subagent{} },
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			st := openStore(t)
			addRows(t, st, "S", c.rows)
			got := runsOf(t, st, "S")
			if want := c.want(t); !reflect.DeepEqual(got, want) {
				t.Errorf("runs =\n %+v\nwant\n %+v", got, want)
			}
		})
	}
}

func TestSubagentRunsDoNotChangeCountsOrEvents(t *testing.T) {
	st := openStore(t)
	addRows(t, st, "S", []fixtureRow{
		{"15:03:59", "before", "subagent", "Agent", "implementer: X"},
		{"15:04:00", "after", "subagent", "Agent", "implementer: X"},
		{"15:05:00", "after", "shell", "Bash", "ls"},
	})
	day, err := summary.Day(st, clockAt(t, "12:00:00"))
	if err != nil {
		t.Fatal(err)
	}
	if day.Counts.Sessions != 1 || day.Counts.Commands != 1 {
		t.Errorf("counts = %+v", day.Counts)
	}
	// The matched "before" row is still hidden from the event list.
	if n := len(day.Sessions[0].Events); n != 2 {
		t.Errorf("%d events, want 2: %+v", n, day.Sessions[0].Events)
	}
}

func usageRec(at time.Time, id, session, service, agent, model string, cost float64) telemetry.Record {
	return telemetry.Record{TS: at, Name: "api_request", SessionID: session, Service: service,
		API: &telemetry.APIRequest{Model: model, CostUSD: cost, InputTokens: 100, AgentName: agent, RequestID: id}}
}

func TestSessionSurfaceModelAndSubagentModels(t *testing.T) {
	st := openStore(t)
	at := clockAt(t, "15:00:00")
	run := []fixtureRow{
		{"15:00:00", "before", "subagent", "Agent", "implementer: X"},
		{"15:00:01", "after", "subagent", "Agent", "implementer: X"},
		{"15:00:02", "before", "subagent", "Agent", "helper: Y"},
		{"15:00:03", "after", "subagent", "Agent", "helper: Y"},
		{"15:00:04", "before", "subagent", "Agent", "none: Z"},
		{"15:00:05", "after", "subagent", "Agent", "none: Z"},
	}
	for _, s := range []string{"tab", "cli", "plain", "bare"} {
		addRows(t, st, s, run)
	}
	hook := func(payload string) {
		if _, err := st.InsertRaw("claude-code", at, []byte(payload)); err != nil {
			t.Fatal(err)
		}
	}
	hook(`{"hook_event_name":"SessionStart","session_id":"tab","model":"claude-sonnet-5-5","session_title":"Fix the thing"}`)
	// "bare" has no telemetry, so its hook model is the fallback.
	hook(`{"hook_event_name":"SessionStart","session_id":"bare","model":"claude-haiku-5-5"}`)
	recs := []telemetry.Record{
		// "tab": telemetry's main-loop model (Opus) wins over the hook model.
		usageRec(at, "t1", "tab", "claude-code-desktop", "", "claude-opus-5-5", 5),
		usageRec(at, "t2", "tab", "claude-code-desktop", "implementer", "claude-sonnet-5-5", 2),
		usageRec(at, "t3", "tab", "claude-code-desktop", "implementer", "claude-haiku-5-5", 1),
		usageRec(at, "t4", "tab", "claude-code-desktop", "custom", "claude-haiku-5-5", 1),
		// "cli": no hook model, so the costliest main-loop model; agent "custom" serves other types.
		usageRec(at, "c1", "cli", "claude-code", "", "claude-haiku-5-5", 1),
		usageRec(at, "c2", "cli", "claude-code", "", "claude-opus-5-5", 3),
		usageRec(at, "c3", "cli", "claude-code", "custom", "claude-sonnet-5-5", 1),
		// "plain": a service we do not know.
		usageRec(at, "p1", "plain", "something-else", "", "claude-opus-5-5", 1),
	}
	if err := st.InsertTelemetry(at, recs); err != nil {
		t.Fatal(err)
	}
	day, err := summary.Day(st, at)
	if err != nil {
		t.Fatal(err)
	}
	by := map[string]summary.Session{}
	for _, s := range day.Sessions {
		by[s.ID] = s
	}
	models := func(s summary.Session) []string {
		var m []string
		for _, r := range s.Subagents {
			m = append(m, r.Model)
		}
		return m
	}
	tab := by["tab"]
	if tab.Title != "Fix the thing" || tab.Surface != "code-tab" || tab.Model != "claude-opus-5-5" {
		t.Errorf("tab = %q %q %q", tab.Title, tab.Surface, tab.Model)
	}
	// implementer: its own rows (Sonnet costs most); helper and none: "custom" (Haiku).
	if got, want := models(tab), []string{"claude-sonnet-5-5", "claude-haiku-5-5", "claude-haiku-5-5"}; !reflect.DeepEqual(got, want) {
		t.Errorf("tab subagent models = %v, want %v", got, want)
	}
	cli := by["cli"]
	if cli.Surface != "cli" || cli.Model != "claude-opus-5-5" || cli.Title != "" {
		t.Errorf("cli = %q %q %q", cli.Title, cli.Surface, cli.Model)
	}
	if got, want := models(cli), []string{"claude-sonnet-5-5", "claude-sonnet-5-5", "claude-sonnet-5-5"}; !reflect.DeepEqual(got, want) {
		t.Errorf("cli subagent models = %v, want %v", got, want)
	}
	if p := by["plain"]; p.Surface != "" || p.Model != "claude-opus-5-5" {
		t.Errorf("plain = %q %q", p.Surface, p.Model)
	}
	bare := by["bare"]
	if bare.Surface != "" || bare.Model != "claude-haiku-5-5" || bare.Usage != nil {
		t.Errorf("bare = %q %q %v", bare.Surface, bare.Model, bare.Usage)
	}
	if got := models(bare); !reflect.DeepEqual(got, []string{"", "", ""}) {
		t.Errorf("bare subagent models = %v", got)
	}

	// Splitting usage rows by agent name must not change any sum.
	if u := tab.Usage; u == nil || u.Requests != 4 || u.CostUSD != 9 || len(u.Models) != 3 {
		t.Errorf("tab usage = %+v", u)
	}
	if u := day.Usage; u.Requests != 8 || u.CostUSD != 15 {
		t.Errorf("day usage = %+v", u.Tally)
	}
	var opus summary.ModelUsage
	for _, m := range tab.Usage.Models {
		if m.Model == "claude-haiku-5-5" {
			opus = m
		}
	}
	if opus.Requests != 2 || opus.CostUSD != 2 {
		t.Errorf("haiku across two agent names = %+v", opus)
	}

	// The JSON has the new fields, and subagents is a list even when empty.
	b, _ := json.Marshal(by["plain"])
	var j map[string]any
	if err := json.Unmarshal(b, &j); err != nil {
		t.Fatal(err)
	}
	if _, ok := j["subagents"].([]any); !ok {
		t.Errorf("subagents json = %v", j["subagents"])
	}
}

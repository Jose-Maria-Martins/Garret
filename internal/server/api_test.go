package server

import (
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Jose-Maria-Martins/Garret/internal/adapter"
	"github.com/Jose-Maria-Martins/Garret/internal/store"
	"github.com/Jose-Maria-Martins/Garret/internal/telemetry"
)

func apiEvent(t *testing.T, st *store.Store, ts time.Time, sess, kind, tool, target, domain string) {
	t.Helper()
	id, err := st.InsertRaw("claude-code", ts, []byte("{}"))
	if err != nil {
		t.Fatal(err)
	}
	e := adapter.Event{TS: ts, Agent: "claude-code", SessionID: sess, Cwd: "/p", Phase: "after", Kind: kind, ToolName: tool, Target: target, Domain: domain}
	if err := st.InsertEvents(id, []adapter.Event{e}); err != nil {
		t.Fatal(err)
	}
}

func apiLocal(month time.Month, day, h, m int) time.Time {
	return time.Date(2026, month, day, h, m, 0, 0, time.Local)
}

func apiSeed(t *testing.T, st *store.Store) {
	t.Helper()
	// "edge" lives on the 9th at 23:59 and the 10th at 00:00.
	apiEvent(t, st, apiLocal(3, 9, 23, 59), "edge", "file_read", "Read", "/p/a.go", "")
	apiEvent(t, st, apiLocal(3, 10, 0, 0), "edge", "web_fetch", "WebFetch", "https://x.dev/", "x.dev")
	apiEvent(t, st, apiLocal(3, 10, 9, 0), "other", "mcp_call", "mcp__gh__get", "gh/get", "")
	apiEvent(t, st, apiLocal(3, 10, 9, 1), "other", "web_search", "WebSearch", "x.dev docs", "")
	apiEvent(t, st, apiLocal(3, 10, 9, 2), "other", "prompt", "", "do the thing", "")
	ts := apiLocal(3, 10, 9, 3)
	rec := telemetry.Record{TS: ts, Name: telemetry.APIName, SessionID: "other", Service: "claude-code", Attrs: map[string]any{},
		API: &telemetry.APIRequest{Model: "claude-opus-5-5", CostUSD: 1.25, InputTokens: 10, OutputTokens: 5, RequestID: "r1"}}
	if err := st.InsertTelemetry(ts, []telemetry.Record{rec}); err != nil {
		t.Fatal(err)
	}
}

func getJSON(t *testing.T, s *Server, path string, v any) {
	t.Helper()
	rec := get(s, path)
	if rec.Code != 200 {
		t.Fatalf("%s = %d %s", path, rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Errorf("%s content type %q", path, ct)
	}
	if err := json.Unmarshal(rec.Body.Bytes(), v); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
}

func TestRangeEndpointsShapesAndEdges(t *testing.T) {
	s, st := newTest(t)
	apiSeed(t, st)
	day := func(d string) string { return "from=2026-03-" + d + "&to=2026-03-" + d }

	var sessions []map[string]any
	getJSON(t, s, "/api/sessions?"+day("10"), &sessions)
	if len(sessions) != 2 {
		t.Fatalf("the 10th has 2 sessions, got %d", len(sessions))
	}
	getJSON(t, s, "/api/sessions?"+day("09"), &sessions)
	if len(sessions) != 1 || sessions[0]["id"] != "edge" || sessions[0]["tools"] != float64(2) {
		t.Errorf("the 9th has edge, whole: %v", sessions)
	}
	getJSON(t, s, "/api/sessions?"+day("11"), &sessions)
	if len(sessions) != 0 {
		t.Errorf("the 11th is empty: %v", sessions)
	}
	if rec := get(s, "/api/sessions?"+day("11")); strings.TrimSpace(rec.Body.String()) != "[]" {
		t.Errorf("an empty list is [], got %q", rec.Body.String())
	}

	var models struct {
		Total struct {
			Requests int `json:"requests"`
		} `json:"total"`
		Days    []struct{ Date string } `json:"days"`
		ByAgent []map[string]any        `json:"by_agent"`
	}
	getJSON(t, s, "/api/models?from=2026-03-09&to=2026-03-11", &models)
	if models.Total.Requests != 1 || len(models.Days) != 3 || len(models.ByAgent) != 1 {
		t.Errorf("models: %+v", models)
	}

	var agents struct {
		Surfaces  []map[string]any `json:"surfaces"`
		Subagents []map[string]any `json:"subagents"`
		MCP       []struct {
			Server string `json:"server"`
			Calls  int    `json:"calls"`
		} `json:"mcp"`
	}
	getJSON(t, s, "/api/agents?"+day("10"), &agents)
	if len(agents.MCP) != 1 || agents.MCP[0].Server != "gh" || agents.Subagents == nil {
		t.Errorf("agents: %+v", agents)
	}

	var sites struct {
		Sites []struct {
			Domain   string `json:"domain"`
			Visits   int    `json:"visits"`
			Searches int    `json:"searches"`
		} `json:"sites"`
		Searches []map[string]any `json:"searches"`
	}
	getJSON(t, s, "/api/sites?"+day("10"), &sites)
	if len(sites.Sites) != 1 || sites.Sites[0].Domain != "x.dev" || sites.Sites[0].Searches != 1 || len(sites.Searches) != 1 {
		t.Errorf("sites: %+v", sites)
	}

	var files struct {
		Files    []map[string]any `json:"files"`
		Commands []map[string]any `json:"commands"`
	}
	getJSON(t, s, "/api/files?from=2026-03-09&to=2026-03-10", &files)
	if len(files.Files) != 1 || files.Commands == nil {
		t.Errorf("files: %+v", files)
	}
}

func TestSessionEndpoint(t *testing.T) {
	s, st := newTest(t)
	apiSeed(t, st)
	var d struct {
		ID      string `json:"id"`
		Start   string `json:"start"`
		Prompts []struct {
			Text   string `json:"text"`
			Events []any  `json:"events"`
		} `json:"prompts"`
		Usage struct {
			Requests int `json:"requests"`
		} `json:"usage"`
		Sites []map[string]any `json:"sites"`
	}
	getJSON(t, s, "/api/session/"+url.PathEscape("other"), &d)
	if d.ID != "other" || d.Usage.Requests != 1 || len(d.Prompts) != 2 || d.Prompts[1].Text != "do the thing" {
		t.Errorf("session: %+v", d)
	}
	if rec := get(s, "/api/session/nope"); rec.Code != 404 {
		t.Errorf("unknown session = %d, want 404", rec.Code)
	}
}

func TestRangeEndpointsRefuseBadInput(t *testing.T) {
	s, _ := newTest(t)
	for _, q := range []string{
		"from=nope", "to=2026-13-01", "from=2026-03-11&to=2026-03-10",
		"from=2025-01-01&to=2026-03-10", "from=2026-3-1",
	} {
		for _, p := range []string{"sessions", "models", "agents", "sites", "files"} {
			if rec := get(s, "/api/"+p+"?"+q); rec.Code != 400 {
				t.Errorf("/api/%s?%s = %d, want 400", p, q, rec.Code)
			}
		}
	}
	if rec := get(s, "/api/sessions"); rec.Code != 200 {
		t.Errorf("no range means today, got %d", rec.Code)
	}
	if rec := post(s, "/api/sessions", ""); rec.Code != 405 {
		t.Errorf("POST /api/sessions = %d, want 405", rec.Code)
	}
}

func TestDataEndpointHidesServerSecrets(t *testing.T) {
	s, st := newTest(t)
	home, proj := t.TempDir(), t.TempDir()
	s.home = home
	s.SettingsPath = filepath.Join(home, "settings.json")
	if err := os.WriteFile(filepath.Join(home, ".claude.json"), []byte(`{"mcpServers":{"memory":{"type":"stdio","command":"npx","args":["SECRET-ARG"],"env":{"K":"SECRET-ENV"}},"remote":{"type":"http","url":"https://host.example/mcp","headers":{"Authorization":"SECRET-HEADER"}}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	post(s, "/hooks/claude-code", sessionStart("S1", proj))
	waitUntil(t, "the session to be stored", func() bool { tot, _ := st.Totals(); return tot.Raw >= 2 })
	s.Drain()

	rec := get(s, "/api/data")
	if rec.Code != 200 {
		t.Fatalf("/api/data = %d %s", rec.Code, rec.Body.String())
	}
	for _, secret := range []string{"SECRET-ARG", "SECRET-ENV", "SECRET-HEADER", "npx", "host.example"} {
		if strings.Contains(rec.Body.String(), secret) {
			t.Errorf("/api/data leaks %q", secret)
		}
	}
	var d struct {
		Data    map[string]any `json:"data"`
		Prune   map[string]any `json:"prune"`
		Sources struct {
			Hooks []struct {
				Agent     string `json:"agent"`
				Installed bool   `json:"installed"`
			} `json:"hooks"`
		} `json:"sources"`
		Counts    map[string]any `json:"counts"`
		Inventory struct {
			MCP []struct {
				Name  string `json:"name"`
				Scope string `json:"scope"`
			} `json:"mcp"`
			Agents []string `json:"agents"`
		} `json:"inventory"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &d); err != nil {
		t.Fatal(err)
	}
	if len(d.Inventory.MCP) != 2 || d.Inventory.Agents == nil {
		t.Errorf("inventory: %+v", d.Inventory)
	}
	if len(d.Sources.Hooks) == 0 || d.Sources.Hooks[0].Installed {
		t.Errorf("hooks should read the override file, which has none: %+v", d.Sources.Hooks)
	}
	if d.Data["db_bytes"] == nil || d.Prune["freed"] == nil || d.Counts["events"] == nil {
		t.Errorf("data, prune or counts missing: %v", d)
	}
}

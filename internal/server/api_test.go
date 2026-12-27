package server

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Jose-Maria-Martins/Garret/internal/adapter"
	"github.com/Jose-Maria-Martins/Garret/internal/app"
	"github.com/Jose-Maria-Martins/Garret/internal/store"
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

func TestAppEndpoint(t *testing.T) {
	s, st := newTest(t)
	var empty map[string]any
	getJSON(t, s, "/api/app", &empty)
	for _, list := range []string{"chats", "subs", "asks", "steps", "reqs", "found", "cleared", "tools", "changed"} {
		if l, ok := empty[list].([]any); !ok || len(l) != 0 {
			t.Errorf("%s of an empty database = %v, want []", list, empty[list])
		}
	}
	if empty["days"] != float64(90) || empty["since"] != empty["now"] || empty["older"] != false {
		t.Errorf("empty = %v", empty)
	}

	apiEvent(t, st, time.Now().Add(-time.Hour), "s", "file_read", "Read", "/p/a.go", "")
	apiEvent(t, st, time.Now().AddDate(0, 0, -10), "s", "file_read", "Read", "/p/old.go", "")
	var app struct {
		Older bool             `json:"older"`
		Steps []map[string]any `json:"steps"`
	}
	getJSON(t, s, "/api/app?days=1", &app)
	if !app.Older || len(app.Steps) != 1 || app.Steps[0]["path"] != "/p/a.go" {
		t.Errorf("one day = %+v", app)
	}

	for _, q := range []string{"days=0", "days=401", "days=nope"} {
		if rec := get(s, "/api/app?"+q); rec.Code != 400 {
			t.Errorf("/api/app?%s = %d, want 400", q, rec.Code)
		}
	}
	if rec := post(s, "/api/app", ""); rec.Code != 405 {
		t.Errorf("POST /api/app = %d, want 405", rec.Code)
	}
	for _, p := range []string{"day", "sessions", "session/x", "models", "agents", "sites", "files"} {
		if rec := get(s, "/api/"+p); rec.Code != 404 {
			t.Errorf("/api/%s = %d, want 404", p, rec.Code)
		}
	}
	s.Drain()
}

func TestLooks(t *testing.T) {
	s, st := newTest(t)
	page := "http://" + app.Addr
	look := func(path, origin string) int {
		req := httptest.NewRequest("POST", page+path, nil)
		req.RemoteAddr = "127.0.0.1:50000"
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		rec := httptest.NewRecorder()
		s.Handler().ServeHTTP(rec, req)
		return rec.Code
	}
	id := "delete:toolu_1"
	for _, x := range []struct {
		path, origin string
		want         int
	}{
		{"/looks/" + id + "?fine=1", "", 403},
		{"/looks/" + id + "?fine=1", "http://evil.example", 403},
		{"/looks/" + id + "?fine=1", app.Addr, 403},                 // no scheme
		{"/looks/" + id + "?fine=1", "http://localhost:47600", 403}, // another of our names
		{"/looks/nonsense:toolu_1?fine=1", page, 400},
		{"/looks/delete:" + strings.Repeat("x", 200) + "?fine=1", page, 400},
		{"/looks/" + id, page, 400},
		{"/looks/" + id + "?fine=2", page, 400},
		{"/looks/sign:toolu_1?fine=1", page, 400},
		{"/looks/sign:" + strings.Repeat("a", 63) + "?fine=1", page, 400},
		{"/looks/sign:" + strings.Repeat("A", 64) + "?fine=1", page, 400},
		{"/looks/sign:" + strings.Repeat("a", 64) + "x?fine=1", page, 400},
	} {
		if got := look(x.path, x.origin); got != x.want {
			t.Errorf("%s from %q = %d, want %d", x.path, x.origin, got, x.want)
		}
	}
	if ids, _ := st.Looks(); len(ids) != 0 {
		t.Fatalf("a refused request was stored: %v", ids)
	}
	for range 2 {
		if got := look("/looks/"+id+"?fine=1", page); got != 204 {
			t.Fatalf("fine=1 = %d", got)
		}
	}
	var reply struct {
		Cleared []string `json:"cleared"`
	}
	getJSON(t, s, "/api/app", &reply)
	if len(reply.Cleared) != 1 || reply.Cleared[0] != id {
		t.Errorf("cleared = %v", reply.Cleared)
	}
	if got := look("/looks/"+id+"?fine=0", page); got != 204 {
		t.Fatalf("fine=0 = %d", got)
	}
	if ids, _ := st.Looks(); len(ids) != 0 {
		t.Errorf("after fine=0: %v", ids)
	}
	// The red signs of a skill or agent are marked by the fingerprint of its files.
	sign := "sign:" + strings.Repeat("0f", 32)
	if got := look("/looks/"+sign+"?fine=1", page); got != 204 {
		t.Fatalf("a sign = %d", got)
	}
	if ids, _ := st.Looks(); len(ids) != 1 || ids[0] != sign {
		t.Errorf("a sign stored as %v", ids)
	}
	s.Drain()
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

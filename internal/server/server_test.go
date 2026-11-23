package server

import (
	"encoding/json"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	_ "github.com/Jose-Maria-Martins/Garret/internal/adapter/claudecode"
	"github.com/Jose-Maria-Martins/Garret/internal/app"
	"github.com/Jose-Maria-Martins/Garret/internal/store"
)

func newTest(t *testing.T) (*Server, *store.Store) {
	t.Helper()
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	s := New(st, app.Port)
	s.StartWriter()
	return s, st
}

func post(s *Server, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest("POST", "http://"+app.Addr+path, strings.NewReader(body))
	req.RemoteAddr = "127.0.0.1:50000"
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	return rec
}

func TestPostStoresRawByteForByte(t *testing.T) {
	s, st := newTest(t)
	payload := "{ \"hook_event_name\" :\"SessionStart\",\n \"source\":\"startup\", \"x\": \"é&<>\" }  "
	rec := post(s, "/hooks/claude-code", payload)
	if rec.Code != 200 || rec.Body.String() != "{}" {
		t.Fatalf("reply = %d %q", rec.Code, rec.Body.String())
	}
	s.Drain()
	raw, err := st.GetRaw(1)
	if err != nil {
		t.Fatal(err)
	}
	if raw.Payload != payload || raw.Agent != "claude-code" {
		t.Fatalf("stored %q (%s), want %q", raw.Payload, raw.Agent, payload)
	}
}

func TestOversizedBodyIsTruncatedAndMarked(t *testing.T) {
	s, st := newTest(t)
	big := strings.Repeat("a", MaxBody+500)
	rec := post(s, "/hooks/claude-code", big)
	if rec.Code != 200 || rec.Body.String() != "{}" {
		t.Fatalf("reply = %d %q", rec.Code, rec.Body.String())
	}
	s.Drain()
	raw, err := st.GetRaw(1)
	if err != nil {
		t.Fatal(err)
	}
	var w struct {
		Truncated     bool   `json:"truncated"`
		OriginalBytes int    `json:"original_bytes"`
		Head          string `json:"head"`
	}
	if err := json.Unmarshal([]byte(raw.Payload), &w); err != nil {
		t.Fatal(err)
	}
	if !w.Truncated || w.OriginalBytes != MaxBody+500 || len(w.Head) != MaxBody {
		t.Fatalf("wrapper wrong: truncated=%v original=%d head=%d", w.Truncated, w.OriginalBytes, len(w.Head))
	}
}

func TestWrongHostRefused(t *testing.T) {
	s, st := newTest(t)
	ts := httptest.NewServer(s.Handler())
	defer ts.Close()
	for host, want := range map[string]int{
		"evil.example:47600": 403,
		"127.0.0.1:1234":     403,
		"127.0.0.1:47600":    200,
		"localhost:47600":    200,
	} {
		req, _ := http.NewRequest("POST", ts.URL+"/hooks/claude-code", strings.NewReader("{}"))
		req.Host = host
		resp, err := ts.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != want {
			t.Errorf("Host %q: status %d, want %d", host, resp.StatusCode, want)
		}
	}
	s.Drain()
	tot, _ := st.Totals()
	if tot.Raw != 2 {
		t.Errorf("stored %d raw rows, want 2 (refused requests must store nothing)", tot.Raw)
	}
}

func TestForeignOriginRefused(t *testing.T) {
	s, _ := newTest(t)
	for origin, want := range map[string]int{
		"https://evil.example":   403,
		"null":                   403,
		"http://" + app.Addr:     200,
		"http://localhost:47600": 200,
		"":                       200,
	} {
		req := httptest.NewRequest("POST", "http://"+app.Addr+"/hooks/claude-code", strings.NewReader("{}"))
		req.RemoteAddr = "127.0.0.1:5000"
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		rec := httptest.NewRecorder()
		s.Handler().ServeHTTP(rec, req)
		if rec.Code != want {
			t.Errorf("origin %q: got %d, want %d", origin, rec.Code, want)
		}
	}
}

func TestNonLoopbackAndNonGetAPIRefused(t *testing.T) {
	s, _ := newTest(t)
	req := httptest.NewRequest("POST", "http://"+app.Addr+"/hooks/claude-code", strings.NewReader("{}"))
	req.RemoteAddr = "192.168.1.20:5000"
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	if rec.Code != 403 {
		t.Errorf("non-loopback: %d", rec.Code)
	}
	if rec := post(s, "/api/status", ""); rec.Code != 405 {
		t.Errorf("POST /api/status: %d, want 405", rec.Code)
	}
	s.Drain()
}

func TestFullQueueDropsAndStillReplies(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	s := New(st, app.Port) // writer not started: the queue fills
	for i := 0; i < QueueSize+3; i++ {
		rec := post(s, "/hooks/claude-code", "{}")
		if rec.Code != 200 || rec.Body.String() != "{}" {
			t.Fatalf("reply %d: %d %q", i, rec.Code, rec.Body.String())
		}
	}
	if s.Dropped() != 3 {
		t.Fatalf("dropped = %d, want 3", s.Dropped())
	}
	done := make(chan struct{})
	go func() { s.Drain(); close(done) }()
	select {
	case <-done:
	case <-time.After(60 * time.Second):
		t.Fatal("drain did not finish")
	}
}

func get(s *Server, path string) *httptest.ResponseRecorder {
	req := httptest.NewRequest("GET", "http://"+app.Addr+path, nil)
	req.RemoteAddr = "127.0.0.1:50000"
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	return rec
}

func TestAPIAndDashboard(t *testing.T) {
	s, _ := newTest(t)
	post(s, "/hooks/claude-code", `{"session_id":"s1","hook_event_name":"PostToolUse","tool_name":"Bash","tool_input":{"command":"ls"},"tool_response":{}}`)
	s.Drain()

	var day struct {
		Counts struct {
			Sessions int `json:"sessions"`
			Commands int `json:"commands"`
		} `json:"counts"`
	}
	rec := get(s, "/api/day")
	if rec.Code != 200 {
		t.Fatalf("/api/day = %d", rec.Code)
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &day); err != nil || day.Counts.Sessions != 1 || day.Counts.Commands != 1 {
		t.Errorf("/api/day = %s (%v)", rec.Body.String(), err)
	}
	if rec := get(s, "/api/day?date=nope"); rec.Code != 400 {
		t.Errorf("bad date = %d", rec.Code)
	}
	if rec := get(s, "/api/raw/1"); rec.Code != 200 || !strings.Contains(rec.Body.String(), `"session_id":"s1"`) {
		t.Errorf("/api/raw/1 = %d %s", rec.Code, rec.Body.String())
	}
	if rec := get(s, "/api/raw/999"); rec.Code != 404 {
		t.Errorf("/api/raw/999 = %d", rec.Code)
	}
	var st Status
	if err := json.Unmarshal(get(s, "/api/status").Body.Bytes(), &st); err != nil || !st.Running || st.Raw != 1 || st.Events != 1 {
		t.Errorf("/api/status = %+v (%v)", st, err)
	}
	if rec := get(s, "/"); rec.Code != 200 || !strings.Contains(rec.Body.String(), "<title>Garret</title>") {
		t.Errorf("/ = %d", rec.Code)
	}
}

func TestDashboardNeverUsesInnerHTML(t *testing.T) {
	files, err := fs.Glob(webFS, "web/*.js")
	if err != nil || len(files) < 3 {
		t.Fatalf("script files = %v, %v", files, err)
	}
	for _, name := range files {
		data, err := webFS.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		var code []string
		for _, line := range strings.Split(string(data), "\n") {
			if !strings.HasPrefix(strings.TrimSpace(line), "//") { // comments may mention the rule
				code = append(code, line)
			}
		}
		for _, bad := range []string{"innerHTML", "outerHTML", "insertAdjacentHTML", "document.write", "setAttribute(\"style\"", "setAttribute('style'"} {
			if strings.Contains(strings.Join(code, "\n"), bad) {
				t.Errorf("%s uses %s", name, bad)
			}
		}
	}
}

func TestDashboardHasNoInlineScriptOrStyle(t *testing.T) {
	data, err := webFS.ReadFile("web/index.html")
	if err != nil {
		t.Fatal(err)
	}
	page := strings.ToLower(string(data))
	for _, bad := range []string{"<style", "style=", "onclick=", "<script>"} {
		if strings.Contains(page, bad) {
			t.Errorf("index.html contains %q, which the Content-Security-Policy blocks", bad)
		}
	}
}

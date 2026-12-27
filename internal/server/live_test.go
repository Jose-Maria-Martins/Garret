package server

import (
	"bufio"
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Jose-Maria-Martins/Garret/internal/app"
)

// serveLive runs the real HTTP server (the same one Run builds) on a free port, with
// short timeouts so a test can show that a stream outlives them.
func serveLive(t *testing.T, s *Server, timeout time.Duration) (base string, srv *http.Server) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	s.hosts[ln.Addr().String()] = true
	srv = s.httpServer()
	srv.ReadTimeout, srv.WriteTimeout = timeout, timeout
	go srv.Serve(ln)
	t.Cleanup(func() { srv.Close() })
	return "http://" + ln.Addr().String(), srv
}

// stream is an open /api/live response read line by line.
type stream struct {
	resp  *http.Response
	lines chan string
}

func openStream(t *testing.T, base string) *stream {
	t.Helper()
	resp, err := http.Get(base + "/api/live")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { resp.Body.Close() })
	st := &stream{resp: resp, lines: make(chan string, 256)}
	go func() {
		defer close(st.lines)
		sc := bufio.NewScanner(resp.Body)
		for sc.Scan() {
			st.lines <- sc.Text()
		}
	}()
	return st
}

// next returns the next line, or "" and false if the stream ended or nothing came in time.
func (st *stream) next(d time.Duration) (string, bool) {
	select {
	case l, ok := <-st.lines:
		return l, ok
	case <-time.After(d):
		return "", false
	}
}

// event reads one "event:" and its "data:" line, skipping comments and blank lines.
func (st *stream) event(t *testing.T) (name, data string) {
	t.Helper()
	for {
		l, ok := st.next(5 * time.Second)
		if !ok {
			t.Fatal("no event arrived")
		}
		switch {
		case strings.HasPrefix(l, "event: "):
			name = strings.TrimPrefix(l, "event: ")
		case strings.HasPrefix(l, "data: "):
			return name, strings.TrimPrefix(l, "data: ")
		}
	}
}

const hookBody = `{"session_id":"live1","hook_event_name":"PostToolUse","tool_name":"Bash","tool_input":{"command":"ls"},"tool_response":{}}`

func postHook(t *testing.T, base string) {
	t.Helper()
	resp, err := http.Post(base+"/hooks/claude-code", "application/json", strings.NewReader(hookBody))
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 || string(b) != "{}" {
		t.Fatalf("hook reply = %d %q", resp.StatusCode, b)
	}
}

func TestLiveStreamsAHookAsARow(t *testing.T) {
	s, _ := newTest(t)
	base, _ := serveLive(t, s, 10*time.Second)
	st := openStream(t, base)
	if ct := st.resp.Header.Get("Content-Type"); ct != "text/event-stream" {
		t.Errorf("Content-Type = %q", ct)
	}
	if cc := st.resp.Header.Get("Cache-Control"); cc != "no-store" {
		t.Errorf("Cache-Control = %q", cc)
	}
	if l, _ := st.next(5 * time.Second); l != ": ok" {
		t.Fatalf("first line = %q, want the ok comment", l)
	}
	postHook(t, base)
	name, data := st.event(t)
	if name != "row" || !strings.Contains(data, `"session_id":"live1"`) || !strings.Contains(data, `"kind":"shell"`) || !strings.Contains(data, `"id":1`) {
		t.Errorf("event %q data %s", name, data)
	}
	s.Drain()
}

func TestLiveStreamOutlivesServerTimeouts(t *testing.T) {
	s, _ := newTest(t)
	base, _ := serveLive(t, s, 200*time.Millisecond)
	st := openStream(t, base)
	if l, _ := st.next(5 * time.Second); l != ": ok" {
		t.Fatalf("first line = %q", l)
	}
	time.Sleep(700 * time.Millisecond) // three times the read and write timeouts
	postHook(t, base)
	if name, _ := st.event(t); name != "row" {
		t.Errorf("event after the timeouts = %q", name)
	}
	s.Drain()
}

func TestSlowSubscriberDoesNotDelayTheWriterOrTheReply(t *testing.T) {
	s, st := newTest(t)
	_, unsub, ok := s.hub.subscribe() // never read
	if !ok {
		t.Fatal("subscribe failed")
	}
	defer unsub()
	start := time.Now()
	const n = subscriberBuffer * 3
	for i := 0; i < n; i++ {
		if rec := post(s, "/hooks/claude-code", hookBody); rec.Code != 200 || rec.Body.String() != "{}" {
			t.Fatalf("reply %d = %d %q", i, rec.Code, rec.Body.String())
		}
	}
	s.Drain()
	if tot, _ := st.Totals(); tot.Raw != n || tot.Events != n {
		t.Errorf("stored %d raw and %d events, want %d each", tot.Raw, tot.Events, n)
	}
	if d := time.Since(start); d > 20*time.Second {
		t.Errorf("took %v", d)
	}

	// publish itself never waits on a full subscriber.
	t0 := time.Now()
	for i := 0; i < 10000; i++ {
		s.hub.publish("row", []byte("{}"))
	}
	if d := time.Since(t0); d > time.Second {
		t.Errorf("10000 publishes to a full subscriber took %v", d)
	}
}

func TestSeventeenthSubscriberGets503(t *testing.T) {
	s, _ := newTest(t)
	var unsubs []func()
	for i := 0; i < maxSubscribers; i++ {
		_, unsub, ok := s.hub.subscribe()
		if !ok {
			t.Fatalf("subscriber %d refused", i+1)
		}
		unsubs = append(unsubs, unsub)
	}
	if rec := get(s, "/api/live"); rec.Code != http.StatusServiceUnavailable {
		t.Errorf("17th stream = %d, want 503", rec.Code)
	}
	unsubs[0]()
	if _, unsub, ok := s.hub.subscribe(); !ok {
		t.Error("a freed place was not reusable")
	} else {
		unsub()
	}
	for _, u := range unsubs {
		u() // safe to repeat
	}
	s.Drain()
}

func TestLiveIsGuarded(t *testing.T) {
	s, _ := newTest(t)
	if rec := post(s, "/api/live", ""); rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST /api/live = %d, want 405", rec.Code)
	}
	req := httptest.NewRequest("GET", "http://"+app.Addr+"/api/live", nil)
	req.RemoteAddr = "192.168.1.20:5000"
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	if rec.Code != 403 {
		t.Errorf("non-loopback = %d, want 403", rec.Code)
	}
	req = httptest.NewRequest("GET", "http://"+app.Addr+"/api/live", nil)
	req.RemoteAddr = "127.0.0.1:5000"
	req.Header.Set("Origin", "https://evil.example")
	rec = httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	if rec.Code != 403 {
		t.Errorf("foreign origin = %d, want 403", rec.Code)
	}
	s.Drain()
}

func TestShutdownWithAnOpenStreamReturnsPromptly(t *testing.T) {
	s, _ := newTest(t)
	base, srv := serveLive(t, s, 10*time.Second)
	st := openStream(t, base)
	if l, _ := st.next(5 * time.Second); l != ": ok" {
		t.Fatalf("first line = %q", l)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	start := time.Now()
	if err := srv.Shutdown(ctx); err != nil {
		t.Fatalf("shutdown: %v", err)
	}
	if d := time.Since(start); d > 2*time.Second {
		t.Errorf("shutdown took %v with a stream open", d)
	}
	for { // the stream ends
		if _, ok := st.next(2 * time.Second); !ok {
			break
		}
	}
	s.Drain()
}

func TestUsageEventAfterTelemetry(t *testing.T) {
	s, _ := newTest(t)
	ch, unsub, ok := s.hub.subscribe()
	if !ok {
		t.Fatal("subscribe failed")
	}
	defer unsub()
	postLogs(s, "application/json", fixture(t))
	select {
	case m := <-ch:
		if m.name != "usage" || string(m.data) != "{}" {
			t.Errorf("message = %q %s", m.name, m.data)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("no usage event")
	}
	s.Drain()
}

func TestSecurityHeadersOnEveryResponse(t *testing.T) {
	s, _ := newTest(t)
	want := map[string]string{
		"Content-Security-Policy": "default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self' data: blob:; media-src 'self' blob:; connect-src 'self'; font-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'",
		"X-Content-Type-Options":  "nosniff",
		"Referrer-Policy":         "no-referrer",
	}
	check := func(name string, h http.Header) {
		for k, v := range want {
			if got := h.Get(k); got != v {
				t.Errorf("%s: %s = %q, want %q", name, k, got, v)
			}
		}
	}
	check("/", get(s, "/").Header())
	check("/api/status", get(s, "/api/status").Header())
	check("404", get(s, "/nope").Header())
	req := httptest.NewRequest("GET", "http://evil.example:47600/", nil)
	req.RemoteAddr = "127.0.0.1:5000"
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	if rec.Code != 403 {
		t.Errorf("foreign host = %d", rec.Code)
	}
	check("403", rec.Header())
	s.Drain()
}

func TestScriptsAreServedAsJavaScript(t *testing.T) {
	s, _ := newTest(t)
	for _, name := range []string{"/theme.js", "/base.js", "/load.js", "/graph.js", "/panel.js", "/charts.js", "/home.js", "/models.js", "/project.js", "/now.js", "/look.js",
		"/timeline.js", "/sessions.js", "/sites.js", "/files.js", "/data.js", "/toolbox.js", "/toolbox-page.js", "/wrapped.js", "/shell.js"} {
		rec := get(s, name)
		if rec.Code != 200 {
			t.Errorf("%s = %d", name, rec.Code)
			continue
		}
		if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/javascript") {
			t.Errorf("%s Content-Type = %q, want text/javascript", name, ct)
		}
	}
	if ct := get(s, "/style.css").Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/css") {
		t.Errorf("style.css Content-Type = %q", ct)
	}
	for _, name := range []string{"/logo.svg", "/favicon.svg"} {
		rec := get(s, name)
		if rec.Code != 200 || rec.Header().Get("Content-Type") != "image/svg+xml" {
			t.Errorf("%s = %d, Content-Type %q", name, rec.Code, rec.Header().Get("Content-Type"))
		}
	}
	if rec := get(s, "/app.js"); rec.Code != 404 {
		t.Errorf("the old app.js is still served: %d", rec.Code)
	}
	s.Drain()
}

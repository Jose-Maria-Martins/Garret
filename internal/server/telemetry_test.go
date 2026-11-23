package server

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Jose-Maria-Martins/Garret/internal/app"
	"github.com/Jose-Maria-Martins/Garret/internal/store"
	"github.com/Jose-Maria-Martins/Garret/internal/summary"
)

func fixture(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "testdata", "otlp", "logs.json"))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func postLogs(s *Server, contentType, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest("POST", "http://"+app.Addr+"/v1/logs", strings.NewReader(body))
	req.RemoteAddr = "127.0.0.1:50000"
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	return rec
}

var farFuture = time.Date(9999, 1, 1, 0, 0, 0, 0, time.UTC)

func TestLogsReplyAndStore(t *testing.T) {
	s, st := newTest(t)
	rec := postLogs(s, "application/json; charset=utf-8", fixture(t))
	if rec.Code != 200 || rec.Body.String() != "{}" {
		t.Fatalf("reply = %d %q", rec.Code, rec.Body.String())
	}
	// The same export again, as an exporter retry would send it.
	if rec := postLogs(s, "application/json", fixture(t)); rec.Code != 200 || rec.Body.String() != "{}" {
		t.Fatalf("retry reply = %d %q", rec.Code, rec.Body.String())
	}
	s.Drain()

	tot, _ := st.Totals()
	if tot.Raw != 0 || tot.LastTelemetry == "" {
		t.Errorf("totals = %+v: telemetry must not be stored as a raw event", tot)
	}
	rows, err := st.UsageBetween(time.Unix(0, 0), farFuture)
	if err != nil {
		t.Fatal(err)
	}
	// req_1 and req_2 stored once each, although the export arrived twice.
	var n int64
	got := map[string]store.UsageRow{}
	for _, r := range rows {
		n += r.Requests
		got[r.Model] = r
	}
	if n != 2 {
		t.Fatalf("%d requests stored, want 2: %+v", n, rows)
	}
	o := got["claude-opus-4-7"]
	if o.SessionID != "sess-1" || o.CostUSD != 0.0123 || o.InputTokens != 1500 || o.OutputTokens != 200 || o.CacheReadTokens != 3000 || o.CacheCreationTokens != 40 {
		t.Errorf("opus row = %+v", o)
	}
	if o.Service != "claude-code" || o.AgentName != "" {
		t.Errorf("opus row service %q agent %q", o.Service, o.AgentName)
	}
	if h := got["claude-haiku-4-5"]; h.CostUSD != 0.0025 || h.InputTokens != 10 || h.OutputTokens != 7 {
		t.Errorf("haiku row = %+v", h)
	}
}

func TestLogsRejectsNonJSON(t *testing.T) {
	s, st := newTest(t)
	for _, ct := range []string{"application/x-protobuf", "text/plain", ""} {
		if rec := postLogs(s, ct, "\x0a\x00"); rec.Code != http.StatusUnsupportedMediaType {
			t.Errorf("Content-Type %q: %d, want 415", ct, rec.Code)
		}
	}
	s.Drain()
	if s.refused.Load() != 3 {
		t.Errorf("refused = %d, want 3", s.refused.Load())
	}
	if tot, _ := st.Totals(); tot.LastTelemetry != "" {
		t.Error("a refused body stored something")
	}
}

func TestLogsForeignHostAndOriginRefused(t *testing.T) {
	s, st := newTest(t)
	req := httptest.NewRequest("POST", "http://evil.example:47600/v1/logs", strings.NewReader(fixture(t)))
	req.RemoteAddr = "127.0.0.1:50000"
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	if rec.Code != 403 {
		t.Errorf("foreign Host: %d, want 403", rec.Code)
	}
	req = httptest.NewRequest("POST", "http://"+app.Addr+"/v1/logs", strings.NewReader(fixture(t)))
	req.RemoteAddr = "127.0.0.1:50000"
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "https://evil.example")
	rec = httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	if rec.Code != 403 {
		t.Errorf("foreign Origin: %d, want 403", rec.Code)
	}
	s.Drain()
	if tot, _ := st.Totals(); tot.LastTelemetry != "" {
		t.Error("a refused request stored something")
	}
}

func TestLogsOversizedBodyIsDropped(t *testing.T) {
	s, st := newTest(t)
	big := `{"resourceLogs":[],"pad":"` + strings.Repeat("a", MaxTelemetryBody) + `"}`
	rec := postLogs(s, "application/json", big)
	if rec.Code != 200 || rec.Body.String() != "{}" {
		t.Fatalf("reply = %d %q", rec.Code, rec.Body.String())
	}
	s.Drain()
	if s.Dropped() != 1 {
		t.Errorf("dropped = %d, want 1", s.Dropped())
	}
	if tot, _ := st.Totals(); tot.LastTelemetry != "" {
		t.Error("an oversized body was stored")
	}
}

// The email in the export must not reach the database file or its write-ahead log.
func TestEmailNeverReachesTheDatabaseFile(t *testing.T) {
	const email = "jose@example.com"
	dir := t.TempDir()
	st, err := store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	s := New(st, app.Port)
	s.StartWriter()
	if !strings.Contains(fixture(t), email) {
		t.Fatal("fixture has no email")
	}
	if rec := postLogs(s, "application/json", fixture(t)); rec.Code != 200 {
		t.Fatal(rec.Code)
	}
	s.Drain()
	rows, _ := st.UsageBetween(time.Unix(0, 0), farFuture)
	if len(rows) == 0 {
		t.Fatal("nothing was stored, so the check below proves nothing")
	}

	checked, sawData := 0, false
	for _, name := range []string{"garret.db", "garret.db-wal"} {
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			continue // the WAL may be gone after a checkpoint
		}
		checked++
		sawData = sawData || bytes.Contains(data, []byte("claude-opus-4-7"))
		for _, secret := range []string{email, "example.com", "acct-uuid-1", "org-1", "DESKTOP-PRIVATE", "my secret prompt"} {
			if bytes.Contains(data, []byte(secret)) {
				t.Errorf("%s contains %q", name, secret)
			}
		}
	}
	if checked == 0 || !sawData {
		t.Fatal("the stored usage was not found in the files read, so the check proves nothing")
	}
}

func TestDaySummaryUsage(t *testing.T) {
	s, st := newTest(t)
	postLogs(s, "application/json", fixture(t))
	s.Drain()
	ts := time.Date(2026, 11, 23, 10, 0, 0, 0, time.UTC)
	day, err := summary.Day(st, ts.Local())
	if err != nil {
		t.Fatal(err)
	}
	u := day.Usage
	if u == nil || u.Requests != 2 || len(u.Models) != 2 || u.Models[0].Model != "claude-opus-4-7" {
		t.Fatalf("usage = %+v", u)
	}
	if u.InputTokens != 1510 || u.OutputTokens != 207 || u.CacheReadTokens != 3000 {
		t.Errorf("tokens = %+v", u.Tally)
	}
	var text bytes.Buffer
	summary.WriteText(&text, day)
	if !strings.Contains(text.String(), "Usage: US$0.01   Requests: 2") || !strings.Contains(text.String(), "claude-opus-4-7  US$0.01") {
		t.Errorf("text = %s", text.String())
	}
	empty, _ := summary.Day(st, time.Date(2020, 1, 1, 12, 0, 0, 0, time.Local))
	var none bytes.Buffer
	summary.WriteText(&none, empty)
	if strings.Contains(none.String(), "Usage:") {
		t.Errorf("usage line printed for a day without usage: %s", none.String())
	}
}

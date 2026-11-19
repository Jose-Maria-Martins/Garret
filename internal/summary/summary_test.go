package summary_test

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/Jose-Maria-Martins/Garret/internal/adapter"
	"github.com/Jose-Maria-Martins/Garret/internal/store"
	"github.com/Jose-Maria-Martins/Garret/internal/summary"
)

// Seed builds a small database: two sessions on 2026-11-10 (local time) and one
// event on the next day that must not show up.
func seed(t *testing.T) (*store.Store, time.Time) {
	t.Helper()
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })

	day := time.Date(2026, 11, 10, 0, 0, 0, 0, time.Local)
	n := 0
	add := func(session string, minute int, phase, kind, tool, target, domain string) {
		ev := adapter.Event{
			TS: day.Add(10*time.Hour + time.Duration(minute)*time.Minute), Agent: "claude-code",
			SessionID: session, Cwd: "/work/" + session, Phase: phase, Kind: kind, ToolName: tool, Target: target, Domain: domain,
		}
		n++
		id, err := st.InsertRaw("claude-code", ev.TS, []byte(`{"n":`+string(rune('0'+n%10))+`}`))
		if err != nil {
			t.Fatal(err)
		}
		if err := st.InsertEvents(id, []adapter.Event{ev}); err != nil {
			t.Fatal(err)
		}
	}
	add("A", 0, "none", "session_start", "", "startup", "")
	add("A", 1, "before", "web_fetch", "WebFetch", "docs.example.com/x", "docs.example.com")
	add("A", 2, "after", "web_fetch", "WebFetch", "docs.example.com/x", "docs.example.com")
	add("A", 3, "after", "web_fetch", "WebFetch", "other.com/y", "other.com") // no before row
	add("A", 4, "before", "web_fetch", "WebFetch", "docs.example.com/x", "docs.example.com")
	add("A", 5, "after", "web_fetch", "WebFetch", "docs.example.com/x", "docs.example.com")
	add("A", 6, "before", "file_write", "Write", "/a.go", "")
	add("A", 7, "after", "file_write", "Write", "/a.go", "")
	add("A", 8, "after", "file_write", "Edit", "/b.go", "")
	add("A", 9, "before", "shell", "Bash", "npm test", "")
	add("A", 10, "after", "shell", "Bash", "npm test", "")
	add("A", 11, "failed", "shell", "Bash", "npm test", "")
	add("A", 12, "before", "shell", "Bash", "sleep 100", "") // still running: stays visible
	add("A", 13, "before", "mcp_call", "mcp__memory__x", "memory/x", "")
	add("A", 14, "after", "mcp_call", "mcp__memory__x", "memory/x", "")
	add("B", 30, "after", "shell", "Bash", "ls", "")
	// next day: excluded
	ev := adapter.Event{TS: day.Add(30 * time.Hour), Agent: "claude-code", SessionID: "C", Phase: "after", Kind: "shell", Target: "tomorrow"}
	id, _ := st.InsertRaw("claude-code", ev.TS, []byte("{}"))
	st.InsertEvents(id, []adapter.Event{ev})
	return st, day.Add(12 * time.Hour)
}

func TestDaySummaryOverSeededDatabase(t *testing.T) {
	st, noon := seed(t)
	s, err := summary.Day(st, noon)
	if err != nil {
		t.Fatal(err)
	}
	if s.Date != "2026-11-10" {
		t.Errorf("date = %s", s.Date)
	}
	want := summary.Counts{Sessions: 2, Sites: 2, FilesWritten: 2, Commands: 4, MCPCalls: 1}
	if s.Counts != want {
		t.Errorf("counts = %+v, want %+v", s.Counts, want)
	}
	if len(s.Sessions) != 2 || s.Sessions[0].ID != "B" || s.Sessions[1].ID != "A" {
		t.Fatalf("sessions not newest first: %+v", s.Sessions)
	}
	a := s.Sessions[1]
	if len(a.Events) != 10 {
		t.Errorf("session A shows %d rows, want 10 (matched before rows hidden)", len(a.Events))
	}
	if a.Events[0].Target != "memory/x" || a.Events[0].Phase != "after" || a.Events[len(a.Events)-1].Kind != "session_start" {
		t.Errorf("session A events not newest first: first=%+v", a.Events[0])
	}
	for _, e := range a.Events {
		if e.Phase == "before" && e.Target != "sleep 100" {
			t.Errorf("matched before row still shown: %+v", e)
		}
	}
	wantDomains := []summary.Named{{Name: "docs.example.com", Count: 2}, {Name: "other.com", Count: 1}}
	if !equal(s.Domains, wantDomains) {
		t.Errorf("domains = %+v", s.Domains)
	}
	if !equal(s.FilesWritten, []summary.Named{{Name: "/a.go", Count: 1}, {Name: "/b.go", Count: 1}}) {
		t.Errorf("files = %+v", s.FilesWritten)
	}
	if !equal(s.MCP, []summary.Named{{Name: "memory/x", Count: 1}}) {
		t.Errorf("mcp = %+v", s.MCP)
	}
	if len(s.Commands) != 3 || s.Commands[0] != (summary.Named{Name: "npm test", Count: 2}) {
		t.Errorf("commands = %+v", s.Commands)
	}

	var buf bytes.Buffer
	summary.WriteText(&buf, s)
	for _, w := range []string{"2026-11-10", "Sessions: 2", "docs.example.com", "/a.go", "memory/x", "npm test"} {
		if !strings.Contains(buf.String(), w) {
			t.Errorf("text output lacks %q:\n%s", w, buf.String())
		}
	}
}

func TestEmptyDay(t *testing.T) {
	st, _ := seed(t)
	s, err := summary.Day(st, time.Date(2026, 1, 1, 12, 0, 0, 0, time.Local))
	if err != nil || s.Counts != (summary.Counts{}) || len(s.Sessions) != 0 {
		t.Errorf("empty day = %+v, %v", s, err)
	}
}

func equal(a, b []summary.Named) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestShellDomainCountsAsSite(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	ts := time.Date(2026, 11, 10, 10, 0, 0, 0, time.Local)
	ev := adapter.Event{TS: ts, Agent: "claude-code", SessionID: "A", Phase: "after", Kind: "shell", ToolName: "Bash", Target: "curl https://fredrika.dev/x", Domain: "fredrika.dev"}
	id, err := st.InsertRaw("claude-code", ts, []byte("{}"))
	if err != nil {
		t.Fatal(err)
	}
	if err := st.InsertEvents(id, []adapter.Event{ev}); err != nil {
		t.Fatal(err)
	}
	s, err := summary.Day(st, ts)
	if err != nil {
		t.Fatal(err)
	}
	if s.Counts.Sites != 1 || !equal(s.Domains, []summary.Named{{Name: "fredrika.dev", Count: 1}}) {
		t.Errorf("sites = %d, domains = %+v", s.Counts.Sites, s.Domains)
	}
}

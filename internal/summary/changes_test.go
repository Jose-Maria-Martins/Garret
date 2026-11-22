package summary_test

import (
	"bytes"
	"encoding/json"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Jose-Maria-Martins/Garret/internal/adapter"
	"github.com/Jose-Maria-Martins/Garret/internal/store"
	"github.com/Jose-Maria-Martins/Garret/internal/summary"
)

// changesDB seeds agent writes and disk changes at known times on 2026-11-10.
func changesDB(t *testing.T) (*store.Store, time.Time) {
	t.Helper()
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	day := time.Date(2026, 11, 10, 0, 0, 0, 0, time.Local)
	at := func(sec int) time.Time { return day.Add(10*time.Hour + time.Duration(sec)*time.Second) }
	add := func(agent string, ts time.Time, session, phase, kind, target string) {
		id, err := st.InsertRaw(agent, ts, []byte("{}"))
		if err != nil {
			t.Fatal(err)
		}
		ev := adapter.Event{TS: ts, Agent: agent, SessionID: session, Cwd: "/p", Phase: phase, Kind: kind, Target: target}
		if err := st.InsertEvents(id, []adapter.Event{ev}); err != nil {
			t.Fatal(err)
		}
	}
	// The agent wrote /p/a.go at 0 s and 1 s; the watcher reports it at 2 s: matched.
	add("claude-code", at(0), "S", "before", "file_write", "/p/a.go")
	add("claude-code", at(1), "S", "after", "file_write", "/p/a.go")
	add("fs", at(2), "S", "none", "file_change", "/p/a.go")
	// A script changed /p/b.go; no agent write: listed, twice.
	add("fs", at(10), "S", "none", "file_change", "/p/b.go")
	add("fs", at(300), "S", "none", "file_change", "/p/b.go")
	// The agent wrote /p/c.go at 20 s but the change came 6 s later: too far apart, listed.
	add("claude-code", at(20), "S", "after", "file_write", "/p/c.go")
	add("fs", at(26), "S", "none", "file_change", "/p/c.go")
	// Different case of an agent-written path: matched only where names ignore case.
	add("claude-code", at(40), "S", "after", "file_write", "/p/D.go")
	add("fs", at(41), "S", "none", "file_change", "/p/d.go")
	// A rename is listed as "old -> new" (it would be matched by an agent write of the new path).
	add("fs", at(60), "S", "none", "file_change", "/p/old.go -> /p/new.go")
	return st, day.Add(12 * time.Hour)
}

func names(l []summary.Named) string {
	var out []string
	for _, n := range l {
		out = append(out, n.Name+"="+string(rune('0'+n.Count)))
	}
	return strings.Join(out, ",")
}

func TestFilesChangedByCommandsMatching(t *testing.T) {
	st, when := changesDB(t)
	for _, fold := range []bool{false, true} {
		restore := summary.SetCaseInsensitive(fold)
		sum, err := summary.Day(st, when)
		restore()
		if err != nil {
			t.Fatal(err)
		}
		want := "/p/b.go=2,/p/c.go=1,/p/d.go=1,/p/old.go -> /p/new.go=1"
		if fold {
			want = "/p/b.go=2,/p/c.go=1,/p/old.go -> /p/new.go=1"
		}
		if got := names(sum.FilesChanged); got != want {
			t.Errorf("fold=%v: files changed = %s, want %s", fold, got, want)
		}
		if sum.Counts.FilesChanged != len(sum.FilesChanged) {
			t.Errorf("fold=%v: count %d, list %d", fold, sum.Counts.FilesChanged, len(sum.FilesChanged))
		}
		// Matched changes are not repeated in the timeline.
		for _, ev := range sum.Sessions[0].Events {
			if ev.Kind == "file_change" && ev.Target == "/p/a.go" {
				t.Errorf("matched change still in the timeline")
			}
		}
	}
}

func TestFilesChangedInTextAndJSON(t *testing.T) {
	defer summary.SetCaseInsensitive(false)()
	st, when := changesDB(t)
	sum, _ := summary.Day(st, when)
	var buf bytes.Buffer
	summary.WriteText(&buf, sum)
	for _, w := range []string{"Files changed by commands", "/p/b.go", "Files changed by commands: 4"} {
		if !strings.Contains(buf.String(), w) {
			t.Errorf("text lacks %q:\n%s", w, buf.String())
		}
	}
	b, _ := json.Marshal(sum)
	if !strings.Contains(string(b), `"files_changed":4`) || !strings.Contains(string(b), `"files_changed":[`) {
		t.Errorf("json lacks files_changed: %s", b)
	}
}

func TestSessionCarriesInventory(t *testing.T) {
	st, when := changesDB(t)
	payload := `{"session_id":"S","cwd":"/p","mcp":[{"name":"m","type":"stdio","scope":"user"}],"skills":[],"plugins":[],"hook_events":[]}`
	id, _ := st.InsertRaw("inventory", when, []byte(payload))
	st.InsertEvents(id, []adapter.Event{{TS: when, Agent: "inventory", SessionID: "S", Cwd: "/p", Phase: "none", Kind: "inventory", Target: "1 MCP, 0 skills, 0 plugins"}})
	link := `{"session_id":"T","cwd":"/p","same_as":` + strconv.FormatInt(id, 10) + `}`
	id2, _ := st.InsertRaw("inventory", when, []byte(link))
	st.InsertEvents(id2, []adapter.Event{{TS: when, Agent: "inventory", SessionID: "T", Cwd: "/p", Phase: "none", Kind: "inventory", Target: "same"}})
	sum, err := summary.Day(st, when)
	if err != nil {
		t.Fatal(err)
	}
	seen := 0
	for _, s := range sum.Sessions {
		if s.ID == "S" || s.ID == "T" {
			seen++
			if !strings.Contains(string(s.Inventory), `"name":"m"`) {
				t.Errorf("session %s inventory = %s", s.ID, s.Inventory)
			}
		}
	}
	if seen != 2 {
		t.Errorf("saw %d sessions with inventory, want 2", seen)
	}
}

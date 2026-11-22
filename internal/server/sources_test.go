package server

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Jose-Maria-Martins/Garret/internal/store"
	"github.com/Jose-Maria-Martins/Garret/internal/watch"
)

func TestInternalSourcesCannotBePosted(t *testing.T) {
	s, st := newTest(t)
	for _, agent := range []string{"fs", "inventory"} {
		rec := post(s, "/hooks/"+agent, `{"root":"/p","path":"/p/forged.go"}`)
		if rec.Code != 404 {
			t.Errorf("POST /hooks/%s = %d, want 404", agent, rec.Code)
		}
	}
	s.Drain()
	if tot, _ := st.Totals(); tot.Raw != 0 {
		t.Errorf("forged rows stored: %d", tot.Raw)
	}
}

func sessionStart(session, cwd string) string {
	b, _ := json.Marshal(map[string]string{"hook_event_name": "SessionStart", "session_id": session, "cwd": cwd, "source": "startup"})
	return string(b)
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	os.MkdirAll(filepath.Dir(path), 0o755)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestSessionStartStoresInventoryThenLinksWhenUnchanged(t *testing.T) {
	s, st := newTest(t)
	home, proj := t.TempDir(), t.TempDir()
	s.home = home
	writeFile(t, filepath.Join(home, ".claude.json"), `{"oauthAccount":{"emailAddress":"me@example.com"},"mcpServers":{"memory":{"type":"stdio","command":"npx","args":["SECRET-ARG"],"env":{"K":"SECRET-ENV"}}}}`)
	writeFile(t, filepath.Join(home, ".claude", "skills", "tdd", "SKILL.md"), "x")

	post(s, "/hooks/claude-code", sessionStart("S1", proj))
	post(s, "/hooks/claude-code", sessionStart("S2", proj)) // nothing changed
	waitUntil(t, "first two sessions to be stored", func() bool { tot, _ := st.Totals(); return tot.Raw >= 4 })
	writeFile(t, filepath.Join(home, ".claude", "settings.json"), `{"enabledPlugins":{"p@m":true}}`)
	post(s, "/hooks/claude-code", sessionStart("S3", proj)) // a plugin appeared
	s.Drain()

	var inv []store.Raw
	st.ForEachRaw(func(r store.Raw) error {
		if r.Agent == "inventory" {
			inv = append(inv, r)
		}
		return nil
	})
	if len(inv) != 3 {
		t.Fatalf("%d inventory rows, want 3", len(inv))
	}
	var first, link, third map[string]any
	json.Unmarshal([]byte(inv[0].Payload), &first)
	json.Unmarshal([]byte(inv[1].Payload), &link)
	json.Unmarshal([]byte(inv[2].Payload), &third)
	if first["session_id"] != "S1" || first["mcp"] == nil {
		t.Errorf("first = %v", first)
	}
	if link["session_id"] != "S2" || link["same_as"] != float64(inv[0].ID) || link["mcp"] != nil {
		t.Errorf("second should only link to the first: %v", link)
	}
	if third["session_id"] != "S3" || third["same_as"] != nil || len(third["plugins"].([]any)) != 1 {
		t.Errorf("third = %v", third)
	}
	for _, r := range inv {
		for _, secret := range []string{"SECRET", "me@example.com", "oauthAccount", "env", "args"} {
			if strings.Contains(r.Payload, secret) {
				t.Errorf("inventory payload contains %q: %s", secret, r.Payload)
			}
		}
	}
	// Every session finds its inventory, the second through its link.
	for _, id := range []string{"S1", "S2", "S3"} {
		got, err := st.InventoryFor(id)
		if err != nil || !strings.Contains(got, `"memory"`) {
			t.Errorf("InventoryFor(%s) = %q, %v", id, got, err)
		}
	}
	evs, _ := st.AllEvents()
	n := 0
	for _, e := range evs {
		if e.Agent == "inventory" && e.Kind == "inventory" {
			n++
		}
	}
	if n != 3 {
		t.Errorf("%d inventory events, want 3", n)
	}
}

func TestNoInventoryWhenHomeUnset(t *testing.T) {
	s, st := newTest(t)
	post(s, "/hooks/claude-code", sessionStart("S", t.TempDir()))
	s.Drain()
	if tot, _ := st.Totals(); tot.Raw != 1 {
		t.Errorf("%d raw rows, want only the SessionStart", tot.Raw)
	}
}

// fakeOS records which folders the watcher has open and lets a test report changes.
type fakeOS struct {
	mu   sync.Mutex
	open map[string]func(watch.RawEvent)
}

func (f *fakeOS) Open(root string, out func(watch.RawEvent)) (func(), error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.open[root] = out
	return func() { f.mu.Lock(); delete(f.open, root); f.mu.Unlock() }, nil
}

func (f *fakeOS) get(root string) func(watch.RawEvent) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.open[root]
}

func waitUntil(t *testing.T, what string, cond func() bool) {
	t.Helper()
	for i := 0; i < 500; i++ {
		if cond() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

func TestWatcherFollowsSessionsAndFileChangesGoThroughTheWriter(t *testing.T) {
	s, st := newTest(t)
	f := &fakeOS{open: map[string]func(watch.RawEvent){}}
	proj := t.TempDir()
	s.watcher = watch.New(watch.Options{
		DataDir: t.TempDir(), Home: t.TempDir(), Open: f.Open,
		Window: 20 * time.Millisecond, Tick: 10 * time.Millisecond,
		Emit: func(c watch.Change) {
			body, _ := json.Marshal(c)
			s.enqueue(watch.Agent, time.Now().UTC(), body)
		},
	})
	s.watcher.Start()

	post(s, "/hooks/claude-code", `{"hook_event_name":"PreToolUse","tool_name":"Bash","session_id":"S","cwd":`+quote(proj)+`,"tool_input":{"command":"sed -i x a.go"}}`)
	waitUntil(t, "root to open", func() bool { return f.get(proj) != nil })
	out := f.get(proj)
	file := filepath.Join(proj, "a.go")
	out(watch.RawEvent{Root: proj, Path: file, Op: "modified"})
	out(watch.RawEvent{Root: proj, Path: file, Op: "created"})
	waitUntil(t, "file change row", func() bool {
		tot, _ := st.Totals()
		return tot.Raw >= 2
	})

	post(s, "/hooks/claude-code", `{"hook_event_name":"SessionEnd","session_id":"S","cwd":`+quote(proj)+`}`)
	waitUntil(t, "root to close", func() bool { return f.get(proj) == nil })
	s.Drain()

	var raw store.Raw
	st.ForEachRaw(func(r store.Raw) error {
		if r.Agent == "fs" {
			raw = r
		}
		return nil
	})
	var c watch.Change
	if err := json.Unmarshal([]byte(raw.Payload), &c); err != nil {
		t.Fatalf("no fs row: %q", raw.Payload)
	}
	if c.Path != file || c.Root != proj || c.SessionID != "S" || len(c.Ops) != 2 || c.Overflow {
		t.Errorf("change = %+v", c)
	}

	// The derived row exists, and rebuild produces exactly the same events.
	before, _ := st.AllEvents()
	var ev *store.Row
	for i := range before {
		if before[i].Agent == "fs" {
			ev = &before[i]
		}
	}
	if ev == nil || ev.Kind != "file_change" || ev.Phase != "none" || ev.Target != file || ev.Cwd != proj || ev.SessionID != "S" {
		t.Fatalf("derived fs row = %+v", ev)
	}
	if _, _, err := st.Rebuild(); err != nil {
		t.Fatal(err)
	}
	after, _ := st.AllEvents()
	if len(after) != len(before) {
		t.Fatalf("rebuild gave %d events, live gave %d", len(after), len(before))
	}
	for i := range before {
		b, a := before[i], after[i]
		b.ID, a.ID = 0, 0
		if !reflect.DeepEqual(b, a) {
			t.Errorf("event %d differs after rebuild:\n live    %+v\n rebuilt %+v", i, b, a)
		}
	}
}

func quote(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

func TestDashboardHasStatusDotChangedFilesAndInstalled(t *testing.T) {
	s, _ := newTest(t)
	for path, wants := range map[string][]string{
		"/":          {`id="dot"`, `id="recText"`, "Files changed by commands"},
		"/app.js":    {"/api/status", "setInterval(pollStatus, 10000)", "files_changed", "installed("},
		"/style.css": {"#dot.on"},
	} {
		body := get(s, path).Body.String()
		for _, w := range wants {
			if !strings.Contains(body, w) {
				t.Errorf("%s lacks %q", path, w)
			}
		}
	}
}

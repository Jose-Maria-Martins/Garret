package watch

import (
	"encoding/binary"
	"encoding/json"
	"path/filepath"
	"reflect"
	"testing"
	"time"
	"unicode/utf16"

	"github.com/Jose-Maria-Martins/Garret/internal/adapter"
)

var t0 = time.Date(2026, 11, 22, 10, 0, 0, 0, time.UTC)

func TestUnsafeRoot(t *testing.T) {
	home, data := t.TempDir(), t.TempDir()
	drive := filepath.VolumeName(home) + string(filepath.Separator)
	for name, c := range map[string]struct {
		root string
		bad  bool
	}{
		"drive root":        {drive, true},
		"home":              {home, true},
		"above home":        {filepath.Dir(home), true},
		"data dir":          {data, true},
		"inside data dir":   {filepath.Join(data, "x"), true},
		"above data dir":    {filepath.Dir(data), true},
		"relative":          {"proj", true},
		"project in home":   {filepath.Join(home, "proj"), false},
		"project elsewhere": {filepath.Join(filepath.Dir(home), "other", "proj"), false},
	} {
		if got := unsafeRoot(c.root, home, data) != ""; got != c.bad {
			t.Errorf("%s (%s): refused=%v, want %v", name, c.root, got, c.bad)
		}
	}
}

func TestIgnoredSegments(t *testing.T) {
	root := filepath.Join(string(filepath.Separator), "work", "build", "proj") // "build" above the root does not count
	for rel, want := range map[string]bool{
		"a.go":                         false,
		"src/a.go":                     false,
		".git/index.lock":              true,
		"web/node_modules/x/y.js":      true,
		"dist/app.js":                  true,
		"internal/bin/x":               true,
		"__pycache__/a.pyc":            true,
		"target/debug/x":               true,
		"binary/x":                     false, // only whole segments match
		"src/.github/workflows/ci.yml": false,
	} {
		if got := ignored(root, filepath.Join(root, filepath.FromSlash(rel))); got != want {
			t.Errorf("%s: ignored=%v, want %v", rel, got, want)
		}
	}
}

func TestTrackerActiveIdleAndEnd(t *testing.T) {
	tr := newTracker(30 * time.Minute)
	all := func(string) bool { return true }
	a, b := filepath.Join(string(filepath.Separator), "p", "a"), filepath.Join(string(filepath.Separator), "p", "b")
	tr.touch("S1", a, t0)
	tr.touch("S2", b, t0.Add(time.Minute))
	got := tr.roots(t0.Add(2*time.Minute), all)
	if !reflect.DeepEqual(got, map[string]string{a: "S1", b: "S2"}) {
		t.Fatalf("roots = %v", got)
	}
	// S1 goes idle at 30 minutes without an event; S2 is still active.
	got = tr.roots(t0.Add(30*time.Minute), all)
	if !reflect.DeepEqual(got, map[string]string{b: "S2"}) {
		t.Fatalf("after idle: %v", got)
	}
	tr.end("S2")
	if got = tr.roots(t0.Add(31*time.Minute), all); len(got) != 0 {
		t.Fatalf("after end: %v", got)
	}
}

func TestTrackerMostRecentSessionAndNestedRoots(t *testing.T) {
	tr := newTracker(time.Hour)
	all := func(string) bool { return true }
	sep := string(filepath.Separator)
	outer := sep + filepath.Join("p", "proj")
	inner := filepath.Join(outer, "sub")
	tr.touch("old", outer, t0)
	tr.touch("new", outer, t0.Add(time.Minute))
	tr.touch("deep", inner, t0.Add(2*time.Minute))
	got := tr.roots(t0.Add(3*time.Minute), all)
	// The inner folder is covered by the outer one, whose owner is the most recent session.
	if !reflect.DeepEqual(got, map[string]string{outer: "deep"}) {
		t.Fatalf("roots = %v", got)
	}
	// A filtered-out outer folder must not swallow the inner one.
	got = tr.roots(t0.Add(3*time.Minute), func(r string) bool { return r != outer })
	if !reflect.DeepEqual(got, map[string]string{inner: "deep"}) {
		t.Fatalf("filtered roots = %v", got)
	}
}

func TestCoalesceMergesWithinWindow(t *testing.T) {
	c := newCoalescer(time.Second)
	root := filepath.Join(string(filepath.Separator), "p")
	f := filepath.Join(root, "a.go")
	c.add(RawEvent{Root: root, Path: f, Op: "created"}, t0)
	c.add(RawEvent{Root: root, Path: f, Op: "modified"}, t0.Add(300*time.Millisecond))
	c.add(RawEvent{Root: root, Path: f, Op: "modified"}, t0.Add(600*time.Millisecond))
	c.add(RawEvent{Root: root, Path: filepath.Join(root, "b.go"), Op: "removed"}, t0.Add(900*time.Millisecond))
	if got := c.take(t0.Add(999*time.Millisecond), false); len(got) != 0 {
		t.Fatalf("emitted early: %v", got)
	}
	got := c.take(t0.Add(time.Second), false)
	if len(got) != 1 || got[0].Path != f || !reflect.DeepEqual(got[0].Ops, []string{"created", "modified"}) {
		t.Fatalf("first take = %+v", got)
	}
	got = c.take(t0.Add(2*time.Second), false)
	if len(got) != 1 || got[0].Ops[0] != "removed" {
		t.Fatalf("second take = %+v", got)
	}
	if got = c.take(t0.Add(time.Hour), true); len(got) != 0 {
		t.Fatalf("leftovers: %v", got)
	}
}

func TestCoalesceRenameAndOverflow(t *testing.T) {
	c := newCoalescer(time.Second)
	root := filepath.Join(string(filepath.Separator), "p")
	c.add(RawEvent{Root: root, Path: filepath.Join(root, "new.go"), Old: filepath.Join(root, "old.go"), Op: "renamed"}, t0)
	c.add(RawEvent{Root: root, Overflow: true}, t0)
	c.add(RawEvent{Root: root, Overflow: true}, t0.Add(time.Millisecond))
	got := c.take(t0.Add(time.Second), false)
	if len(got) != 2 {
		t.Fatalf("got %d changes, want 2 (one rename, one overflow marker): %+v", len(got), got)
	}
	if got[0].OldPath != filepath.Join(root, "old.go") || got[0].Ops[0] != "renamed" {
		t.Errorf("rename = %+v", got[0])
	}
	if !got[1].Overflow || got[1].Root != root {
		t.Errorf("overflow = %+v", got[1])
	}
}

// notifyBuf builds FILE_NOTIFY_INFORMATION records from (action uint32, name string) pairs.
func notifyBuf(recs ...any) []byte {
	var buf []byte
	for i := 0; i < len(recs); i += 2 {
		u := utf16.Encode([]rune(recs[i+1].(string)))
		n := 12 + 2*len(u)
		size := (n + 3) &^ 3
		next := size
		if i+2 >= len(recs) {
			next = 0
		}
		rec := make([]byte, size)
		binary.LittleEndian.PutUint32(rec[0:], uint32(next))
		binary.LittleEndian.PutUint32(rec[4:], recs[i].(uint32))
		binary.LittleEndian.PutUint32(rec[8:], uint32(2*len(u)))
		for j, c := range u {
			binary.LittleEndian.PutUint16(rec[12+2*j:], c)
		}
		buf = append(buf, rec...)
	}
	return buf
}

func TestParseNotify(t *testing.T) {
	root := filepath.Join(string(filepath.Separator), "p")
	buf := notifyBuf(
		uint32(actionAdded), "a.go",
		uint32(actionModified), "sub"+string(filepath.Separator)+"é.txt",
		uint32(actionRenamedOld), "old.go",
		uint32(actionRenamedNew), "new.go",
		uint32(actionRenamedOld), "moved-out.go",
		uint32(actionRemoved), "gone.go",
	)
	got := parseNotify(root, buf)
	want := []RawEvent{
		{Root: root, Path: filepath.Join(root, "a.go"), Op: "created"},
		{Root: root, Path: filepath.Join(root, "sub", "é.txt"), Op: "modified"},
		{Root: root, Path: filepath.Join(root, "new.go"), Old: filepath.Join(root, "old.go"), Op: "renamed"},
		{Root: root, Path: filepath.Join(root, "moved-out.go"), Op: "removed"},
		{Root: root, Path: filepath.Join(root, "gone.go"), Op: "removed"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got  %+v\nwant %+v", got, want)
	}
	if got := parseNotify(root, buf[:10]); len(got) != 0 {
		t.Errorf("truncated buffer gave %v", got)
	}
}

// fakeRoots stands in for the OS: it records which roots are open.
type fakeRoots struct{ open map[string]bool }

func (f *fakeRoots) Open(root string, out func(RawEvent)) (func(), error) {
	f.open[root] = true
	return func() { delete(f.open, root) }, nil
}

func newTestWatcher(t *testing.T, now *time.Time) (*Watcher, *fakeRoots, *[]Change, string, string) {
	t.Helper()
	home, data := t.TempDir(), t.TempDir()
	fr := &fakeRoots{open: map[string]bool{}}
	var out []Change
	w := New(Options{
		Emit: func(c Change) { out = append(out, c) }, DataDir: data, Home: home,
		Now: func() time.Time { return *now }, Open: fr.Open,
	})
	w.isDir = func(string) bool { return false }
	return w, fr, &out, home, data
}

func TestWatcherSessionLifecycle(t *testing.T) {
	now := t0
	w, fr, out, home, data := newTestWatcher(t, &now)
	proj := t.TempDir()

	// Unsafe roots are refused and never opened.
	for _, bad := range []string{home, data, filepath.VolumeName(home) + string(filepath.Separator)} {
		w.handleNote(note{"X", bad, now, false, false})
	}
	if len(fr.open) != 0 {
		t.Fatalf("opened unsafe roots: %v", fr.open)
	}

	w.handleNote(note{"S1", proj, now, false, false})
	if !fr.open[proj] {
		t.Fatal("root not opened for an active session")
	}
	// Two sessions in one root: the most recently active one gets the change.
	now = now.Add(time.Minute)
	w.handleNote(note{"S2", proj, now, false, false})
	f := filepath.Join(proj, "a.go")
	w.handleEvent(RawEvent{Root: proj, Path: f, Op: "modified"}, now)
	w.handleEvent(RawEvent{Root: proj, Path: filepath.Join(proj, "node_modules", "x.js"), Op: "created"}, now)
	now = now.Add(1100 * time.Millisecond)
	w.tick(now)
	if len(*out) != 1 || (*out)[0].Path != f || (*out)[0].SessionID != "S2" || (*out)[0].Root != proj {
		t.Fatalf("emitted %+v", *out)
	}

	// SessionEnd for S2 leaves S1 active, so the root stays open.
	w.handleNote(note{session: "S2", ended: true})
	if !fr.open[proj] {
		t.Fatal("root closed while S1 is still active")
	}
	// S1 has had no event for 30 minutes: the root closes.
	now = t0.Add(31 * time.Minute)
	w.tick(now)
	if fr.open[proj] {
		t.Fatal("root still open after the idle timeout")
	}
}

func TestWatcherSessionEndClosesRoot(t *testing.T) {
	now := t0
	w, fr, _, _, _ := newTestWatcher(t, &now)
	proj := t.TempDir()
	w.handleNote(note{"S", proj, now, false, false})
	w.handleNote(note{session: "S", ended: true})
	if len(fr.open) != 0 {
		t.Fatalf("still open: %v", fr.open)
	}
}

func TestWatcherDropsFolderTouchAndKeepsOverflow(t *testing.T) {
	now := t0
	w, _, out, _, _ := newTestWatcher(t, &now)
	proj := t.TempDir()
	dir := filepath.Join(proj, "sub")
	w.isDir = func(p string) bool { return p == dir }
	w.handleNote(note{"S", proj, now, false, false})
	w.handleEvent(RawEvent{Root: proj, Path: dir, Op: "modified"}, now)
	w.handleEvent(RawEvent{Root: proj, Overflow: true}, now)
	w.tick(now.Add(2 * time.Second))
	if len(*out) != 1 || !(*out)[0].Overflow || (*out)[0].SessionID != "S" || (*out)[0].Ops == nil {
		t.Fatalf("emitted %+v", *out)
	}
}

func TestNoteNeverBlocks(t *testing.T) {
	w := New(Options{Emit: func(Change) {}})
	done := make(chan struct{})
	go func() {
		for i := 0; i < 10000; i++ {
			w.Note("S", "/p", t0, false)
		}
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Note blocked on a full buffer")
	}
}

func TestDeriveFileChange(t *testing.T) {
	root := filepath.Join(string(filepath.Separator), "p")
	body, _ := json.Marshal(Change{Root: root, Path: filepath.Join(root, "a.go"), Ops: []string{"modified"}, SessionID: "S"})
	evs, err := adapter.Derive(Agent, t0, body)
	if err != nil || len(evs) != 1 {
		t.Fatalf("derive: %v %v", evs, err)
	}
	e := evs[0]
	if e.Kind != "file_change" || e.Phase != "none" || e.Target != filepath.Join(root, "a.go") || e.Cwd != root || e.SessionID != "S" || e.Agent != "fs" || !e.TS.Equal(t0) {
		t.Errorf("event = %+v", e)
	}
	body, _ = json.Marshal(Change{Root: root, Path: "new", OldPath: "old", Ops: []string{"renamed"}})
	evs, _ = adapter.Derive(Agent, t0, body)
	if evs[0].Target != "old -> new" {
		t.Errorf("rename target = %q", evs[0].Target)
	}
	body, _ = json.Marshal(Change{Root: root, Overflow: true})
	evs, _ = adapter.Derive(Agent, t0, body)
	if evs[0].Kind != "file_overflow" {
		t.Errorf("overflow kind = %q", evs[0].Kind)
	}
	if _, ok := adapter.Get(Agent); ok {
		t.Error("fs must not be a registered (postable) agent")
	}
}

func TestCoworkSessionStaysActiveWhileFilesChange(t *testing.T) {
	now := t0
	w, fr, _, _, _ := newTestWatcher(t, &now)
	cw, cc := t.TempDir(), t.TempDir()
	other := filepath.Join(cw, "docs", "a.md")

	w.handleNote(note{"COWORK", cw, now, false, true})
	w.handleNote(note{"CODE", cc, now, false, false})
	if !fr.open[cw] || !fr.open[cc] {
		t.Fatalf("open = %v", fr.open)
	}

	// Both folders see a change at 25 minutes. Only the Cowork session counts it as activity.
	now = t0.Add(25 * time.Minute)
	w.handleEvent(RawEvent{Root: cw, Path: other, Op: "modified"}, now)
	w.handleEvent(RawEvent{Root: cc, Path: filepath.Join(cc, "a.go"), Op: "modified"}, now)
	w.handleEvent(RawEvent{Root: cw, Path: filepath.Join(cw, "node_modules", "x.js"), Op: "created"}, now) // ignored: no refresh

	// At 31 minutes the Claude Code session is idle and its folder closes; Cowork stays.
	now = t0.Add(31 * time.Minute)
	w.tick(now)
	if !fr.open[cw] {
		t.Error("Cowork folder closed although files kept changing in it")
	}
	if fr.open[cc] {
		t.Error("a file change kept a Claude Code session alive")
	}

	// 30 minutes after the last change in it, the Cowork folder closes as well.
	now = t0.Add(25*time.Minute + 30*time.Minute)
	w.tick(now)
	if fr.open[cw] {
		t.Error("Cowork folder still open after 30 minutes without a change")
	}
}

func TestCoworkIgnoredAndForeignChangesDoNotRefresh(t *testing.T) {
	now := t0
	w, fr, _, _, _ := newTestWatcher(t, &now)
	cw := t.TempDir()
	w.handleNote(note{"COWORK", cw, now, false, true})
	now = t0.Add(25 * time.Minute)
	w.handleEvent(RawEvent{Root: cw, Path: filepath.Join(cw, ".git", "index"), Op: "modified"}, now)
	w.handleEvent(RawEvent{Root: cw, Path: filepath.Join(filepath.Dir(cw), "elsewhere.txt"), Op: "modified"}, now)
	now = t0.Add(31 * time.Minute)
	w.tick(now)
	if fr.open[cw] {
		t.Error("changes that are ignored or outside the folder kept the session alive")
	}
}

func TestCoworkSessionWithTwoFoldersWatchesBothAndNamesTheSession(t *testing.T) {
	now := t0
	w, fr, out, _, _ := newTestWatcher(t, &now)
	a, b := t.TempDir(), t.TempDir()
	w.NoteCowork("COWORK", a, now)
	w.NoteCowork("COWORK", b, now)
	for i := 0; i < 2; i++ {
		w.handleNote(<-w.notes)
	}
	if !fr.open[a] || !fr.open[b] {
		t.Fatalf("open = %v, want both folders", fr.open)
	}
	f := filepath.Join(b, "out.txt")
	w.handleEvent(RawEvent{Root: b, Path: f, Op: "created"}, now)
	w.tick(now.Add(2 * time.Second))
	if len(*out) != 1 || (*out)[0].SessionID != "COWORK" || (*out)[0].Path != f {
		t.Fatalf("emitted %+v", *out)
	}
}

func TestClaudeCodeSessionWinsOverCoworkInTheSameFolder(t *testing.T) {
	now := t0
	w, _, out, _, _ := newTestWatcher(t, &now)
	dir := t.TempDir()
	w.handleNote(note{"CODE", dir, now, false, false})
	now = t0.Add(time.Minute)
	w.handleNote(note{"COWORK", dir, now, false, true})

	// The change refreshes the Cowork session, so it is the most recent, but the
	// Claude Code session is still active in the folder and is named.
	now = t0.Add(2 * time.Minute)
	f := filepath.Join(dir, "a.go")
	w.handleEvent(RawEvent{Root: dir, Path: f, Op: "modified"}, now)
	w.tick(now.Add(2 * time.Second))
	if len(*out) != 1 || (*out)[0].SessionID != "CODE" {
		t.Fatalf("emitted %+v, want the change named after the Claude Code session", *out)
	}

	// Once the Claude Code session is idle, changes go to the Cowork session.
	now = t0.Add(31 * time.Minute)
	g := filepath.Join(dir, "b.go")
	w.handleEvent(RawEvent{Root: dir, Path: g, Op: "created"}, now)
	w.tick(now.Add(2 * time.Second))
	if len(*out) != 2 || (*out)[1].SessionID != "COWORK" {
		t.Fatalf("emitted %+v, want the second change named after the Cowork session", *out)
	}
}

func TestCoworkRefusedRootIsNotWatched(t *testing.T) {
	now := t0
	w, fr, _, home, _ := newTestWatcher(t, &now)
	w.handleNote(note{"COWORK", home, now, false, true})
	if len(fr.open) != 0 {
		t.Fatalf("opened %v", fr.open)
	}
}

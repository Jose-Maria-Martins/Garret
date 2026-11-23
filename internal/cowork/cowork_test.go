package cowork

import (
	"bytes"
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Jose-Maria-Martins/Garret/internal/adapter"
)

var t0 = time.Date(2026, 11, 23, 10, 0, 0, 0, time.UTC)

const (
	idA = "session_014fznCiVnMpdqEECzNdT33D"
	idB = "session_014fznCgZbkQF75ArkffNMqV"
)

var (
	folderA = `C:\Users\Host\Desktop\Garret`
	folderB = `C:\Users\Host\My project`
)

func fixture(t *testing.T) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "testdata", "cowork", "remote-session-spaces.json"))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestParse(t *testing.T) {
	for name, c := range map[string]struct {
		in      string
		want    []Session
		wantErr bool
	}{
		"real sample":     {string(fixture(t)), []Session{{idA, []string{folderA}}, {idB, []string{folderB}}}, false},
		"empty file":      {"", nil, false},
		"blank file":      {" \r\n ", nil, false},
		"no entries":      {`{}`, nil, false},
		"bad json":        {`{"entries": [`, nil, true},
		"not an object":   {`[1,2]`, nil, true},
		"missing folders": {`{"entries":[{"sessionId":"s1"}]}`, []Session{{"s1", []string{}}}, false},
		"null folders and blanks": {`{"entries":[{"sessionId":"s1","folders":null},{"sessionId":"s2","folders":["","/a"]}]}`,
			[]Session{{"s1", []string{}}, {"s2", []string{"/a"}}}, false},
		"no session id": {`{"entries":[{"folders":["/a"]},{"sessionId":"s1","folders":["/b"]}]}`, []Session{{"s1", []string{"/b"}}}, false},
		"duplicate id, later wins": {`{"entries":[{"sessionId":"s1","folders":["/a"]},{"sessionId":"s1","folders":["/b"]}]}`,
			[]Session{{"s1", []string{"/b"}}}, false},
		"two folders": {`{"entries":[{"sessionId":"s1","folders":["/a","/b"]}]}`, []Session{{"s1", []string{"/a", "/b"}}}, false},
	} {
		got, err := Parse([]byte(c.in))
		if (err != nil) != c.wantErr {
			t.Errorf("%s: err = %v, want error %v", name, err, c.wantErr)
			continue
		}
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: got %+v, want %+v", name, got, c.want)
		}
	}
}

// space makes <root>/Claude-Data/claude_x/local-agent-mode-sessions/<uuid>/<uuid>/ and
// returns the path of the file in it.
func space(t *testing.T, root string) string {
	t.Helper()
	dir := filepath.Join(root, "Claude-Data", "claude_x", "local-agent-mode-sessions", "u1", "u2")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	return filepath.Join(dir, FileName)
}

func TestFindMatchesOnlyTheSessionFile(t *testing.T) {
	root := t.TempDir()
	want := space(t, root)
	os.WriteFile(want, fixture(t), 0o600)
	// Look-alikes that must not match: another file name, and a wrong depth.
	os.WriteFile(filepath.Join(filepath.Dir(want), "other.json"), []byte("{}"), 0o600)
	os.MkdirAll(filepath.Join(root, "Claude-Data", "claude_x", "local-agent-mode-sessions", "u1"), 0o755)
	os.WriteFile(filepath.Join(root, "Claude-Data", "claude_x", "local-agent-mode-sessions", "u1", FileName), []byte("{}"), 0o600)

	pat := filepath.Join(root, "Claude-Data", "claude_*", "local-agent-mode-sessions", "*", "*", FileName)
	if got := Find([]string{pat, filepath.Join(root, "nowhere", "*", FileName)}); !reflect.DeepEqual(got, []string{want}) {
		t.Fatalf("Find = %v, want [%s]", got, want)
	}
	if got := Find(nil); len(got) != 0 {
		t.Errorf("Find(nil) = %v", got)
	}
}

func TestDefaultPatternsCoverBothLocations(t *testing.T) {
	t.Setenv("LOCALAPPDATA", filepath.Join("x", "local"))
	t.Setenv("APPDATA", filepath.Join("x", "roaming"))
	got := defaultPatterns()
	if len(got) != 2 ||
		got[0] != filepath.Join("x", "local", "Claude-Data", "claude_*", "local-agent-mode-sessions", "*", "*", FileName) ||
		got[1] != filepath.Join("x", "roaming", "Claude", "local-agent-mode-sessions", "*", "*", FileName) {
		t.Errorf("patterns = %v", got)
	}
}

type emitted struct {
	at  time.Time
	row Row
}

type watched struct {
	session, folder string
	at              time.Time
}

// rig is a Poller over a temp dir with its outputs recorded.
type rig struct {
	t       *testing.T
	file    string
	p       *Poller
	rows    []emitted
	watches []watched
}

func newRig(t *testing.T, known map[string]Known) *rig {
	t.Helper()
	root := t.TempDir()
	r := &rig{t: t, file: space(t, root)}
	r.p = New(Options{
		Patterns: []string{filepath.Join(root, "Claude-Data", "claude_*", "local-agent-mode-sessions", "*", "*", FileName)},
		Known:    known,
		Emit: func(at time.Time, body []byte) {
			var row Row
			if err := json.Unmarshal(body, &row); err != nil {
				t.Fatalf("emitted payload is not JSON: %v", err)
			}
			r.rows = append(r.rows, emitted{at, row})
		},
		Watch: func(session, folder string, at time.Time) {
			r.watches = append(r.watches, watched{session, folder, at})
		},
	})
	return r
}

// write puts content in the file with the given modified time.
func (r *rig) write(content string, mtime time.Time) {
	r.t.Helper()
	if err := os.WriteFile(r.file, []byte(content), 0o600); err != nil {
		r.t.Fatal(err)
	}
	if err := os.Chtimes(r.file, mtime, mtime); err != nil {
		r.t.Fatal(err)
	}
}

func (r *rig) payloads() []string {
	var out []string
	for _, e := range r.rows {
		b, _ := json.Marshal(e.row)
		out = append(out, string(b))
	}
	return out
}

func entry(id string, folders ...string) string {
	b, _ := json.Marshal(map[string]any{"sessionId": id, "folders": folders})
	return string(b)
}

func file(entries ...string) string { return `{"entries":[` + strings.Join(entries, ",") + `]}` }

func TestFirstScanMarksSessionsAtStartupAndWatchesNothing(t *testing.T) {
	r := newRig(t, nil)
	r.write(string(fixture(t)), t0.Add(-time.Hour))
	r.p.scan(t0)
	if len(r.rows) != 2 {
		t.Fatalf("%d rows, want 2: %+v", len(r.rows), r.rows)
	}
	for i, id := range []string{idA, idB} {
		e := r.rows[i]
		if e.row.SessionID != id || !e.row.AtStartup || !e.at.Equal(t0) {
			t.Errorf("row %d = %+v at %v", i, e.row, e.at)
		}
		if e.row.FirstSeen != "2026-11-23T10:00:00Z" || e.row.FileMtime != "2026-11-23T09:00:00Z" {
			t.Errorf("row %d times = %s, %s", i, e.row.FirstSeen, e.row.FileMtime)
		}
	}
	if !reflect.DeepEqual(r.rows[1].row.Folders, []string{folderB}) {
		t.Errorf("folders = %v", r.rows[1].row.Folders)
	}
	if len(r.watches) != 0 {
		t.Errorf("at_startup sessions were handed to the watcher: %+v", r.watches)
	}
}

func TestNewSessionIsWatchedAndFiledAtFileTime(t *testing.T) {
	r := newRig(t, nil)
	r.write(file(entry("old", "/old")), t0.Add(-time.Hour))
	r.p.scan(t0)
	r.rows, r.watches = nil, nil

	// Written after the previous scan: its mtime is the best guess for the start.
	mtime := t0.Add(10 * time.Second)
	r.write(file(entry("old", "/old"), entry("new", "/a", "/b")), mtime)
	now := t0.Add(30 * time.Second)
	r.p.scan(now)
	if len(r.rows) != 1 {
		t.Fatalf("rows = %+v", r.rows)
	}
	e := r.rows[0]
	if e.row.SessionID != "new" || e.row.AtStartup || !e.at.Equal(mtime) || e.row.FirstSeen != "2026-11-23T10:00:30Z" {
		t.Errorf("row = %+v at %v", e.row, e.at)
	}
	want := []watched{{"new", "/a", now}, {"new", "/b", now}}
	if !reflect.DeepEqual(r.watches, want) {
		t.Errorf("watches = %+v, want %+v", r.watches, want)
	}
}

func TestFileOlderThanPreviousScanIsFiledAtScanTime(t *testing.T) {
	r := newRig(t, nil)
	r.p.scan(t0) // nothing there yet
	// The file shows up with an old mtime (copied in, say): the start is not the mtime.
	r.write(file(entry("s", "/a")), t0.Add(-time.Hour))
	now := t0.Add(30 * time.Second)
	r.p.scan(now)
	if len(r.rows) != 1 || !r.rows[0].at.Equal(now) || r.rows[0].row.AtStartup {
		t.Fatalf("rows = %+v", r.rows)
	}
	if len(r.watches) != 1 {
		t.Errorf("watches = %+v", r.watches)
	}
}

func TestUnchangedFileIsNotParsedAgain(t *testing.T) {
	r := newRig(t, nil)
	mtime := t0.Add(-time.Hour)
	r.write(file(entry("session_aaaa", "/a")), mtime)
	r.p.scan(t0)
	r.rows = nil
	// Same size and mtime, different content: a re-parse would find a new session.
	r.write(file(entry("session_bbbb", "/a")), mtime)
	r.p.scan(t0.Add(30 * time.Second))
	if len(r.rows) != 0 {
		t.Fatalf("file was parsed although mtime and size were unchanged: %+v", r.rows)
	}
	// A new mtime makes it count.
	r.write(file(entry("session_bbbb", "/a")), mtime.Add(time.Minute))
	r.p.scan(t0.Add(time.Minute))
	if len(r.rows) != 1 || r.rows[0].row.SessionID != "session_bbbb" {
		t.Fatalf("rows = %+v", r.rows)
	}
}

func TestFolderChangeWritesANewRow(t *testing.T) {
	r := newRig(t, nil)
	r.write(file(entry("s", "/a")), t0.Add(-time.Hour))
	r.p.scan(t0)
	r.rows, r.watches = nil, nil

	r.write(file(entry("s", "/a")), t0.Add(5*time.Second)) // rewritten, same folders
	r.p.scan(t0.Add(30 * time.Second))
	if len(r.rows) != 0 || len(r.watches) != 0 {
		t.Fatalf("same folders wrote %+v %+v", r.rows, r.watches)
	}

	mtime := t0.Add(40 * time.Second)
	r.write(file(entry("s", "/a", "/b")), mtime)
	now := t0.Add(60 * time.Second)
	r.p.scan(now)
	if len(r.rows) != 1 {
		t.Fatalf("rows = %+v", r.rows)
	}
	e := r.rows[0]
	if !reflect.DeepEqual(e.row.Folders, []string{"/a", "/b"}) || e.row.AtStartup || !e.at.Equal(mtime) {
		t.Errorf("change row = %+v at %v", e.row, e.at)
	}
	if e.row.FirstSeen != "2026-11-23T10:00:00Z" {
		t.Errorf("first_seen = %s, want the first sighting", e.row.FirstSeen)
	}
	want := []watched{{"s", "/a", now}, {"s", "/b", now}}
	if !reflect.DeepEqual(r.watches, want) {
		t.Errorf("watches = %+v, want %+v", r.watches, want)
	}
}

func TestRestartWritesNoDuplicates(t *testing.T) {
	r := newRig(t, nil)
	r.write(file(entry("a", "/a"), entry("b", "/b")), t0.Add(-time.Hour))
	r.p.scan(t0)
	r.write(file(entry("a", "/a"), entry("b", "/b", "/c")), t0.Add(10*time.Second))
	r.p.scan(t0.Add(30 * time.Second))
	if len(r.rows) != 3 {
		t.Fatalf("setup wrote %d rows, want 3", len(r.rows))
	}
	stored := r.payloads()

	// A new process loads what the database holds and scans the same file.
	r2 := newRig(t, KnownFrom(stored))
	r2.file = r.file
	r2.p.o.Patterns = r.p.o.Patterns
	r2.p.scan(t0.Add(time.Hour))
	if len(r2.rows) != 0 || len(r2.watches) != 0 {
		t.Fatalf("restart wrote %+v, watched %+v", r2.rows, r2.watches)
	}

	// A folder change that happened while Garret was off is recorded, not watched.
	r2.write(file(entry("a", "/a", "/z"), entry("b", "/b", "/c")), t0.Add(2*time.Hour))
	r3 := newRig(t, KnownFrom(stored))
	r3.p.o.Patterns = r.p.o.Patterns
	r3.p.scan(t0.Add(3 * time.Hour))
	if len(r3.rows) != 1 || r3.rows[0].row.SessionID != "a" || !r3.rows[0].row.AtStartup || len(r3.watches) != 0 {
		t.Fatalf("restart after a change: %+v, watched %+v", r3.rows, r3.watches)
	}
	if r3.rows[0].row.FirstSeen != "2026-11-23T10:00:00Z" {
		t.Errorf("first_seen = %s", r3.rows[0].row.FirstSeen)
	}
}

func TestKnownFromKeepsLatestFoldersAndSkipsJunk(t *testing.T) {
	got := KnownFrom([]string{
		`{"session_id":"s","folders":["/a"],"first_seen":"2026-11-23T10:00:00Z"}`,
		`not json`,
		`{"folders":["/x"]}`,
		`{"session_id":"s","folders":["/b"],"first_seen":"2026-11-23T11:00:00Z"}`,
	})
	want := map[string]Known{"s": {Folders: []string{"/b"}, FirstSeen: "2026-11-23T10:00:00Z"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestBadFilesAreLoggedOnceAndSkipped(t *testing.T) {
	var logs bytes.Buffer
	log.SetOutput(&logs)
	defer log.SetOutput(os.Stderr)

	r := newRig(t, nil)
	r.write(`{"entries": [`, t0.Add(-time.Hour))
	r.p.scan(t0)
	r.p.scan(t0.Add(30 * time.Second))             // unchanged: not parsed, not logged again
	r.write(`{"entries": [{`, t0.Add(time.Minute)) // changed, still bad
	r.p.scan(t0.Add(time.Minute))
	if len(r.rows) != 0 {
		t.Fatalf("rows from bad JSON: %+v", r.rows)
	}
	if n := strings.Count(logs.String(), "bad JSON"); n != 1 {
		t.Errorf("logged %d times, want once:\n%s", n, logs.String())
	}

	// Fixed: parsed, and a later problem is logged again.
	r.write(file(entry("s", "/a")), t0.Add(2*time.Minute))
	r.p.scan(t0.Add(2 * time.Minute))
	if len(r.rows) != 1 {
		t.Fatalf("rows after the fix: %+v", r.rows)
	}
	r.write(`{`, t0.Add(3*time.Minute))
	r.p.scan(t0.Add(3 * time.Minute))
	if n := strings.Count(logs.String(), "bad JSON"); n != 2 {
		t.Errorf("logged %d times after recovery and a new problem, want 2", n)
	}
	if strings.Contains(logs.String(), `"entries"`) {
		t.Errorf("log holds file content:\n%s", logs.String())
	}
}

func TestUnreadableAndMissingFilesAreSkipped(t *testing.T) {
	var logs bytes.Buffer
	log.SetOutput(&logs)
	defer log.SetOutput(os.Stderr)

	// A folder with the file's name matches the glob but cannot be read as a file.
	r := newRig(t, nil)
	if err := os.Mkdir(r.file, 0o755); err != nil {
		t.Fatal(err)
	}
	r.p.scan(t0)
	r.p.scan(t0.Add(30 * time.Second))
	if len(r.rows) != 0 {
		t.Fatalf("rows = %+v", r.rows)
	}
	if n := strings.Count(logs.String(), "cannot read"); n != 1 {
		t.Errorf("unreadable file logged %d times, want once:\n%s", n, logs.String())
	}

	// No file at all is not an error and logs nothing.
	logs.Reset()
	empty := New(Options{Patterns: []string{filepath.Join(t.TempDir(), "*", FileName)}, Emit: func(time.Time, []byte) { t.Error("emit") }})
	empty.scan(t0)
	if logs.Len() != 0 {
		t.Errorf("missing file logged: %s", logs.String())
	}
}

func TestEmptyFileMeansNoSessions(t *testing.T) {
	r := newRig(t, nil)
	r.write("", t0.Add(-time.Hour))
	r.p.scan(t0)
	if len(r.rows) != 0 {
		t.Fatalf("rows = %+v", r.rows)
	}
}

func TestStartAndStop(t *testing.T) {
	r := newRig(t, nil)
	r.write(string(fixture(t)), t0)
	var got = make(chan struct{}, 4)
	r.p.o.Emit = func(time.Time, []byte) { got <- struct{}{} }
	r.p.o.Interval = 10 * time.Millisecond
	r.p.Start()
	for i := 0; i < 2; i++ {
		select {
		case <-got:
		case <-time.After(5 * time.Second):
			t.Fatal("no row from the running poller")
		}
	}
	r.p.Stop()
	New(Options{Emit: func(time.Time, []byte) {}}).Stop() // stopping one that never started is fine
}

func TestDerive(t *testing.T) {
	for name, c := range map[string]struct {
		row                 Row
		wantCwd, wantTarget string
	}{
		"one folder":  {Row{SessionID: idA, Folders: []string{folderA}}, folderA, folderA},
		"two folders": {Row{SessionID: "s", Folders: []string{"/a", "/b"}}, "/a", "/a; /b"},
		"no folders":  {Row{SessionID: "s", Folders: []string{}}, "", ""},
	} {
		body, _ := json.Marshal(c.row)
		evs, err := adapter.Derive(Agent, t0, body)
		if err != nil || len(evs) != 1 {
			t.Fatalf("%s: %v %v", name, evs, err)
		}
		e := evs[0]
		if e.Kind != "cowork_session" || e.Phase != "none" || e.Agent != "cowork" || e.SessionID != c.row.SessionID ||
			e.Cwd != c.wantCwd || e.Target != c.wantTarget || !e.TS.Equal(t0) {
			t.Errorf("%s: event = %+v", name, e)
		}
	}
	if _, err := adapter.Derive(Agent, t0, []byte("nope")); err == nil {
		t.Error("bad payload derived without an error")
	}
	if _, ok := adapter.Get(Agent); ok {
		t.Error("cowork must not be a registered (postable) agent")
	}
}

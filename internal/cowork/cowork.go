// Package cowork records Cowork sessions. Cowork (the agent tab of the Claude desktop
// app) runs in Anthropic's cloud, so no hook ever fires for it. The desktop app does
// keep one local file, remote-session-spaces.json, that lists each session and the
// folders on this computer it is connected to. This package polls that file, writes
// one raw row per new session (or changed folder list) and hands the folders to the
// file watcher, so the files Cowork writes there are recorded too.
//
// It reads remote-session-spaces.json and nothing else in the Claude app folders. The
// file has no timestamps, no prompts and no credentials.
package cowork

import (
	"context"
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/Jose-Maria-Martins/Garret/internal/adapter"
)

const (
	// Agent is the source name of Cowork rows in events_raw and events.
	Agent = "cowork"
	// Kind is the kind of the derived event.
	Kind = "cowork_session"
	// FileName is the one file that is read.
	FileName = "remote-session-spaces.json"
	// Interval is how often the file is checked.
	Interval = 30 * time.Second
)

// Patterns are the places the file lives, as globs. It is a variable so tests can
// point it at a temporary folder. The package folder suffix after "claude_" and both
// uuids vary; older installs keep the file under %APPDATA%.
var Patterns = defaultPatterns()

func defaultPatterns() []string {
	var p []string
	tail := filepath.Join("local-agent-mode-sessions", "*", "*", FileName)
	if d := os.Getenv("LOCALAPPDATA"); d != "" {
		p = append(p, filepath.Join(d, "Claude-Data", "claude_*", tail))
	}
	if d := os.Getenv("APPDATA"); d != "" {
		p = append(p, filepath.Join(d, "Claude", tail))
	}
	return p
}

// Find returns the files that match the patterns, sorted.
func Find(patterns []string) []string {
	var out []string
	for _, pat := range patterns {
		m, _ := filepath.Glob(pat) // the only error is a bad pattern
		out = append(out, m...)
	}
	sort.Strings(out)
	return out
}

// Session is one entry of remote-session-spaces.json.
type Session struct {
	ID      string
	Folders []string
}

// Parse reads the file content. An empty file or one without entries has no sessions.
// Entries without a session id are skipped; a missing folders list is an empty one.
// If an id appears twice the later entry wins.
func Parse(b []byte) ([]Session, error) {
	if len(strings.TrimSpace(string(b))) == 0 {
		return nil, nil
	}
	var f struct {
		Entries []struct {
			SessionID string   `json:"sessionId"`
			Folders   []string `json:"folders"`
		} `json:"entries"`
	}
	if err := json.Unmarshal(b, &f); err != nil {
		return nil, err
	}
	var out []Session
	at := map[string]int{}
	for _, e := range f.Entries {
		if e.SessionID == "" {
			continue
		}
		s := Session{ID: e.SessionID, Folders: []string{}}
		for _, d := range e.Folders {
			if d != "" {
				s.Folders = append(s.Folders, d)
			}
		}
		if i, ok := at[s.ID]; ok {
			out[i] = s
			continue
		}
		at[s.ID] = len(out)
		out = append(out, s)
	}
	return out, nil
}

// Row is the payload of a cowork raw row. FirstSeen is when Garret first saw the
// session. FileMtime is when the app last wrote the file. AtStartup is true for a
// session that was already in the file when Garret first looked, whose real start is
// unknown.
type Row struct {
	SessionID string   `json:"session_id"`
	Folders   []string `json:"folders"`
	FirstSeen string   `json:"first_seen"`
	FileMtime string   `json:"file_mtime"`
	AtStartup bool     `json:"at_startup"`
}

func init() { adapter.RegisterInternal(Agent, derive) }

// derive turns a cowork payload into one event. Several rows may share a session id
// (a change of folders writes a new row); each one derives its own event.
func derive(raw []byte) ([]adapter.Event, error) {
	var r Row
	if err := json.Unmarshal(raw, &r); err != nil {
		return nil, err
	}
	ev := adapter.Event{SessionID: r.SessionID, Phase: "none", Kind: Kind, Target: strings.Join(r.Folders, "; ")}
	if len(r.Folders) > 0 {
		ev.Cwd = r.Folders[0]
	}
	return []adapter.Event{ev}, nil
}

// Known is what is already recorded for a session.
type Known struct {
	Folders   []string
	FirstSeen string
}

// KnownFrom reads stored payloads (oldest first) into the sessions already recorded,
// each with its latest folder list. A payload that does not parse is skipped.
func KnownFrom(payloads []string) map[string]Known {
	out := map[string]Known{}
	for _, p := range payloads {
		var r Row
		if json.Unmarshal([]byte(p), &r) != nil || r.SessionID == "" {
			continue
		}
		k := out[r.SessionID]
		if k.FirstSeen == "" {
			k.FirstSeen = r.FirstSeen
		}
		k.Folders = r.Folders
		out[r.SessionID] = k
	}
	return out
}

// Options configure a Poller. Emit is required.
type Options struct {
	// Emit stores one raw row. at is the time the row is filed under.
	Emit func(at time.Time, payload []byte)
	// Watch hands one folder of a session that started while Garret was running to
	// the file watcher. It may be nil.
	Watch func(session, folder string, at time.Time)
	// Known holds the sessions recorded by an earlier run, so a restart writes no
	// duplicates.
	Known    map[string]Known
	Patterns []string // default: the package variable Patterns
	Interval time.Duration
	Now      func() time.Time
}

type fileState struct {
	mtime time.Time
	size  int64
}

// Poller checks the file every Interval. All its state belongs to its own goroutine
// (or to tests that call scan directly).
type Poller struct {
	o       Options
	known   map[string]Known
	seen    map[string]fileState
	logged  map[string]bool // files whose problem was already logged
	prev    time.Time       // when the previous scan started
	scanned bool
	cancel  context.CancelFunc
	done    chan struct{}
}

// New creates a Poller. Call Start to run it.
func New(o Options) *Poller {
	if o.Patterns == nil {
		o.Patterns = Patterns
	}
	if o.Interval == 0 {
		o.Interval = Interval
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	p := &Poller{o: o, known: map[string]Known{}, seen: map[string]fileState{}, logged: map[string]bool{}}
	for id, k := range o.Known {
		p.known[id] = k
	}
	return p
}

// Start scans once and then every Interval, in its own goroutine.
func (p *Poller) Start() {
	ctx, cancel := context.WithCancel(context.Background())
	p.cancel = cancel
	p.done = make(chan struct{})
	go func() {
		defer close(p.done)
		t := time.NewTicker(p.o.Interval)
		defer t.Stop()
		for {
			p.safeScan()
			select {
			case <-t.C:
			case <-ctx.Done():
				return
			}
		}
	}()
}

// Stop ends the goroutine and waits for it.
func (p *Poller) Stop() {
	if p.cancel != nil {
		p.cancel()
		<-p.done
	}
}

// safeScan never lets a panic out: the recorder must go on whatever the file holds.
func (p *Poller) safeScan() {
	defer func() {
		if r := recover(); r != nil {
			log.Printf("cowork: scan failed: %v", r)
		}
	}()
	p.scan(p.o.Now())
}

// problem logs a trouble with a file once, until the file works again.
func (p *Poller) problem(path, what string, err error) {
	if p.logged[path] {
		return
	}
	p.logged[path] = true
	log.Printf("cowork: %s %s: %v", what, path, err)
}

// scan looks at every file once. A file is read only when its modified time or size
// differs from the last scan.
func (p *Poller) scan(now time.Time) {
	first := !p.scanned
	for _, path := range Find(p.o.Patterns) {
		fi, err := os.Stat(path)
		if err != nil {
			p.problem(path, "cannot stat", err)
			continue
		}
		st := fileState{fi.ModTime(), fi.Size()}
		if old, ok := p.seen[path]; ok && old.mtime.Equal(st.mtime) && old.size == st.size {
			continue
		}
		b, err := os.ReadFile(path)
		if err != nil {
			p.problem(path, "cannot read", err) // not remembered, so the next scan tries again
			continue
		}
		p.seen[path] = st
		sessions, err := Parse(b)
		if err != nil {
			p.problem(path, "bad JSON in", err)
			continue
		}
		delete(p.logged, path)
		p.apply(sessions, st.mtime, now, first)
	}
	p.prev, p.scanned = now, true
}

// apply writes a row for each new session and each session whose folders changed.
// The row is filed at the file's modified time when the file was written after the
// previous scan (the change happened between the two scans), and at the scan time
// otherwise. Anything found on the first scan of this run is at_startup: it may be old
// or running, so its folders are not handed to the watcher.
func (p *Poller) apply(sessions []Session, mtime, now time.Time, first bool) {
	at := now
	if !first && mtime.After(p.prev) && !mtime.After(now) {
		at = mtime
	}
	for _, s := range sessions {
		k, known := p.known[s.ID]
		if known && equal(k.Folders, s.Folders) {
			continue
		}
		if !known {
			k.FirstSeen = now.UTC().Format(time.RFC3339)
		}
		k.Folders = s.Folders
		p.known[s.ID] = k
		body, _ := json.Marshal(Row{
			SessionID: s.ID, Folders: s.Folders, FirstSeen: k.FirstSeen,
			FileMtime: mtime.UTC().Format(time.RFC3339), AtStartup: first,
		})
		p.o.Emit(at, body)
		if !first && p.o.Watch != nil {
			for _, d := range s.Folders {
				p.o.Watch(s.ID, d, now)
			}
		}
	}
}

func equal(a, b []string) bool {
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

// Package watch records files changed on disk while an agent session is active, so
// changes made by commands and scripts (which hooks do not see) still show up.
//
// This file holds the parts that are the same on every OS: which roots to watch,
// which paths to ignore, and merging bursts of changes. The OS-specific part is
// start_windows.go; other systems use a stub that does nothing.
package watch

import (
	"encoding/binary"
	"encoding/json"
	"path/filepath"
	"runtime"
	"strings"
	"time"
	"unicode/utf16"

	"github.com/Jose-Maria-Martins/Garret/internal/adapter"
)

// Agent is the source name of file changes in events_raw and events.
const Agent = "fs"

// ignoredDirs are directory names that are never reported (build output, caches,
// dependencies and version control internals). A path is ignored when any segment
// below the root has one of these names.
var ignoredDirs = []string{
	".git", "node_modules", ".venv", "venv", "__pycache__", ".next", "target", "dist",
	"build", ".cache", ".idea", ".vs", ".gradle", "bin", "obj",
}

// RawEvent is one change as the OS reports it, before merging.
type RawEvent struct {
	Root     string
	Path     string // full path of the file (the new path for a rename)
	Old      string // old full path, for a rename
	Op       string // created | modified | removed | renamed
	Overflow bool   // the OS dropped changes for this root
}

// Change is one merged change, and the JSON payload of an fs raw row.
type Change struct {
	Root      string   `json:"root"`
	Path      string   `json:"path"`
	Ops       []string `json:"ops"`
	OldPath   string   `json:"old_path"`
	SessionID string   `json:"session_id"`
	Overflow  bool     `json:"overflow"`
}

func init() { adapter.RegisterInternal(Agent, derive) }

// derive turns an fs payload into one event.
func derive(raw []byte) ([]adapter.Event, error) {
	var c Change
	if err := json.Unmarshal(raw, &c); err != nil {
		return nil, err
	}
	ev := adapter.Event{SessionID: c.SessionID, Cwd: c.Root, Phase: "none", Kind: "file_change", Target: c.Path}
	if c.Overflow {
		ev.Kind, ev.Target = "file_overflow", "some changes were missed"
	} else if c.OldPath != "" {
		ev.Target = c.OldPath + " -> " + c.Path
	}
	return []adapter.Event{ev}, nil
}

// foldCase is true where file names compare without regard to case.
var foldCase = runtime.GOOS == "windows"

func samePath(a, b string) bool {
	if foldCase {
		return strings.EqualFold(a, b)
	}
	return a == b
}

// within reports whether path is base or inside it.
func within(path, base string) bool {
	if samePath(path, base) {
		return true
	}
	prefix := strings.TrimSuffix(base, string(filepath.Separator)) + string(filepath.Separator)
	if len(path) < len(prefix) {
		return false
	}
	return samePath(path[:len(prefix)], prefix)
}

// unsafeRoot returns why a directory must not be watched, or "" if it may be.
// It refuses relative paths, a drive root, the home directory and anything above
// it, and Garret's own data folder, anything inside it or anything containing it
// (the database writes would otherwise feed the watcher forever).
func unsafeRoot(root, home, dataDir string) string {
	switch {
	case !filepath.IsAbs(root):
		return "not an absolute path"
	case filepath.Dir(root) == root:
		return "a drive root"
	case home != "" && within(home, root):
		return "the home folder or a folder above it"
	case dataDir != "" && (within(root, dataDir) || within(dataDir, root)):
		return "Garret's own data folder"
	}
	return ""
}

// ignored reports whether path (inside root) has an ignored directory name below root.
func ignored(root, path string) bool {
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return false
	}
	for _, seg := range strings.Split(rel, string(filepath.Separator)) {
		for _, name := range ignoredDirs {
			if strings.EqualFold(seg, name) {
				return true
			}
		}
	}
	return false
}

// sess is one agent session known to be working in a folder.
type sess struct {
	id     string // the session id reported on changes (the map key adds the folder for Cowork)
	cwd    string
	last   time.Time
	cowork bool // a Cowork session: a file change under cwd counts as activity
}

// tracker knows which sessions are active. A session is active from its first event
// until SessionEnd, or until idle has passed without an event.
type tracker struct {
	idle time.Duration
	sess map[string]*sess
}

func newTracker(idle time.Duration) *tracker {
	return &tracker{idle: idle, sess: map[string]*sess{}}
}

func (t *tracker) touch(id, cwd string, at time.Time) {
	s := t.sess[id]
	if s == nil {
		s = &sess{id: id}
		t.sess[id] = s
	}
	s.cwd = filepath.Clean(cwd)
	if at.After(s.last) {
		s.last = at
	}
}

// touchCowork is touch for a Cowork session. One session is connected to several
// folders, so each folder is tracked on its own, all under the same session id.
func (t *tracker) touchCowork(id, cwd string, at time.Time) {
	cwd = filepath.Clean(cwd)
	key := id + "|" + cwd
	s := t.sess[key]
	if s == nil {
		s = &sess{id: id, cwd: cwd, cowork: true}
		t.sess[key] = s
	}
	if at.After(s.last) {
		s.last = at
	}
}

func (t *tracker) end(id string) { delete(t.sess, id) }

// refreshCowork counts a change to path as activity of every Cowork session whose
// folder holds it. Sessions of other agents are never touched.
func (t *tracker) refreshCowork(path string, now time.Time) {
	for _, s := range t.sess {
		if s.cowork && within(path, s.cwd) && now.After(s.last) {
			s.last = now
		}
	}
}

// roots returns the folders to watch, each with its most recently active session.
// Idle sessions are forgotten. Folders for which allow is false are skipped. A
// folder inside another active folder is covered by it, so only the outer one is
// returned (its session is the most recent of the group).
func (t *tracker) roots(now time.Time, allow func(root string) bool) map[string]string {
	type pick struct {
		id     string
		last   time.Time
		cowork bool
	}
	// A Cowork session's activity is refreshed by every change in its folder, so it
	// would always look the most recent. Any other session in the same place wins.
	better := func(a, b pick) bool {
		if a.cowork != b.cowork {
			return !a.cowork
		}
		return a.last.After(b.last)
	}
	byCwd := map[string]pick{}
	for key, s := range t.sess {
		if now.Sub(s.last) >= t.idle {
			delete(t.sess, key)
			continue
		}
		if !allow(s.cwd) {
			continue
		}
		p := pick{s.id, s.last, s.cowork}
		if q, ok := byCwd[s.cwd]; !ok || better(p, q) {
			byCwd[s.cwd] = p
		}
	}
	out := map[string]pick{}
	for cwd, p := range byCwd {
		outer := cwd
		for o := range byCwd {
			if o != cwd && within(cwd, o) && len(o) < len(outer) {
				outer = o
			}
		}
		if q, ok := out[outer]; !ok || better(p, q) {
			out[outer] = p
		}
	}
	res := make(map[string]string, len(out))
	for root, p := range out {
		res[root] = p.id
	}
	return res
}

type pending struct {
	ch  Change
	due time.Time
}

// coalescer merges changes to one path that arrive within a window into one Change.
type coalescer struct {
	window time.Duration
	pend   map[string]*pending
	order  []string
}

func newCoalescer(window time.Duration) *coalescer {
	return &coalescer{window: window, pend: map[string]*pending{}}
}

func (c *coalescer) add(ev RawEvent, now time.Time) {
	key := ev.Path
	if ev.Overflow {
		key = ev.Root + "\x00overflow"
	}
	p := c.pend[key]
	if p == nil {
		p = &pending{ch: Change{Root: ev.Root, Path: ev.Path, Overflow: ev.Overflow}, due: now.Add(c.window)}
		c.pend[key] = p
		c.order = append(c.order, key)
	}
	if ev.Old != "" && p.ch.OldPath == "" {
		p.ch.OldPath = ev.Old
	}
	if ev.Op == "" {
		return
	}
	for _, o := range p.ch.Ops {
		if o == ev.Op {
			return
		}
	}
	p.ch.Ops = append(p.ch.Ops, ev.Op)
}

// take returns the changes whose window has ended (all of them if all is true),
// in the order they were first seen.
func (c *coalescer) take(now time.Time, all bool) []Change {
	var out []Change
	keep := c.order[:0]
	for _, key := range c.order {
		p := c.pend[key]
		if all || !p.due.After(now) {
			out = append(out, p.ch)
			delete(c.pend, key)
		} else {
			keep = append(keep, key)
		}
	}
	c.order = keep
	return out
}

// Windows file action codes in a FILE_NOTIFY_INFORMATION record.
const (
	actionAdded      = 1
	actionRemoved    = 2
	actionModified   = 3
	actionRenamedOld = 4
	actionRenamedNew = 5
)

// parseNotify reads a buffer of FILE_NOTIFY_INFORMATION records (as returned by
// ReadDirectoryChanges) into events. A rename arrives as an old-name record followed
// by a new-name record and becomes one event; a lone half is a removal or a creation.
// It is plain byte parsing, so it works and is tested on every OS.
func parseNotify(root string, buf []byte) []RawEvent {
	type rec struct {
		action uint32
		name   string
	}
	var recs []rec
	off := 0
	for off+12 <= len(buf) {
		next := int(binary.LittleEndian.Uint32(buf[off:]))
		action := binary.LittleEndian.Uint32(buf[off+4:])
		n := int(binary.LittleEndian.Uint32(buf[off+8:]))
		if off+12+n > len(buf) || n%2 != 0 {
			break
		}
		u := make([]uint16, n/2)
		for i := range u {
			u[i] = binary.LittleEndian.Uint16(buf[off+12+2*i:])
		}
		recs = append(recs, rec{action, string(utf16.Decode(u))})
		if next == 0 {
			break
		}
		off += next
	}
	var out []RawEvent
	for i := 0; i < len(recs); i++ {
		r := recs[i]
		if r.name == "" {
			continue
		}
		full := filepath.Join(root, r.name)
		ev := RawEvent{Root: root, Path: full}
		switch r.action {
		case actionAdded:
			ev.Op = "created"
		case actionModified:
			ev.Op = "modified"
		case actionRenamedNew:
			ev.Op = "created"
		case actionRemoved:
			ev.Op = "removed"
		case actionRenamedOld:
			if i+1 < len(recs) && recs[i+1].action == actionRenamedNew && recs[i+1].name != "" {
				ev.Op, ev.Old, ev.Path = "renamed", full, filepath.Join(root, recs[i+1].name)
				i++
			} else {
				ev.Op = "removed"
			}
		default:
			continue
		}
		out = append(out, ev)
	}
	return out
}

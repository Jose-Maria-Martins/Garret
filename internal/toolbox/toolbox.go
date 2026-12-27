// Package toolbox looks at each skill folder and agent file Claude Code can load and
// says what is in it: a few facts from its header, counts, a fingerprint and the
// warning signs.
//
// The text of a skill or agent is read to be checked and is never kept: only the
// header's description, paths inside the item, line numbers, kinds of sign, the
// fingerprint, sizes and dates. It never follows a link out of an item's own folder.
package toolbox

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"unicode/utf16"
)

const (
	// maxFiles and maxBytes bound one item. What goes past them is not checked, and the
	// item says so.
	maxFiles = 2000
	maxBytes = 2 << 20
	// maxSigns bounds the signs kept for one item; red ones are kept first.
	maxSigns = 200
	// rules is part of every stamp. Raise it when the checks change, so that every item
	// is read again.
	rules = "1"
)

// The kinds and scopes of an item.
const (
	Skill = "skill"
	Agent = "agent"

	User    = "user"
	Project = "project"
	// Synced is a skill Claude Code copied from the claude.ai account. It keeps those in
	// skills/synced/<account>/, beside a manifest.json.
	Synced = "synced"
)

// Key says which row an item is.
type Key struct {
	Kind, Scope string
	Project     string // the session's folder for a project item, else ""
	Path        string // the item's folder or file, inside the skills or agents folder
}

// Ref is one item found on disk, not yet read.
type Ref struct {
	Key
	root string // the skill folder, or the agent file
}

// Group is one folder that was listed. An item recorded for it that Refs no longer
// holds was removed. A folder that could not be listed has no group.
type Group struct {
	Kind, Scope, Project string
	Refs                 []Ref
}

// Item is what one look found.
type Item struct {
	Key
	Name        string
	Desc        string
	OnlyYou     bool
	Model       string
	Effort      string
	Tools       []string // nil: the header names none
	Files       int
	Scripts     int
	Newest      int64 // the newest file date, in ms
	Fingerprint string
	Stamp       string // the files' sizes and dates; "" looks again next time
	Partly      bool
	Signs       []Sign
}

// Entry is one recorded item, as /api/toolbox sends it.
type Entry struct {
	K           string   `json:"k"`
	Name        string   `json:"name"`
	Scope       string   `json:"scope"`
	Project     string   `json:"project"`
	Desc        string   `json:"desc"`
	OnlyYou     bool     `json:"only_you"`
	Model       string   `json:"model"`
	Effort      string   `json:"effort"`
	Tools       []string `json:"tools"`
	Files       int      `json:"files"`
	Scripts     int      `json:"scripts"`
	First       int64    `json:"first"`
	Changed     int64    `json:"changed"`
	Checked     int64    `json:"checked"`
	Partly      bool     `json:"partly"`
	Removed     bool     `json:"removed"`
	Fingerprint string   `json:"fingerprint"`
	Signs       []Sign   `json:"signs"`
}

func sameFolder(p string) string {
	return strings.ToLower(filepath.ToSlash(filepath.Clean(p)))
}

// List finds the items of the user's own folders (cwd "") or of the project in cwd.
func List(home, cwd string) []Group {
	base, scope := filepath.Join(home, ".claude"), User
	if cwd != "" {
		base, scope = filepath.Join(cwd, ".claude"), Project
		// A session started in the home folder has no skills of its own.
		if sameFolder(base) == sameFolder(filepath.Join(home, ".claude")) {
			return nil
		}
	}
	var groups []Group
	add := func(kind, scope string, refs []Ref, ok bool) {
		if ok {
			groups = append(groups, Group{Kind: kind, Scope: scope, Project: cwd, Refs: refs})
		}
	}
	skills := filepath.Join(base, "skills")
	refs, ok := skillRefs(skills, "", scope, cwd)
	add(Skill, scope, refs, ok)
	if cwd == "" {
		refs, ok = syncedRefs(filepath.Join(skills, Synced))
		add(Skill, Synced, refs, ok)
	}
	refs, ok = agentRefs(filepath.Join(base, "agents"), "", scope, cwd, 0)
	add(Agent, scope, refs, ok)
	return groups
}

// readDir lists a folder. A folder that does not exist is empty, not an error.
func readDir(dir string) ([]os.DirEntry, bool) {
	entries, err := os.ReadDir(dir)
	return entries, err == nil || errors.Is(err, fs.ErrNotExist)
}

// skillRefs lists the folders of dir that hold a SKILL.md. A skill folder may itself be
// a link: Claude Code loads it, so it is looked at where it points.
func skillRefs(dir, prefix, scope, cwd string) ([]Ref, bool) {
	entries, ok := readDir(dir)
	var out []Ref
	for _, e := range entries {
		root := filepath.Join(dir, e.Name())
		if _, err := os.Stat(filepath.Join(root, "SKILL.md")); err == nil {
			out = append(out, Ref{Key{Skill, scope, cwd, prefix + e.Name()}, root})
		} else if !errors.Is(err, fs.ErrNotExist) && e.IsDir() {
			ok = false
		}
	}
	return out, ok
}

func syncedRefs(dir string) ([]Ref, bool) {
	buckets, ok := readDir(dir)
	var out []Ref
	for _, b := range buckets {
		bucket := filepath.Join(dir, b.Name())
		if _, err := os.Stat(filepath.Join(bucket, "manifest.json")); err != nil {
			continue
		}
		refs, listed := skillRefs(bucket, b.Name()+"/", Synced, "")
		out, ok = append(out, refs...), ok && listed
	}
	return out, ok
}

// agentRefs lists the .md files of an agents folder and its own subfolders.
func agentRefs(dir, prefix, scope, cwd string, depth int) ([]Ref, bool) {
	entries, ok := readDir(dir)
	var out []Ref
	for _, e := range entries {
		full := filepath.Join(dir, e.Name())
		switch {
		case e.IsDir():
			if depth < 4 {
				refs, listed := agentRefs(full, prefix+e.Name()+"/", scope, cwd, depth+1)
				out, ok = append(out, refs...), ok && listed
			}
		case strings.EqualFold(filepath.Ext(e.Name()), ".md"):
			if info, err := os.Stat(full); err == nil && info.Mode().IsRegular() {
				out = append(out, Ref{Key{Agent, scope, cwd, prefix + e.Name()}, full})
			}
		}
	}
	return out, ok
}

type file struct {
	rel, full string
	size      int64
	mtime     int64 // ns
}

// files walks the item without opening any file. partly is true when something of it is
// left out.
func (r Ref) files() (out []file, partly bool, err error) {
	if r.Kind == Agent {
		info, err := os.Stat(r.root)
		if err != nil {
			return nil, false, err
		}
		return []file{{path.Base(r.Path), r.root, info.Size(), info.ModTime().UnixNano()}}, false, nil
	}
	var walk func(dir, prefix string, depth int)
	walk = func(dir, prefix string, depth int) {
		entries, e := os.ReadDir(dir)
		if e != nil {
			partly = true
			if prefix == "" {
				err = e
			}
			return
		}
		for _, entry := range entries {
			name, full := entry.Name(), filepath.Join(dir, entry.Name())
			switch {
			case len(out) >= maxFiles:
				partly = true
				return
			case entry.IsDir():
				switch {
				case name == ".git" || name == "__pycache__":
				case name == "node_modules" || depth >= 32:
					partly = true // other people's code, and far too much of it
				default:
					walk(full, prefix+name+"/", depth+1)
				}
			case entry.Type().IsRegular():
				info, e := entry.Info()
				if e != nil {
					partly = true
					continue
				}
				out = append(out, file{prefix + name, full, info.Size(), info.ModTime().UnixNano()})
			default:
				partly = true // a link, or something that is not a file
			}
		}
	}
	walk(r.root, "", 0)
	sort.Slice(out, func(i, j int) bool { return out[i].rel < out[j].rel })
	return out, partly, err
}

// ErrStopped is Look's error when between says to stop.
var ErrStopped = errors.New("look stopped")

// Look reads the item, unless its files' sizes and dates still give the stamp last: then
// unchanged is true and no file is opened.
//
// between, if not nil, is called before each file is read, so that a large item does not
// keep its caller from other work. False stops the look.
func (r Ref) Look(last string, between func() bool) (item Item, unchanged bool, err error) {
	files, partly, err := r.files()
	if err != nil {
		return item, false, err
	}
	h := sha256.New()
	fmt.Fprintf(h, "%s %t\n", rules, partly)
	for _, f := range files {
		fmt.Fprintf(h, "%q %d %d\n", f.rel, f.size, f.mtime)
	}
	stamp := hex.EncodeToString(h.Sum(nil))
	if stamp == last {
		return item, true, nil
	}

	item = Item{Key: r.Key, Files: len(files), Partly: partly, Stamp: stamp, Signs: []Sign{}}
	if r.Kind == Skill {
		item.Name = path.Base(r.Path)
	} else {
		item.Name = strings.TrimSuffix(path.Base(r.Path), filepath.Ext(r.Path))
	}
	finger := sha256.New()
	for _, f := range files {
		if between != nil && !between() {
			return item, false, ErrStopped
		}
		item.Newest = max(item.Newest, f.mtime/1e6)
		data, err := read(f.full)
		if err != nil {
			item.Partly, item.Stamp = true, ""
			fmt.Fprintf(finger, "%q unread\n", f.rel)
			continue
		}
		if len(data) > maxBytes {
			data, item.Partly = data[:maxBytes], true
		}
		fmt.Fprintf(finger, "%q %d %d\n", f.rel, f.size, len(data))
		finger.Write(data)

		main := r.Kind == Agent || f.rel == "SKILL.md"
		script := isScript(f.rel, data)
		if script {
			item.Scripts++
		}
		text, ok := decode(data, script || main || isDocument(f.rel))
		if !ok {
			continue
		}
		if main {
			head := header(text)
			if head.name != "" && r.Kind == Agent {
				item.Name = head.name
			}
			item.Desc, item.OnlyYou = head.desc, head.onlyYou
			if r.Kind == Agent {
				item.Model, item.Effort, item.Tools = head.model, head.effort, head.tools
			}
		}
		rel := cut(f.rel, 300)
		item.Signs = append(item.Signs, check(rel, text, script, main, r.Kind)...)
	}
	item.Name = cut(item.Name, 200)
	item.Fingerprint = hex.EncodeToString(finger.Sum(nil))
	sort.SliceStable(item.Signs, func(i, j int) bool { return item.Signs[i].Level == Red && item.Signs[j].Level != Red })
	if len(item.Signs) > maxSigns {
		item.Signs, item.Partly = item.Signs[:maxSigns], true
	}
	return item, false, nil
}

// read returns at most one byte more than maxBytes of a file.
func read(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(io.LimitReader(f, maxBytes+1))
}

var scriptExt = map[string]bool{".sh": true, ".bash": true, ".zsh": true, ".fish": true, ".py": true, ".js": true, ".mjs": true, ".cjs": true,
	".ts": true, ".ps1": true, ".psm1": true, ".bat": true, ".cmd": true, ".rb": true, ".pl": true, ".php": true, ".lua": true, ".vbs": true, ".awk": true}

func isScript(rel string, data []byte) bool {
	return scriptExt[strings.ToLower(path.Ext(rel))] || bytes.HasPrefix(data, []byte("#!"))
}

func isDocument(rel string) bool {
	switch strings.ToLower(path.Ext(rel)) {
	case ".md", ".markdown", ".txt":
		return true
	}
	return false
}

// decode returns the text of a file. A file with zero bytes is binary, unless it is a
// script or a document anyway (a zero byte must not hide one).
func decode(data []byte, must bool) (string, bool) {
	if len(data) >= 2 && (data[0] == 0xff && data[1] == 0xfe || data[0] == 0xfe && data[1] == 0xff) {
		lo, hi := 0, 1
		if data[0] == 0xfe {
			lo, hi = 1, 0
		}
		units := make([]uint16, 0, len(data)/2)
		for i := 2; i+1 < len(data); i += 2 {
			units = append(units, uint16(data[i+lo])|uint16(data[i+hi])<<8)
		}
		return string(utf16.Decode(units)), true
	}
	if bytes.IndexByte(data[:min(len(data), 8000)], 0) >= 0 {
		if !must {
			return "", false
		}
		data = bytes.ReplaceAll(data, []byte{0}, nil)
	}
	return strings.TrimPrefix(string(data), "\ufeff"), true
}

// cut shortens s to at most n characters.
func cut(s string, n int) string {
	i := 0
	for at := range s {
		if i == n {
			return s[:at]
		}
		i++
	}
	return s
}

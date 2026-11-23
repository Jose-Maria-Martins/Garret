package claudecode

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/Jose-Maria-Martins/Garret/internal/adapter"
	"github.com/Jose-Maria-Martins/Garret/internal/app"
)

// httpEvents get an HTTP hook. SessionStart does not accept HTTP hooks.
var httpEvents = []string{"SessionEnd", "UserPromptSubmit", "PreToolUse", "PostToolUse", "PostToolUseFailure", "SubagentStart", "SubagentStop"}

var allEvents = append([]string{"SessionStart"}, httpEvents...)

func hookURL() string { return app.HookURLPrefix + Name }

func sessionStartCommand(goos string) string {
	curl := "curl"
	if goos == "windows" {
		curl = "curl.exe"
	}
	return curl + ` -s -m 1 -X POST -H "Content-Type: application/json" --data-binary @- ` + hookURL()
}

// orderedMap marshals key/value pairs in the given order.
type orderedMap [][2]any

func (m orderedMap) MarshalJSON() ([]byte, error) {
	var b bytes.Buffer
	b.WriteByte('{')
	for i, kv := range m {
		if i > 0 {
			b.WriteByte(',')
		}
		b.Write(mustJSON(kv[0]))
		b.WriteByte(':')
		b.Write(mustJSON(kv[1]))
	}
	b.WriteByte('}')
	return b.Bytes(), nil
}

func ourGroup(event, goos string) json.RawMessage {
	var entry orderedMap
	if event == "SessionStart" {
		entry = orderedMap{{"type", "command"}, {"command", sessionStartCommand(goos)}, {"async", true}}
	} else {
		entry = orderedMap{{"type", "http"}, {"url", hookURL()}, {"timeout", 2}}
	}
	return mustJSON(orderedMap{{"hooks", []any{entry}}})
}

// isOurs reports whether one hook entry belongs to Garret.
func isOurs(entry json.RawMessage) bool {
	var h struct {
		URL     string `json:"url"`
		Command string `json:"command"`
	}
	if json.Unmarshal(entry, &h) != nil {
		return false
	}
	return strings.HasPrefix(h.URL, app.HookURLPrefix) || strings.Contains(h.Command, app.HookURLPrefix)
}

func groupHooks(group json.RawMessage) (*ordered, []json.RawMessage, error) {
	g, err := parseOrdered(group)
	if err != nil {
		return nil, nil, err
	}
	var hs []json.RawMessage
	if raw, ok := g.vals["hooks"]; ok {
		if err := json.Unmarshal(raw, &hs); err != nil {
			return nil, nil, err
		}
	}
	return g, hs, nil
}

func groupHasOurs(group json.RawMessage) bool {
	_, hs, err := groupHooks(group)
	if err != nil {
		return false
	}
	for _, h := range hs {
		if isOurs(h) {
			return true
		}
	}
	return false
}

func settingsPath(opts adapter.InstallOpts) (string, error) {
	if opts.SettingsPath != "" {
		return opts.SettingsPath, nil
	}
	h, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(h, ".claude", "settings.json"), nil
}

// load reads the settings file. exists is false when it is missing.
func load(path string) (root *ordered, exists bool, err error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return newOrdered(), false, nil
	}
	if err != nil {
		return nil, false, err
	}
	if len(bytes.TrimSpace(data)) == 0 {
		return newOrdered(), true, nil
	}
	root, err = parseOrdered(data)
	if err != nil {
		return nil, true, fmt.Errorf("%s is not valid JSON (%v); nothing was changed", path, err)
	}
	return root, true, nil
}

func hooksOf(root *ordered) (*ordered, error) {
	raw, ok := root.vals["hooks"]
	if !ok {
		return newOrdered(), nil
	}
	h, err := parseOrdered(raw)
	if err != nil {
		return nil, fmt.Errorf(`"hooks" is not an object: %v; nothing was changed`, err)
	}
	return h, nil
}

func groupsOf(hooks *ordered, event string) ([]json.RawMessage, error) {
	raw, ok := hooks.vals[event]
	if !ok {
		return nil, nil
	}
	var gs []json.RawMessage
	if err := json.Unmarshal(raw, &gs); err != nil {
		return nil, fmt.Errorf(`hooks.%s is not an array: %v; nothing was changed`, event, err)
	}
	return gs, nil
}

func save(path string, root *ordered, existed bool) error {
	var out bytes.Buffer
	if err := json.Indent(&out, root.bytes(), "", "  "); err != nil {
		return err
	}
	out.WriteByte('\n')
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	if existed {
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		backup := path + ".garret-backup-" + time.Now().Format("20060102-150405.000")
		if err := os.WriteFile(backup, data, 0o600); err != nil {
			return err
		}
	}
	mode := os.FileMode(0o600)
	if st, err := os.Stat(path); err == nil {
		mode = st.Mode().Perm()
	}
	tmp := path + ".garret-tmp"
	if err := os.WriteFile(tmp, out.Bytes(), mode); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}

// Install adds the Garret hooks to the settings file.
func (a *Adapter) Install(opts adapter.InstallOpts) error {
	path, err := settingsPath(opts)
	if err != nil {
		return err
	}
	root, existed, err := load(path)
	if err != nil {
		return err
	}
	hooks, err := hooksOf(root)
	if err != nil {
		return err
	}
	changed := false
	for _, ev := range allEvents {
		groups, err := groupsOf(hooks, ev)
		if err != nil {
			return err
		}
		have := false
		for _, g := range groups {
			if groupHasOurs(g) {
				have = true
				break
			}
		}
		if have {
			opts.Printf("%s: already present, left alone", ev)
			continue
		}
		groups = append(groups, ourGroup(ev, runtime.GOOS))
		hooks.set(ev, arrayBytes(groups))
		changed = true
		if ev == "SessionStart" {
			opts.Printf("%s: added command hook (curl, async)", ev)
		} else {
			opts.Printf("%s: added http hook %s", ev, hookURL())
		}
	}
	if changed {
		root.set("hooks", hooks.bytes())
	}
	if opts.Telemetry {
		envChanged, err := addTelemetry(root, opts)
		if err != nil {
			return err
		}
		changed = changed || envChanged
	}
	if !changed {
		opts.Printf("Nothing to change in %s", path)
		return nil
	}
	if err := save(path, root, existed); err != nil {
		return err
	}
	opts.Printf("Wrote %s", path)
	return nil
}

// Uninstall removes only the Garret hooks from the settings file.
func (a *Adapter) Uninstall(opts adapter.InstallOpts) error {
	path, err := settingsPath(opts)
	if err != nil {
		return err
	}
	root, existed, err := load(path)
	if err != nil {
		return err
	}
	if !existed {
		opts.Printf("%s does not exist; nothing to remove", path)
		return nil
	}
	changed, err := removeHooks(root, opts, path)
	if err != nil {
		return err
	}
	envChanged, err := removeTelemetry(root, opts)
	if err != nil {
		return err
	}
	if !changed && !envChanged {
		return nil
	}
	if err := save(path, root, existed); err != nil {
		return err
	}
	opts.Printf("Wrote %s", path)
	return nil
}

// removeHooks removes the Garret hooks from root and reports whether it changed it.
func removeHooks(root *ordered, opts adapter.InstallOpts, path string) (bool, error) {
	if _, ok := root.vals["hooks"]; !ok {
		opts.Printf("No hooks in %s; nothing to remove", path)
		return false, nil
	}
	hooks, err := hooksOf(root)
	if err != nil {
		return false, err
	}
	changed := false
	for _, ev := range append([]string(nil), hooks.keys...) {
		groups, err := groupsOf(hooks, ev)
		if err != nil {
			return false, err
		}
		var kept []json.RawMessage
		removed := 0
		for _, g := range groups {
			if !groupHasOurs(g) {
				kept = append(kept, g)
				continue
			}
			gobj, hs, _ := groupHooks(g)
			var keepHooks []json.RawMessage
			for _, h := range hs {
				if isOurs(h) {
					removed++
				} else {
					keepHooks = append(keepHooks, h)
				}
			}
			if len(keepHooks) > 0 {
				gobj.set("hooks", arrayBytes(keepHooks))
				kept = append(kept, gobj.bytes())
			}
		}
		if removed == 0 {
			continue
		}
		changed = true
		if len(kept) == 0 {
			hooks.del(ev)
			opts.Printf("%s: removed %d Garret hook(s) and the empty event", ev, removed)
		} else {
			hooks.set(ev, arrayBytes(kept))
			opts.Printf("%s: removed %d Garret hook(s)", ev, removed)
		}
	}
	if !changed {
		opts.Printf("No Garret hooks found in %s", path)
		return false, nil
	}
	if len(hooks.keys) == 0 {
		root.del("hooks")
	} else {
		root.set("hooks", hooks.bytes())
	}
	return true, nil
}

// Status reports which events have a Garret hook.
func (a *Adapter) Status(opts adapter.InstallOpts) (adapter.InstallStatus, error) {
	path, err := settingsPath(opts)
	if err != nil {
		return adapter.InstallStatus{}, err
	}
	root, existed, err := load(path)
	if err != nil {
		return adapter.InstallStatus{}, err
	}
	st := adapter.InstallStatus{}
	if !existed {
		st.Detail = path + " does not exist"
		return st, nil
	}
	hooks, err := hooksOf(root)
	if err != nil {
		return st, err
	}
	for _, ev := range allEvents {
		gs, err := groupsOf(hooks, ev)
		if err != nil {
			return st, err
		}
		for _, g := range gs {
			if groupHasOurs(g) {
				st.Events = append(st.Events, ev)
				break
			}
		}
	}
	st.Installed = len(st.Events) == len(allEvents)
	st.Telemetry = telemetryOn(root)
	st.Detail = fmt.Sprintf("%d of %d events hooked in %s", len(st.Events), len(allEvents), path)
	return st, nil
}

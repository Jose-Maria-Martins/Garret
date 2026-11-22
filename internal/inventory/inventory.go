// Package inventory records what an agent had installed when a session started:
// MCP servers, skills, plugins and hook event names.
//
// It reads only these fields and nothing else. From ~/.claude.json and .mcp.json it
// reads, for each MCP server, the name, the type, the base name of a stdio command
// and the host of an http or sse URL. From settings.json it reads the names of the
// enabled plugins and of the events that have hooks. It never decodes env, headers,
// args, tokens or account fields, and it never opens ~/.claude/.credentials.json.
package inventory

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/Jose-Maria-Martins/Garret/internal/adapter"
)

// Agent is the source name of inventory rows in events_raw and events.
const Agent = "inventory"

// MCP is one configured MCP server.
type MCP struct {
	Name    string `json:"name"`
	Type    string `json:"type"` // stdio | http | sse
	Command string `json:"command,omitempty"`
	Host    string `json:"host,omitempty"`
	Scope   string `json:"scope"` // user | project
}

// Skill is one skill folder.
type Skill struct {
	Name  string `json:"name"`
	Scope string `json:"scope"`
}

// Inventory is the payload of an inventory raw row.
type Inventory struct {
	SessionID  string   `json:"session_id"`
	Cwd        string   `json:"cwd"`
	MCP        []MCP    `json:"mcp"`
	Skills     []Skill  `json:"skills"`
	Plugins    []string `json:"plugins"`
	HookEvents []string `json:"hook_events"`
}

// Link is the payload stored instead of an Inventory that is identical to an
// earlier one for the same folder: it points at that earlier raw row.
type Link struct {
	SessionID string `json:"session_id"`
	Cwd       string `json:"cwd"`
	SameAs    int64  `json:"same_as"`
}

func init() { adapter.RegisterInternal(Agent, derive) }

func derive(raw []byte) ([]adapter.Event, error) {
	var p struct {
		Inventory
		SameAs int64 `json:"same_as"`
	}
	if err := json.Unmarshal(raw, &p); err != nil {
		return nil, err
	}
	ev := adapter.Event{SessionID: p.SessionID, Cwd: p.Cwd, Phase: "none", Kind: "inventory"}
	if p.SameAs > 0 {
		ev.Target = fmt.Sprintf("same as inventory %d", p.SameAs)
	} else {
		ev.Target = fmt.Sprintf("%d MCP, %d skills, %d plugins", len(p.MCP), len(p.Skills), len(p.Plugins))
	}
	return []adapter.Event{ev}, nil
}

// Same reports whether two inventories are equal, ignoring the session id.
func Same(a, b Inventory) bool {
	a.SessionID, b.SessionID = "", ""
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	return bytes.Equal(x, y)
}

type mcpEntry struct {
	Type    string `json:"type"`
	Command string `json:"command"`
	URL     string `json:"url"`
}

func (e mcpEntry) kind() string {
	switch {
	case e.Type != "":
		return e.Type
	case e.URL != "":
		return "http"
	}
	return "stdio"
}

func addMCP(out *[]MCP, servers map[string]mcpEntry, scope string) {
	for name, e := range servers {
		m := MCP{Name: name, Type: e.kind(), Scope: scope}
		if m.Type == "stdio" {
			c := strings.ReplaceAll(e.Command, `\`, "/")
			m.Command = c[strings.LastIndex(c, "/")+1:]
		} else if u, err := url.Parse(e.URL); err == nil {
			m.Host = u.Host
		}
		*out = append(*out, m)
	}
}

// readJSON decodes a JSON file into v. A missing or unreadable file is not an error.
func readJSON(path string, v any) bool {
	b, err := os.ReadFile(path)
	return err == nil && json.Unmarshal(b, v) == nil
}

func sameKey(p string) string {
	return strings.ToLower(filepath.ToSlash(filepath.Clean(p)))
}

// Collect reads the inventory for a session in cwd. home is the user's home folder.
// Files that are missing or unreadable are skipped.
func Collect(home, cwd string) Inventory {
	inv := Inventory{Cwd: cwd, MCP: []MCP{}, Skills: []Skill{}, Plugins: []string{}, HookEvents: []string{}}

	var cj struct {
		MCPServers map[string]mcpEntry        `json:"mcpServers"`
		Projects   map[string]json.RawMessage `json:"projects"`
	}
	if readJSON(filepath.Join(home, ".claude.json"), &cj) {
		addMCP(&inv.MCP, cj.MCPServers, "user")
		for key, raw := range cj.Projects {
			if cwd != "" && sameKey(key) == sameKey(cwd) {
				var p struct {
					MCPServers map[string]mcpEntry `json:"mcpServers"`
				}
				if json.Unmarshal(raw, &p) == nil {
					addMCP(&inv.MCP, p.MCPServers, "project")
				}
			}
		}
	}

	plugins, hooks := map[string]bool{}, map[string]bool{}
	skills := func(dir, scope string) {
		entries, _ := os.ReadDir(dir)
		for _, e := range entries {
			if _, err := os.Stat(filepath.Join(dir, e.Name(), "SKILL.md")); err == nil {
				inv.Skills = append(inv.Skills, Skill{Name: e.Name(), Scope: scope})
			}
		}
	}
	settings := func(path string) {
		var s struct {
			EnabledPlugins map[string]bool            `json:"enabledPlugins"`
			Hooks          map[string]json.RawMessage `json:"hooks"`
		}
		if !readJSON(path, &s) {
			return
		}
		for name, on := range s.EnabledPlugins {
			if on {
				plugins[name] = true
			}
		}
		for event := range s.Hooks {
			hooks[event] = true
		}
	}

	settings(filepath.Join(home, ".claude", "settings.json"))
	skills(filepath.Join(home, ".claude", "skills"), "user")
	if cwd != "" {
		var mj struct {
			MCPServers map[string]mcpEntry `json:"mcpServers"`
		}
		if readJSON(filepath.Join(cwd, ".mcp.json"), &mj) {
			addMCP(&inv.MCP, mj.MCPServers, "project")
		}
		settings(filepath.Join(cwd, ".claude", "settings.json"))
		skills(filepath.Join(cwd, ".claude", "skills"), "project")
	}

	for n := range plugins {
		inv.Plugins = append(inv.Plugins, n)
	}
	for n := range hooks {
		inv.HookEvents = append(inv.HookEvents, n)
	}
	sort.Strings(inv.Plugins)
	sort.Strings(inv.HookEvents)
	sort.Slice(inv.MCP, func(i, j int) bool {
		a, b := inv.MCP[i], inv.MCP[j]
		if a.Scope != b.Scope {
			return a.Scope < b.Scope
		}
		return a.Name < b.Name
	})
	sort.Slice(inv.Skills, func(i, j int) bool {
		a, b := inv.Skills[i], inv.Skills[j]
		if a.Scope != b.Scope {
			return a.Scope < b.Scope
		}
		return a.Name < b.Name
	})
	return inv
}

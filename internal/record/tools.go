package record

import (
	"encoding/json"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/Jose-Maria-Martins/Garret/internal/inventory"
	"github.com/Jose-Maria-Martins/Garret/internal/store"
)

// Tool is an MCP server or a skill that was installed or used.
type Tool struct {
	K         string `json:"k"` // mcp | skill
	Name      string `json:"name"`
	Label     string `json:"label"`
	From      string `json:"from"`    // You | Project | Plugin | Claude app
	Project   string `json:"project"` // the folder of a project's own tool
	First     int64  `json:"first"`
	Installed bool   `json:"installed"`
}

var (
	// notInToolName are the characters Claude Code replaces in a server's name when it
	// names its tools.
	notInToolName = regexp.MustCompile(`[^A-Za-z0-9_-]`)
	uuid          = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
)

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

// toolsOf is the union of every stored inventory and every server or skill that was used.
func toolsOf(st *store.Store, steps []*Step, calls []*call, chats map[string]*chat) ([]*Tool, error) {
	rows, err := st.Inventories()
	if err != nil {
		return nil, err
	}
	at := map[[2]string]*Tool{}
	out := []*Tool{}
	get := func(k, name string, first int64) *Tool {
		t := at[[2]string{k, name}]
		if t == nil {
			t = &Tool{K: k, Name: name, Label: name, First: first}
			if k == "mcp" && uuid.MatchString(name) {
				t.Label = "Connector " + name[:8]
			}
			at[[2]string{k, name}] = t
			out = append(out, t)
		}
		t.First = min(t.First, first)
		return t
	}
	// installed says what one inventory holds, and by which scope.
	type item struct{ k, name, scope string }
	installed := func(inv inventory.Inventory) []item {
		var out []item
		for _, m := range inv.MCP {
			out = append(out, item{"mcp", notInToolName.ReplaceAllString(m.Name, "_"), m.Scope})
		}
		for _, s := range inv.Skills {
			out = append(out, item{"skill", s.Name, s.Scope})
		}
		return out
	}
	byID := map[int64]inventory.Inventory{}
	newest := map[string]inventory.Inventory{} // by folder
	var last inventory.Inventory
	for _, r := range rows {
		var p struct {
			inventory.Inventory
			SameAs int64 `json:"same_as"`
		}
		if json.Unmarshal([]byte(r.Payload), &p) != nil {
			continue
		}
		inv := p.Inventory
		if p.SameAs > 0 {
			inv = byID[p.SameAs]
		} else {
			byID[r.ID] = inv
			for _, x := range installed(inv) {
				t := get(x.k, x.name, ms(r.At))
				switch {
				case x.scope == "user":
					t.From, t.Project = "You", ""
				case t.From == "":
					t.From, t.Project = "Project", repoOf(inv.Cwd, nil)
				}
			}
		}
		newest[inv.Cwd], last = inv, inv
	}
	// A user's own tools are those of the newest inventory; a project's, those of the
	// newest one of its folder.
	mark := func(inv inventory.Inventory, scope string) {
		for _, x := range installed(inv) {
			if t := at[[2]string{x.k, x.name}]; t != nil && x.scope == scope {
				t.Installed = true
			}
		}
	}
	mark(last, "user")
	for _, inv := range newest {
		mark(inv, "project")
	}

	source := map[string]string{} // MCP server to the scope the agent reported
	for _, x := range calls {
		if x.Kind == "mcp_call" && x.MCPSource != "" {
			name, _, _ := strings.Cut(x.Target, "/")
			source[name] = x.MCPSource
		}
	}
	for _, s := range steps {
		if (s.K != "mcp" && s.K != "skill") || s.Tool == "" {
			continue
		}
		t := get(s.K, s.Tool, s.T)
		if t.From != "" {
			continue
		}
		switch src := source[s.Tool]; {
		case s.K == "mcp" && src == "user":
			t.From = "You"
		case s.K == "mcp" && (src == "project" || src == "local"):
			t.From = "Project"
			if c := chats[s.Chat]; c != nil {
				t.Project = c.Cwd
			}
		case s.K == "mcp" && src == "plugin", s.K == "skill" && strings.Contains(s.Tool, ":"):
			t.From = "Plugin"
		default:
			t.From = "Claude app"
		}
	}
	for _, t := range out {
		if t.K == "mcp" && strings.HasPrefix(t.Name, "plugin_") {
			t.From = "Plugin"
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].K != out[j].K {
			return out[i].K < out[j].K
		}
		return out[i].Name < out[j].Name
	})
	return out, nil
}

package summary

import (
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/Jose-Maria-Martins/Garret/internal/store"
)

func coworkIDs(sum DaySummary) map[string]bool {
	ids := map[string]bool{}
	for _, c := range sum.Cowork {
		ids[c.ID] = true
	}
	return ids
}

// SurfaceCount is the number of sessions on one surface: "code-tab", "cli", "cowork" or "".
type SurfaceCount struct {
	Surface  string `json:"surface"`
	Sessions int    `json:"sessions"`
}

// SubagentType is the runs of one subagent type.
type SubagentType struct {
	Type    string `json:"type"`
	Runs    int    `json:"runs"`
	Model   string `json:"model"`
	Seconds int64  `json:"seconds"` // the length of the finished runs, summed
	Last    string `json:"last"`
}

// MCPServer is the calls to one MCP server.
type MCPServer struct {
	Server string  `json:"server"`
	Calls  int     `json:"calls"`
	Last   string  `json:"last"`
	Tools  []Named `json:"tools"`
}

// AgentsView is the data of the Agents page.
type AgentsView struct {
	Surfaces  []SurfaceCount `json:"surfaces"`
	Subagents []SubagentType `json:"subagents"`
	MCP       []MCPServer    `json:"mcp"`
}

// Agents summarises what ran in the local days from..to (inclusive).
func Agents(st *store.Store, from, to time.Time) (AgentsView, error) {
	sum, err := rangeSummary(st, from, to, false)
	if err != nil {
		return AgentsView{}, err
	}
	v := AgentsView{Surfaces: []SurfaceCount{}, Subagents: []SubagentType{}, MCP: []MCPServer{}}
	cw := coworkIDs(sum)
	surfaces := map[string]int{}
	type sub struct {
		runs    int
		seconds int64
		last    string
		models  map[string]int
	}
	subs := map[string]*sub{}
	type srv struct {
		calls int
		last  string
		tools map[string]int
	}
	servers := map[string]*srv{}
	for _, s := range sum.Sessions {
		if cw[s.ID] || s.Agent == "cowork" {
			surfaces["cowork"]++
		} else {
			surfaces[s.Surface]++
		}
		for _, r := range s.Subagents {
			if r.Type == "" {
				continue
			}
			x := subs[r.Type]
			if x == nil {
				x = &sub{models: map[string]int{}}
				subs[r.Type] = x
			}
			x.runs++
			if r.Start > x.last {
				x.last = r.Start
			}
			if r.Model != "" {
				x.models[r.Model]++
			}
			if r.End != "" {
				a, e1 := time.Parse(store.TimeFormat, r.Start)
				b, e2 := time.Parse(store.TimeFormat, r.End)
				if e1 == nil && e2 == nil && b.After(a) {
					x.seconds += int64(b.Sub(a).Seconds())
				}
			}
		}
		for _, r := range s.Events {
			if r.Kind != "mcp_call" {
				continue
			}
			name, tool, _ := strings.Cut(r.Target, "/")
			x := servers[name]
			if x == nil {
				x = &srv{tools: map[string]int{}}
				servers[name] = x
			}
			x.calls++
			if r.TS > x.last {
				x.last = r.TS
			}
			if tool != "" {
				x.tools[tool]++
			}
		}
	}
	for k, n := range surfaces {
		v.Surfaces = append(v.Surfaces, SurfaceCount{Surface: k, Sessions: n})
	}
	sort.Slice(v.Surfaces, func(i, j int) bool {
		a, b := v.Surfaces[i], v.Surfaces[j]
		if a.Sessions != b.Sessions {
			return a.Sessions > b.Sessions
		}
		return a.Surface < b.Surface
	})
	for k, x := range subs {
		top := ""
		for m, n := range x.models {
			if top == "" || n > x.models[top] || (n == x.models[top] && m < top) {
				top = m
			}
		}
		v.Subagents = append(v.Subagents, SubagentType{Type: k, Runs: x.runs, Model: top, Seconds: x.seconds, Last: x.last})
	}
	sort.Slice(v.Subagents, func(i, j int) bool {
		a, b := v.Subagents[i], v.Subagents[j]
		if a.Runs != b.Runs {
			return a.Runs > b.Runs
		}
		return a.Type < b.Type
	})
	for k, x := range servers {
		v.MCP = append(v.MCP, MCPServer{Server: k, Calls: x.calls, Last: x.last, Tools: ranked(x.tools)})
	}
	sort.Slice(v.MCP, func(i, j int) bool {
		a, b := v.MCP[i], v.MCP[j]
		if a.Calls != b.Calls {
			return a.Calls > b.Calls
		}
		return a.Server < b.Server
	})
	return v, nil
}

// tempNames match the temporary files an atomic save writes before renaming:
// "name.tmp.<pid>.<hex>", and an extensionless random name such as "aqzRw9xYb".
var tempNames = regexp.MustCompile(`\.tmp\.\d+\.[0-9a-f]+$|^[A-Za-z0-9]*[a-z][A-Z][A-Za-z0-9]*$`)

// TempName says whether path's file name looks like an atomic-save temp file.
func TempName(path string) bool {
	name := path[strings.LastIndexAny(path, `/\`)+1:]
	return tempNames.MatchString(name)
}

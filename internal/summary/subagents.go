package summary

import (
	"sort"
	"strings"
	"time"

	"github.com/Jose-Maria-Martins/Garret/internal/store"
)

// Subagent is one subagent run started by the session's Agent tool.
type Subagent struct {
	Type        string `json:"type"`                  // "implementer", "web-fetch", ...
	Description string `json:"description,omitempty"` // the text after "type: " in the Agent call target
	Start       string `json:"start"`
	End         string `json:"end,omitempty"` // empty while running
	Running     bool   `json:"running"`
	Model       string `json:"model,omitempty"`
}

// backgroundWindow is how soon after an Agent call a typed SubagentStart must arrive
// for the run to count as the one the call started.
const backgroundWindow = 10 * time.Second

func isAgentTool(name string) bool { return name == "Agent" || name == "Task" }

// subagentsOf builds the subagent runs of one session from its rows, oldest first.
// Rows must be the session's rows before hideMatchedBefore, which drops the "before"
// rows this needs. Runs come back oldest first and never nil.
func subagentsOf(rows []store.Row) []Subagent {
	type call struct {
		typ, desc, target string
		start             time.Time
		startTS           string
		endTS             string // "" until an after or failed row arrives
	}
	type typed struct {
		typ     string
		start   time.Time
		startTS string
		stopTS  string
		claimed bool
	}
	var calls []*call
	var runs []*typed
	pendingCalls := map[string][]*call{} // by target
	pendingTyped := map[string][]*typed{}
	for _, r := range rows {
		if r.Kind != "subagent" {
			continue
		}
		t, err := time.Parse(store.TimeFormat, r.TS)
		if err != nil {
			continue
		}
		switch {
		case isAgentTool(r.ToolName):
			switch r.Phase {
			case "before":
				typ, desc, _ := strings.Cut(r.Target, ": ")
				c := &call{typ: typ, desc: desc, target: r.Target, start: t, startTS: r.TS}
				calls = append(calls, c)
				pendingCalls[r.Target] = append(pendingCalls[r.Target], c)
			case "after", "failed":
				if q := pendingCalls[r.Target]; len(q) > 0 {
					q[0].endTS = r.TS
					pendingCalls[r.Target] = q[1:]
				}
			}
		case r.ToolName == "":
			switch r.Phase {
			case "before":
				x := &typed{typ: r.Target, start: t, startTS: r.TS}
				runs = append(runs, x)
				pendingTyped[r.Target] = append(pendingTyped[r.Target], x)
			case "after":
				if q := pendingTyped[r.Target]; len(q) > 0 {
					q[0].stopTS = r.TS
					pendingTyped[r.Target] = q[1:]
				}
			}
		}
	}

	out := []Subagent{}
	for _, c := range calls {
		s := Subagent{Type: c.typ, Description: c.desc, Start: c.startTS, End: c.endTS}
		for _, x := range runs { // a background run ends at its own SubagentStop
			d := x.start.Sub(c.start)
			if !x.claimed && x.typ == c.typ && d <= backgroundWindow && d >= -backgroundWindow {
				x.claimed = true
				s.End = x.stopTS
				break
			}
		}
		s.Running = s.End == ""
		out = append(out, s)
	}
	for _, x := range runs {
		if !x.claimed {
			out = append(out, Subagent{Type: x.typ, Start: x.startTS, End: x.stopTS, Running: x.stopTS == ""})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Start < out[j].Start })
	return out
}

// topModel returns the model with the highest cost among rows whose agent name is
// agent, or "" if there is none. Ties go to the lower model name.
func topModel(rows []store.UsageRow, agent string) string {
	cost := map[string]float64{}
	for _, r := range rows {
		if r.AgentName == agent {
			cost[r.Model] += r.CostUSD
		}
	}
	best := ""
	for m, c := range cost {
		if best == "" || c > cost[best] || (c == cost[best] && m < best) {
			best = m
		}
	}
	return best
}

// surfaceOf says where a session ran, from the service name telemetry reported.
func surfaceOf(rows []store.UsageRow) string {
	for _, r := range rows {
		switch r.Service {
		case "claude-code-desktop":
			return "code-tab"
		case "claude-code":
			return "cli"
		}
	}
	return ""
}

// addMeta fills the session fields that come from hooks and telemetry.
func addMeta(s *Session, meta store.SessionMeta, usage []store.UsageRow) {
	s.Title = meta.Title
	s.Surface = surfaceOf(usage)
	// Telemetry first: a subagent's SessionStart can report the subagent's model under
	// the parent's session id, so the hook's model is only the fallback.
	s.Model = topModel(usage, "")
	if s.Model == "" {
		s.Model = meta.Model
	}
	for i := range s.Subagents {
		m := ""
		if s.Subagents[i].Type != "" {
			m = topModel(usage, s.Subagents[i].Type)
		}
		if m == "" {
			m = topModel(usage, "custom")
		}
		s.Subagents[i].Model = m
	}
}

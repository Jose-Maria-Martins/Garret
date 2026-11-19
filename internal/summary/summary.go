// Package summary builds the per-day summary shared by `garret today` and the dashboard API.
package summary

import (
	"sort"
	"time"

	"github.com/Jose-Maria-Martins/Garret/internal/store"
)

// Counts are the headline numbers. Tool calls are counted once, not once per phase.
type Counts struct {
	Sessions     int `json:"sessions"`
	Sites        int `json:"sites"`         // distinct domains fetched or named in shell commands
	FilesWritten int `json:"files_written"` // distinct files written
	Commands     int `json:"commands"`      // shell calls
	MCPCalls     int `json:"mcp_calls"`
}

// Named is a value with its count.
type Named struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

// Session is one agent session with its timeline, newest event first.
type Session struct {
	ID     string      `json:"id"`
	Cwd    string      `json:"cwd"`
	Agent  string      `json:"agent"`
	Start  string      `json:"start"`
	End    string      `json:"end"`
	Events []store.Row `json:"events"`
}

// DaySummary is everything shown for one day.
type DaySummary struct {
	Date         string    `json:"date"`
	Counts       Counts    `json:"counts"`
	Sessions     []Session `json:"sessions"` // newest first
	Domains      []Named   `json:"domains"`
	FilesWritten []Named   `json:"files_written"`
	Commands     []Named   `json:"commands"`
	MCP          []Named   `json:"mcp"`
}

// Day builds the summary for the local calendar day containing t.
func Day(st *store.Store, t time.Time) (DaySummary, error) {
	from := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
	to := from.AddDate(0, 0, 1)
	rows, err := st.EventsBetween(from, to)
	if err != nil {
		return DaySummary{}, err
	}
	return build(from.Format("2006-01-02"), rows), nil
}

func build(date string, rows []store.Row) DaySummary {
	sum := DaySummary{Date: date, Sessions: []Session{}, Domains: []Named{}, FilesWritten: []Named{}, Commands: []Named{}, MCP: []Named{}}
	rows = hideMatchedBefore(rows)

	domains, files, cmds, mcp := map[string]int{}, map[string]int{}, map[string]int{}, map[string]int{}
	bySession := map[string]*Session{}
	var order []string
	for _, r := range rows {
		s := bySession[r.SessionID]
		if s == nil {
			s = &Session{ID: r.SessionID, Cwd: r.Cwd, Agent: r.Agent, Start: r.TS}
			bySession[r.SessionID] = s
			order = append(order, r.SessionID)
		}
		if s.Cwd == "" {
			s.Cwd = r.Cwd
		}
		s.End = r.TS
		s.Events = append(s.Events, r)

		switch r.Kind {
		case "web_fetch":
			if r.Domain != "" {
				domains[r.Domain]++
			}
		case "file_write":
			if r.Target != "" {
				files[r.Target]++
			}
		case "shell":
			sum.Counts.Commands++
			if r.Domain != "" {
				domains[r.Domain]++
			}
			if r.Target != "" {
				cmds[r.Target]++
			}
		case "mcp_call":
			sum.Counts.MCPCalls++
			mcp[r.Target]++
		}
	}
	sum.Counts.Sessions = len(order)
	sum.Counts.Sites = len(domains)
	sum.Counts.FilesWritten = len(files)
	sum.Domains, sum.FilesWritten, sum.Commands, sum.MCP = ranked(domains), ranked(files), ranked(cmds), ranked(mcp)

	for _, id := range order {
		s := bySession[id]
		for i, j := 0, len(s.Events)-1; i < j; i, j = i+1, j-1 { // newest first
			s.Events[i], s.Events[j] = s.Events[j], s.Events[i]
		}
		sum.Sessions = append(sum.Sessions, *s)
	}
	sort.SliceStable(sum.Sessions, func(i, j int) bool { return sum.Sessions[i].End > sum.Sessions[j].End })
	return sum
}

// hideMatchedBefore drops a "before" row once an "after" or "failed" row for the
// same call exists. The events table has no tool_use_id, so a call is matched by
// session, kind, tool and target, pairing in time order. Rows must be oldest first.
func hideMatchedBefore(rows []store.Row) []store.Row {
	type key struct{ session, kind, tool, target string }
	pending := map[key][]int{}
	hide := map[int]bool{}
	for i, r := range rows {
		k := key{r.SessionID, r.Kind, r.ToolName, r.Target}
		switch r.Phase {
		case "before":
			pending[k] = append(pending[k], i)
		case "after", "failed":
			if q := pending[k]; len(q) > 0 {
				hide[q[0]] = true
				pending[k] = q[1:]
			}
		}
	}
	out := make([]store.Row, 0, len(rows))
	for i, r := range rows {
		if !hide[i] {
			out = append(out, r)
		}
	}
	return out
}

func ranked(m map[string]int) []Named {
	out := make([]Named, 0, len(m))
	for k, v := range m {
		out = append(out, Named{k, v})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return out[i].Name < out[j].Name
	})
	return out
}

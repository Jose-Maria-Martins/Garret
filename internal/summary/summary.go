// Package summary builds the per-day summary shared by `garret today` and the dashboard API.
package summary

import (
	"encoding/json"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/Jose-Maria-Martins/Garret/internal/store"
)

// Counts are the headline numbers. Tool calls are counted once, not once per phase.
type Counts struct {
	Sessions     int `json:"sessions"`
	Sites        int `json:"sites"`         // distinct domains fetched or named in shell commands
	FilesWritten int `json:"files_written"` // distinct files written
	FilesChanged int `json:"files_changed"` // distinct files changed by commands, not by an agent write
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
	// Inventory is what the agent had installed at session start (the stored payload).
	Inventory json.RawMessage `json:"inventory,omitempty"`
	// Usage is the model usage of the session, when Claude Code telemetry reported any.
	Usage     *Usage     `json:"usage,omitempty"`
	Title     string     `json:"title,omitempty"`   // from the session's hooks
	Surface   string     `json:"surface,omitempty"` // "code-tab", "cli" or "" (unknown)
	Model     string     `json:"model,omitempty"`   // main model
	Subagents []Subagent `json:"subagents"`         // oldest first, never null
}

// Cowork is one Cowork session seen on the day, with the folders it was last connected
// to and the file changes recorded in them under its id.
type Cowork struct {
	ID          string   `json:"id"`
	Start       string   `json:"start"`
	Folders     []string `json:"folders"`
	FileChanges int      `json:"file_changes"`
}

// Tally is a sum of model requests.
type Tally struct {
	CostUSD             float64 `json:"cost_usd"`
	Requests            int64   `json:"requests"`
	InputTokens         int64   `json:"input_tokens"` // excludes cache tokens
	OutputTokens        int64   `json:"output_tokens"`
	CacheReadTokens     int64   `json:"cache_read_tokens"`
	CacheCreationTokens int64   `json:"cache_creation_tokens"`
}

// ModelUsage is a Tally for one model.
type ModelUsage struct {
	Model string `json:"model"`
	Tally
}

// Usage is a Tally with its per-model breakdown, most expensive model first.
type Usage struct {
	Tally
	Models []ModelUsage `json:"models"`
}

func (t *Tally) add(u store.UsageRow) {
	t.CostUSD += u.CostUSD
	t.Requests += u.Requests
	t.InputTokens += u.InputTokens
	t.OutputTokens += u.OutputTokens
	t.CacheReadTokens += u.CacheReadTokens
	t.CacheCreationTokens += u.CacheCreationTokens
}

// usageOf sums rows into a Usage; models are ranked by cost, then name.
func usageOf(rows []store.UsageRow) *Usage {
	u := &Usage{Models: []ModelUsage{}}
	byModel := map[string]*ModelUsage{}
	for _, r := range rows {
		u.add(r)
		m := byModel[r.Model]
		if m == nil {
			m = &ModelUsage{Model: r.Model}
			byModel[r.Model] = m
		}
		m.add(r)
	}
	for _, m := range byModel {
		u.Models = append(u.Models, *m)
	}
	sort.Slice(u.Models, func(i, j int) bool {
		if u.Models[i].CostUSD != u.Models[j].CostUSD {
			return u.Models[i].CostUSD > u.Models[j].CostUSD
		}
		return u.Models[i].Model < u.Models[j].Model
	})
	return u
}

// DaySummary is everything shown for one day.
type DaySummary struct {
	Date         string    `json:"date"`
	Counts       Counts    `json:"counts"`
	Usage        *Usage    `json:"usage"`    // all model usage of the day; Requests is 0 when there is none
	Sessions     []Session `json:"sessions"` // newest first
	Domains      []Named   `json:"domains"`
	FilesWritten []Named   `json:"files_written"`
	FilesChanged []Named   `json:"files_changed"` // changed on disk with no matching agent write
	Commands     []Named   `json:"commands"`
	MCP          []Named   `json:"mcp"`
	Cowork       []Cowork  `json:"cowork"` // Cowork sessions seen on the day, oldest first
}

// Day builds the summary for the local calendar day containing t.
func Day(st *store.Store, t time.Time) (DaySummary, error) {
	return Range(st, t, t)
}

// Range builds the summary for the local calendar days from the one containing from to
// the one containing to, both inclusive. Date is the first day. A session that spans the
// edge of the range is cut at it; Sessions and Detail give whole sessions.
func Range(st *store.Store, from, to time.Time) (DaySummary, error) {
	return rangeSummary(st, from, to, false, true)
}

// dayStart is local midnight of the day containing t.
func dayStart(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
}

// rangeSummary builds a DaySummary over whole local days. With whole, a session that has
// events outside the range is read in full, so its start, end, cost and tools are the
// session's own. With inventory, each session carries what was installed at its start.
func rangeSummary(st *store.Store, from, to time.Time, whole, inventory bool) (DaySummary, error) {
	lo := dayStart(from)
	hi := dayStart(to).AddDate(0, 0, 1)
	rows, err := st.EventsBetween(lo, hi)
	if err != nil {
		return DaySummary{}, err
	}
	usage, err := st.UsageBetween(lo, hi)
	if err != nil {
		return DaySummary{}, err
	}
	metaFrom := lo
	if whole {
		// Sessions that began before the range or go on after it are read in full.
		spans, err := st.SessionSpans(lo, hi)
		if err != nil {
			return DaySummary{}, err
		}
		edge := map[string]bool{}
		loS, hiS := store.FormatTime(lo), store.FormatTime(hi)
		for id, sp := range spans {
			if sp.Start < loS || sp.End >= hiS {
				edge[id] = true
				if t, err := time.Parse(store.TimeFormat, sp.Start); err == nil && t.Before(metaFrom) {
					metaFrom = t.Add(-time.Minute)
				}
			}
		}
		if len(edge) > 0 {
			kept := rows[:0:0]
			for _, r := range rows {
				if !edge[r.SessionID] {
					kept = append(kept, r)
				}
			}
			keptUsage := usage[:0:0]
			for _, u := range usage {
				if !edge[u.SessionID] {
					keptUsage = append(keptUsage, u)
				}
			}
			for id := range edge {
				more, err := st.EventsForSession(id)
				if err != nil {
					return DaySummary{}, err
				}
				kept = append(kept, more...)
				us, err := st.UsageForSession(id)
				if err != nil {
					return DaySummary{}, err
				}
				keptUsage = append(keptUsage, us...)
			}
			sort.SliceStable(kept, func(i, j int) bool {
				if kept[i].TS != kept[j].TS {
					return kept[i].TS < kept[j].TS
				}
				return kept[i].ID < kept[j].ID
			})
			rows, usage = kept, keptUsage
		}
	}
	sum := build(lo.Format("2006-01-02"), rows)
	sum.Usage = usageOf(usage)
	bySession := map[string][]store.UsageRow{}
	for _, u := range usage {
		bySession[u.SessionID] = append(bySession[u.SessionID], u)
	}
	meta, err := st.SessionMeta(metaFrom, hi)
	if err != nil {
		return DaySummary{}, err
	}
	for i := range sum.Sessions {
		rs := bySession[sum.Sessions[i].ID]
		if len(rs) > 0 {
			sum.Sessions[i].Usage = usageOf(rs)
		}
		addMeta(&sum.Sessions[i], meta[sum.Sessions[i].ID], rs)
	}
	if !inventory {
		return sum, nil
	}
	for i := range sum.Sessions {
		inv, err := st.InventoryFor(sum.Sessions[i].ID)
		if err != nil {
			return DaySummary{}, err
		}
		if inv != "" {
			sum.Sessions[i].Inventory = json.RawMessage(inv)
		}
	}
	return sum, nil
}

func build(date string, rows []store.Row) DaySummary {
	sum := DaySummary{Date: date, Usage: usageOf(nil), Sessions: []Session{}, Domains: []Named{}, FilesWritten: []Named{}, FilesChanged: []Named{}, Commands: []Named{}, MCP: []Named{}, Cowork: []Cowork{}}
	rows, changed := dropMatchedChanges(rows)
	// Subagent runs need the "before" rows that hideMatchedBefore drops.
	subRows := map[string][]store.Row{}
	for _, r := range rows {
		if r.Kind == "subagent" {
			subRows[r.SessionID] = append(subRows[r.SessionID], r)
		}
	}
	rows = hideMatchedBefore(rows)

	domains, files, cmds, mcp := map[string]int{}, map[string]int{}, map[string]int{}, map[string]int{}
	bySession := map[string]*Session{}
	var order []string
	for _, r := range rows {
		s := bySession[r.SessionID]
		if s == nil {
			s = &Session{ID: r.SessionID, Cwd: r.Cwd, Agent: r.Agent, Start: r.TS, Subagents: subagentsOf(subRows[r.SessionID])}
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
	sum.Cowork = coworkOf(rows)
	sum.Counts.Sessions = len(order)
	sum.Counts.Sites = len(domains)
	sum.Counts.FilesWritten = len(files)
	sum.Counts.FilesChanged = len(changed)
	sum.Domains, sum.FilesWritten, sum.FilesChanged, sum.Commands, sum.MCP = ranked(domains), ranked(files), ranked(changed), ranked(cmds), ranked(mcp)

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

// matchWindow is how close in time an agent write and a disk change to the same
// path must be for the change to count as the agent's own write.
const matchWindow = 5 * time.Second

// caseInsensitive is true where file names compare without regard to case.
var caseInsensitive = runtime.GOOS == "windows"

func pathKey(p string) string {
	p = filepath.Clean(p)
	if caseInsensitive {
		p = strings.ToLower(p)
	}
	return p
}

// dropMatchedChanges removes file_change rows that match a claude-code file_write of
// the same path within matchWindow (they are the agent's own writes, already shown)
// and counts the rest per target (a rename counts as "old -> new"). A rename is
// matched by its new path.
func dropMatchedChanges(rows []store.Row) ([]store.Row, map[string]int) {
	writes := map[string][]time.Time{}
	for _, r := range rows {
		if r.Kind == "file_write" && r.Agent == "claude-code" {
			if t, err := time.Parse(store.TimeFormat, r.TS); err == nil {
				k := pathKey(r.Target)
				writes[k] = append(writes[k], t)
			}
		}
	}
	changed := map[string]int{}
	out := make([]store.Row, 0, len(rows))
	for _, r := range rows {
		if r.Kind != "file_change" {
			out = append(out, r)
			continue
		}
		path := r.Target
		if i := strings.LastIndex(path, " -> "); i >= 0 {
			path = path[i+len(" -> "):]
		}
		t, _ := time.Parse(store.TimeFormat, r.TS)
		matched := false
		for _, w := range writes[pathKey(path)] {
			if d := t.Sub(w); d <= matchWindow && d >= -matchWindow {
				matched = true
				break
			}
		}
		if !matched {
			changed[r.Target]++
			out = append(out, r)
		}
	}
	return out, changed
}

// coworkOf lists the Cowork sessions in rows (oldest first). A session whose folders
// changed has several cowork_session rows; the newest one gives the folders. File
// changes are counted by session id.
func coworkOf(rows []store.Row) []Cowork {
	out := []Cowork{}
	at := map[string]int{}
	for _, r := range rows {
		if r.Agent != "cowork" || r.Kind != "cowork_session" {
			continue
		}
		i, ok := at[r.SessionID]
		if !ok {
			i = len(out)
			at[r.SessionID] = i
			out = append(out, Cowork{ID: r.SessionID, Start: r.TS})
		}
		out[i].Folders = []string{}
		if r.Target != "" {
			out[i].Folders = strings.Split(r.Target, "; ")
		}
	}
	for _, r := range rows {
		if i, ok := at[r.SessionID]; ok && r.Kind == "file_change" {
			out[i].FileChanges++
		}
	}
	return out
}

// RangeLite is Range without the per-session inventory, which callers that only count
// events do not need.
func RangeLite(st *store.Store, from, to time.Time) (DaySummary, error) {
	return rangeSummary(st, from, to, false, false)
}

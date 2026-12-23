package summary

import (
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/Jose-Maria-Martins/Garret/internal/store"
)

// newWindow is how recent a first sighting must be for a site or file to count as new.
const newWindow = 7 * 24 * time.Hour

// maxModelDays is the most days /api/models draws bars for.
const maxModelDays = 90

var toolKinds = map[string]bool{
	"file_read": true, "file_write": true, "shell": true, "web_fetch": true,
	"web_search": true, "mcp_call": true, "subagent": true,
}

// isToolCall says whether a row is a tool call. A typed SubagentStart or SubagentStop
// row has no tool name and is the same run as its Agent call, so it is not counted.
func isToolCall(r store.Row) bool {
	return toolKinds[r.Kind] && !(r.Kind == "subagent" && r.ToolName == "")
}

// isFileRead says whether a row read a file. Glob and Grep targets are patterns.
func isFileRead(r store.Row) bool {
	return r.Kind == "file_read" && r.ToolName != "Glob" && r.ToolName != "Grep" && r.Target != ""
}

var assignment = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*=`)

// firstWord is the program a shell command runs: its first word without a path or a
// leading NAME=value.
func firstWord(cmd string) string {
	for _, w := range strings.Fields(cmd) {
		if assignment.MatchString(w) {
			continue
		}
		w = strings.ReplaceAll(w, `\`, "/")
		if i := strings.LastIndex(w, "/"); i >= 0 && i < len(w)-1 {
			w = w[i+1:]
		}
		return w
	}
	return ""
}

// Info is one session in the Sessions list.
type Info struct {
	ID        string         `json:"id"`
	Cwd       string         `json:"cwd"`
	Agent     string         `json:"agent"`
	Surface   string         `json:"surface"`
	Title     string         `json:"title"`
	Model     string         `json:"model"`
	Start     string         `json:"start"`
	End       string         `json:"end"`
	CostUSD   float64        `json:"cost_usd"`
	Requests  int64          `json:"requests"`
	Tools     int            `json:"tools"`
	Sites     int            `json:"sites"`
	Files     int            `json:"files"`
	Subagents int            `json:"subagents"`
	Cowork    bool           `json:"cowork"`
	Ended     bool           `json:"ended"` // the newest event is session_end
	Mix       map[string]int `json:"mix"`
}

func infoOf(s Session, cowork bool) Info {
	in := Info{ID: s.ID, Cwd: s.Cwd, Agent: s.Agent, Surface: s.Surface, Title: s.Title, Model: s.Model,
		Start: s.Start, End: s.End, Subagents: len(s.Subagents), Cowork: cowork || s.Agent == "cowork", Mix: map[string]int{}}
	if s.Usage != nil {
		in.CostUSD, in.Requests = s.Usage.CostUSD, s.Usage.Requests
	}
	in.Ended = len(s.Events) > 0 && s.Events[0].Kind == "session_end" // events are newest first
	domains, files := map[string]bool{}, map[string]bool{}
	for _, r := range s.Events {
		if isToolCall(r) {
			in.Tools++
			in.Mix[r.Kind]++
		}
		if r.Kind == "file_change" {
			in.Mix[r.Kind]++
			files[r.Target] = true
		}
		if (r.Kind == "web_fetch" || r.Kind == "shell") && r.Domain != "" {
			domains[r.Domain] = true
		}
		if isFileRead(r) || (r.Kind == "file_write" && r.Target != "") {
			files[r.Target] = true
		}
	}
	in.Sites, in.Files = len(domains), len(files)
	return in
}

func coworkIDs(sum DaySummary) map[string]bool {
	ids := map[string]bool{}
	for _, c := range sum.Cowork {
		ids[c.ID] = true
	}
	return ids
}

// Sessions lists the sessions that have an event in the local days from..to (inclusive),
// newest first. Each one is whole: its start, end and cost cover all its events, even
// those outside the range.
func Sessions(st *store.Store, from, to time.Time) ([]Info, error) {
	sum, err := rangeSummary(st, from, to, true, false)
	if err != nil {
		return nil, err
	}
	cw := coworkIDs(sum)
	out := make([]Info, 0, len(sum.Sessions))
	for _, s := range sum.Sessions {
		out = append(out, infoOf(s, cw[s.ID]))
	}
	return out, nil
}

// Prompt is one prompt of a session and the events that followed it, up to the next prompt.
type Prompt struct {
	TS     string      `json:"ts"`
	Text   string      `json:"text"`
	Events []store.Row `json:"events"`
}

// FileUse is how often a session read, wrote or changed one file.
type FileUse struct {
	Name    string `json:"name"`
	Reads   int    `json:"reads"`
	Writes  int    `json:"writes"`
	Changes int    `json:"changes"`
}

// Detail is one session over all time.
type Detail struct {
	Info
	Usage     *Usage     `json:"usage"`
	Subagents []Subagent `json:"subagents"`
	Prompts   []Prompt   `json:"prompts"`
	Files     []FileUse  `json:"files"`
	Sites     []Named    `json:"sites"`
	Commands  []Named    `json:"commands"`
	MCP       []Named    `json:"mcp"`
}

// SessionDetail reads one session. It returns nil when the id is unknown.
func SessionDetail(st *store.Store, id string) (*Detail, error) {
	rows, err := st.EventsForSession(id)
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	sum := build("", rows)
	if len(sum.Sessions) == 0 {
		return nil, nil
	}
	s := sum.Sessions[0]
	usage, err := st.UsageForSession(id)
	if err != nil {
		return nil, err
	}
	if len(usage) > 0 {
		s.Usage = usageOf(usage)
	}
	start, end := time.Time{}, time.Time{}
	start, _ = time.Parse(store.TimeFormat, s.Start)
	end, _ = time.Parse(store.TimeFormat, s.End)
	meta, err := st.SessionMeta(start.Add(-time.Minute), end.Add(time.Minute))
	if err != nil {
		return nil, err
	}
	addMeta(&s, meta[id], usage)

	d := &Detail{Info: infoOf(s, len(sum.Cowork) > 0), Usage: usageOf(usage), Subagents: s.Subagents, Prompts: []Prompt{}}
	domains, cmds, mcp := map[string]int{}, map[string]int{}, map[string]int{}
	files := map[string]*FileUse{}
	use := func(name string) *FileUse {
		f := files[name]
		if f == nil {
			f = &FileUse{Name: name}
			files[name] = f
		}
		return f
	}
	var cur *Prompt
	for i := len(s.Events) - 1; i >= 0; i-- { // oldest first
		r := s.Events[i]
		switch {
		case r.Kind == "prompt":
			d.Prompts = append(d.Prompts, Prompt{TS: r.TS, Text: r.Target, Events: []store.Row{}})
			cur = &d.Prompts[len(d.Prompts)-1]
			continue
		case isToolCall(r) || r.Kind == "file_change" || r.Kind == "cowork_session":
			if cur == nil {
				d.Prompts = append(d.Prompts, Prompt{Events: []store.Row{}})
				cur = &d.Prompts[len(d.Prompts)-1]
			}
			cur.Events = append(cur.Events, r)
		}
		switch {
		case isFileRead(r):
			use(r.Target).Reads++
		case r.Kind == "file_write" && r.Target != "":
			use(r.Target).Writes++
		case r.Kind == "file_change" && r.Target != "":
			use(r.Target).Changes++
		case r.Kind == "web_fetch" && r.Domain != "":
			domains[r.Domain]++
		case r.Kind == "shell":
			if r.Domain != "" {
				domains[r.Domain]++
			}
			if r.Target != "" {
				cmds[r.Target]++
			}
		case r.Kind == "mcp_call":
			mcp[r.Target]++
		}
	}
	d.Files = make([]FileUse, 0, len(files))
	for _, f := range files {
		d.Files = append(d.Files, *f)
	}
	sort.Slice(d.Files, func(i, j int) bool {
		a, b := d.Files[i], d.Files[j]
		if x, y := a.Reads+a.Writes+a.Changes, b.Reads+b.Writes+b.Changes; x != y {
			return x > y
		}
		return a.Name < b.Name
	})
	d.Sites, d.Commands, d.MCP = ranked(domains), ranked(cmds), ranked(mcp)
	return d, nil
}

// DayUsage is the model usage of one local day.
type DayUsage struct {
	Date   string       `json:"date"`
	Models []ModelUsage `json:"models"`
}

// AgentModel is the usage of one model by one agent; an empty AgentName is the main loop.
type AgentModel struct {
	AgentName string `json:"agent_name"`
	Model     string `json:"model"`
	Tally
}

// ModelsView is the data of the Models page.
type ModelsView struct {
	Total   *Usage       `json:"total"`
	Days    []DayUsage   `json:"days"`
	ByAgent []AgentModel `json:"by_agent"`
}

// Models sums model usage over the local days from..to (inclusive). Days lists every day
// of the range, empty ones too, but at most the last 90.
func Models(st *store.Store, from, to time.Time) (ModelsView, error) {
	lo, hi := dayStart(from), dayStart(to).AddDate(0, 0, 1)
	rows, err := st.UsageBetween(lo, hi)
	if err != nil {
		return ModelsView{}, err
	}
	v := ModelsView{Total: usageOf(rows), Days: []DayUsage{}, ByAgent: []AgentModel{}}
	type key struct{ agent, model string }
	by := map[key]*AgentModel{}
	for _, r := range rows {
		k := key{r.AgentName, r.Model}
		m := by[k]
		if m == nil {
			m = &AgentModel{AgentName: r.AgentName, Model: r.Model}
			by[k] = m
		}
		m.add(r)
	}
	for _, m := range by {
		v.ByAgent = append(v.ByAgent, *m)
	}
	sort.Slice(v.ByAgent, func(i, j int) bool {
		a, b := v.ByAgent[i], v.ByAgent[j]
		if a.CostUSD != b.CostUSD {
			return a.CostUSD > b.CostUSD
		}
		if a.Model != b.Model {
			return a.Model < b.Model
		}
		return a.AgentName < b.AgentName
	})
	first := lo
	if last := hi.AddDate(0, 0, -maxModelDays); first.Before(last) {
		first = last
	}
	for day := first; day.Before(hi); day = day.AddDate(0, 0, 1) {
		us, err := st.UsageBetween(day, day.AddDate(0, 0, 1))
		if err != nil {
			return ModelsView{}, err
		}
		v.Days = append(v.Days, DayUsage{Date: day.Format("2006-01-02"), Models: usageOf(us).Models})
	}
	return v, nil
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
	sum, err := rangeSummary(st, from, to, false, false)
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

// Site is one domain agents fetched pages from in the range.
type Site struct {
	Domain   string `json:"domain"`
	Visits   int    `json:"visits"`
	Searches int    `json:"searches"` // searches whose query names the domain
	Sessions int    `json:"sessions"`
	First    string `json:"first"` // within the range
	Last     string `json:"last"`
	New      bool   `json:"new"` // first seen ever in the last 7 days
}

// Search is one web search query.
type Search struct {
	Query string `json:"query"`
	Count int    `json:"count"`
	Last  string `json:"last"`
}

// SitesView is the data of the Sites page.
type SitesView struct {
	Sites    []Site   `json:"sites"`
	Searches []Search `json:"searches"`
}

// span tracks the first and last time something was seen and the sessions that saw it.
type span struct {
	n        int
	first    string
	last     string
	sessions map[string]bool
}

func (p *span) see(session, ts string) {
	p.n++
	if p.first == "" || ts < p.first {
		p.first = ts
	}
	if ts > p.last {
		p.last = ts
	}
	if p.sessions == nil {
		p.sessions = map[string]bool{}
	}
	p.sessions[session] = true
}

func isNew(first string, now time.Time) bool {
	t, err := time.Parse(store.TimeFormat, first)
	return err == nil && now.Sub(t) <= newWindow
}

// Sites lists the domains fetched, and the searches run, in the local days from..to
// (inclusive). now decides which sites are new this week.
func Sites(st *store.Store, from, to, now time.Time) (SitesView, error) {
	sum, err := rangeSummary(st, from, to, false, false)
	if err != nil {
		return SitesView{}, err
	}
	ever, err := st.FirstSeenDomains()
	if err != nil {
		return SitesView{}, err
	}
	domains := map[string]*span{}
	queries := map[string]*span{}
	for _, s := range sum.Sessions {
		for _, r := range s.Events {
			switch {
			case (r.Kind == "web_fetch" || r.Kind == "shell") && r.Domain != "":
				p := domains[r.Domain]
				if p == nil {
					p = &span{}
					domains[r.Domain] = p
				}
				p.see(s.ID, r.TS)
			case r.Kind == "web_search" && r.Target != "":
				p := queries[r.Target]
				if p == nil {
					p = &span{}
					queries[r.Target] = p
				}
				p.see(s.ID, r.TS)
			}
		}
	}
	v := SitesView{Sites: []Site{}, Searches: []Search{}}
	for d, p := range domains {
		site := Site{Domain: d, Visits: p.n, Sessions: len(p.sessions), First: p.first, Last: p.last, New: isNew(ever[d], now)}
		low := strings.ToLower(d)
		for q, qp := range queries {
			if strings.Contains(strings.ToLower(q), low) {
				site.Searches += qp.n
			}
		}
		v.Sites = append(v.Sites, site)
	}
	sort.Slice(v.Sites, func(i, j int) bool {
		a, b := v.Sites[i], v.Sites[j]
		if a.Visits != b.Visits {
			return a.Visits > b.Visits
		}
		return a.Domain < b.Domain
	})
	for q, p := range queries {
		v.Searches = append(v.Searches, Search{Query: q, Count: p.n, Last: p.last})
	}
	sort.Slice(v.Searches, func(i, j int) bool {
		a, b := v.Searches[i], v.Searches[j]
		if a.Count != b.Count {
			return a.Count > b.Count
		}
		return a.Query < b.Query
	})
	return v, nil
}

// File is one file agents read, wrote or changed in the range.
type File struct {
	Path     string `json:"path"`
	Reads    int    `json:"reads"`
	Writes   int    `json:"writes"`
	Changes  int    `json:"changes"` // changes by commands, with no matching agent write
	Sessions int    `json:"sessions"`
	First    string `json:"first"`
	Last     string `json:"last"`
	New      bool   `json:"new"`
}

// FilesView is the data of the Files page.
type FilesView struct {
	Files    []File  `json:"files"`
	Commands []Named `json:"commands"` // the program of each shell command, and how often
}

// Files lists the files touched, and the programs run by shell commands, in the local days
// from..to (inclusive). now decides which files are new this week.
// tempNames match the temporary files an atomic save writes before renaming:
// "name.tmp.<pid>.<hex>", and an extensionless random name such as "aqzRw9xYb".
var tempNames = regexp.MustCompile(`\.tmp\.\d+\.[0-9a-f]+$|^[A-Za-z0-9]*[a-z][A-Z][A-Za-z0-9]*$`)

// tempName says whether path's file name looks like an atomic-save temp file.
func tempName(path string) bool {
	name := path[strings.LastIndexAny(path, `/\`)+1:]
	return tempNames.MatchString(name)
}

func Files(st *store.Store, from, to, now time.Time) (FilesView, error) {
	sum, err := rangeSummary(st, from, to, false, false)
	if err != nil {
		return FilesView{}, err
	}
	ever, err := st.FirstSeenFiles()
	if err != nil {
		return FilesView{}, err
	}
	type use struct {
		span
		reads, writes, changes int
	}
	files := map[string]*use{}
	cmds := map[string]int{}
	for _, s := range sum.Sessions {
		for _, r := range s.Events {
			var f *use
			get := func() *use {
				f = files[r.Target]
				if f == nil {
					f = &use{}
					files[r.Target] = f
				}
				f.see(s.ID, r.TS)
				return f
			}
			switch {
			case isFileRead(r):
				get().reads++
			case r.Kind == "file_write" && r.Target != "":
				get().writes++
			case r.Kind == "file_change" && r.Target != "":
				get().changes++
			case r.Kind == "shell":
				if w := firstWord(r.Target); w != "" {
					cmds[w]++
				}
			}
		}
	}
	v := FilesView{Files: []File{}, Commands: ranked(cmds)}
	for path, f := range files {
		if f.reads == 0 && f.writes == 0 && tempName(path) {
			continue
		}
		v.Files = append(v.Files, File{Path: path, Reads: f.reads, Writes: f.writes, Changes: f.changes,
			Sessions: len(f.sessions), First: f.first, Last: f.last, New: isNew(ever[path], now)})
	}
	sort.Slice(v.Files, func(i, j int) bool {
		a, b := v.Files[i], v.Files[j]
		if x, y := a.Reads+a.Writes+a.Changes, b.Reads+b.Writes+b.Changes; x != y {
			return x > y
		}
		return a.Path < b.Path
	})
	return v, nil
}

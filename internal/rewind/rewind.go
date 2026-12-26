// Package rewind builds Agents Wrapped: the numbers of one ISO week of agent activity,
// for `garret rewind` and GET /api/rewind. It reads the database and writes nothing.
package rewind

import (
	"math"
	"sort"
	"strings"
	"time"

	"github.com/Jose-Maria-Martins/Garret/internal/store"
	"github.com/Jose-Maria-Martins/Garret/internal/summary"
)

// gap is the longest pause between two events that still counts as active time.
const gap = 5 * time.Minute

// Wrapped is the week, as sent to the page. Every list is non-nil.
type Wrapped struct {
	Week      string     `json:"week"`
	From      string     `json:"from"`
	To        string     `json:"to"`
	Prev      string     `json:"prev"`
	Next      string     `json:"next"`
	Partial   bool       `json:"partial"`
	Sessions  int        `json:"sessions"`
	Surfaces  []Surface  `json:"surfaces"`
	Prompts   int        `json:"prompts"`
	Moves     int        `json:"moves"`
	PerPrompt float64    `json:"per_prompt"`
	ActiveMS  int64      `json:"active_ms"`
	Genres    []Genre    `json:"genres"`
	Sites     Sites      `json:"sites"`
	Projects  []Project  `json:"projects"`
	Languages []Language `json:"languages"`
	Commands  []Command  `json:"commands"`
	MCP       []MCP      `json:"mcp"`
	Skills    []Skill    `json:"skills"`
	Subagents Subagents  `json:"subagents"`
	Usage     *Usage     `json:"usage"`
	Behind    Behind     `json:"behind"`
	Hours     []int      `json:"hours"`
	Days      []Day      `json:"days"`

	BusiestHour int    `json:"busiest_hour"`
	BusiestDay  string `json:"busiest_day"`
	NightPct    int    `json:"night_pct"`

	Longest     Longest     `json:"longest"`
	VsLastWeek  *Versus     `json:"vs_last_week"`
	Personality Personality `json:"personality"`
	Cards       []string    `json:"cards"`

	Facts   *Facts    `json:"facts"`
	Before  *Wrapped  `json:"before"`  // the week before, nil unless it is a full one
	Earlier []Earlier `json:"earlier"` // every full week before, oldest first

	activeSessions int            // sessions that made at least one move
	projects       map[string]int // moves per project folder, before the top 6 cut
}

// Surface is the sessions on one surface.
type Surface struct {
	Name     string `json:"name"`
	Sessions int    `json:"sessions"`
}

// Genre is the moves of one kind.
type Genre struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
	Pct   int    `json:"pct"`
}

// Site is a domain that was fetched. Public is true for well-known sites that are safe to show.
type Site struct {
	Domain string `json:"domain"`
	Visits int    `json:"visits"`
	Public bool   `json:"public"`
}

// Sites is the top sites, the number of the rest, and all visits.
type Sites struct {
	Top         []Site `json:"top"`
	Other       int    `json:"other"`
	TotalVisits int    `json:"total_visits"`
}

// Conversation is one session of a project.
type Conversation struct {
	Title    string `json:"title"`
	ActiveMS int64  `json:"active_ms"`
	Moves    int    `json:"moves"`
}

// Project is the work of the chats started in one folder.
type Project struct {
	Folder        string         `json:"folder"`
	Chat          bool           `json:"chat"` // started without a folder: Folder is the chat's title
	Moves         int            `json:"moves"`
	LastMoves     *int           `json:"last_moves"` // the week before; nil when that week has no moves
	Sessions      int            `json:"sessions"`
	ActiveMS      int64          `json:"active_ms"`
	Conversations []Conversation `json:"conversations"`
	History       []int          `json:"history"` // moves in each full week before, then this one

	path, key string
}

// Language is the files written in one language.
type Language struct {
	Name  string `json:"name"`
	Files int    `json:"files"`
	Pct   int    `json:"pct"`
}

// Command is how often a shell program ran.
type Command struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

// MCP is the calls to one MCP server.
type MCP struct {
	Name  string `json:"name"`
	Calls int    `json:"calls"`
}

// Skill is the uses of one skill.
type Skill struct {
	Name string `json:"name"`
	Uses int    `json:"uses"`
}

// SubagentType is the runs of one subagent type.
type SubagentType struct {
	Type  string `json:"type"`
	Runs  int    `json:"runs"`
	Model string `json:"model"`
}

// Subagents is the subagent runs of the week.
type Subagents struct {
	Runs  int            `json:"runs"`
	Types []SubagentType `json:"types"`
}

// ModelCost is the cost of one model.
type ModelCost struct {
	Model   string  `json:"model"`
	CostUSD float64 `json:"cost_usd"`
}

// Usage is the model usage at API prices. It is nil when there is no telemetry.
type Usage struct {
	CostUSD     float64     `json:"cost_usd"`
	Tokens      int64       `json:"tokens"`
	CacheHitPct int         `json:"cache_hit_pct"`
	Models      []ModelCost `json:"models"`
}

// Behind is the numbers behind the scenes.
type Behind struct {
	FilesWritten int `json:"files_written"`
	Lines        int `json:"lines"`
	Screenshots  int `json:"screenshots"`
	Failed       int `json:"failed"`
}

// Day is the moves of one day.
type Day struct {
	Date  string `json:"date"`
	Moves int    `json:"moves"`
}

// Longest is the session with the most active time.
type Longest struct {
	Folder   string `json:"folder"`
	Title    string `json:"title"`
	ActiveMS int64  `json:"active_ms"`
}

// Versus is this week against last week, as [this, last]. CostUSD is nil unless both
// weeks have usage.
type Versus struct {
	Sessions [2]int      `json:"sessions"`
	Prompts  [2]int      `json:"prompts"`
	Moves    [2]int      `json:"moves"`
	ActiveMS [2]int64    `json:"active_ms"`
	NightPct [2]int      `json:"night_pct"`
	CostUSD  *[2]float64 `json:"cost_usd"`
	LastDays []int       `json:"last_days"` // moves on each day of last week, Monday first
}

// Week builds Agents Wrapped for an ISO week such as "2026-W48"; "" is the week that
// contains now. The week runs from Monday 00:00 local time to the next Monday.
func Week(st *store.Store, week string, now time.Time) (*Wrapped, error) {
	var mon time.Time
	if week == "" {
		mon = mondayOf(now)
	} else {
		var err error
		if mon, err = weekStart(week); err != nil {
			return nil, err
		}
	}
	next := mon.AddDate(0, 0, 7)
	first, err := st.FirstEvent()
	if err != nil {
		return nil, err
	}
	cacheMu.Lock()
	defer cacheMu.Unlock()
	r, err := newReader(st, now)
	if err != nil {
		return nil, err
	}
	w, err := r.story(mon, first)
	if err != nil {
		return nil, err
	}
	if !first.IsZero() && first.Before(mon) {
		w.Prev = weekName(mon.AddDate(0, 0, -7))
	}
	if !now.Before(next) {
		w.Next = weekName(next)
	}
	return w, nil
}

// load reads one week from the database: everything that depends on that week alone.
func load(st *store.Store, mon time.Time, folders map[string]string) (*Wrapped, error) {
	next := mon.AddDate(0, 0, 7)
	sum, err := summary.RangeLite(st, mon, next.AddDate(0, 0, -1))
	if err != nil {
		return nil, err
	}
	pc, err := st.PayloadCountsBetween(mon, next)
	if err != nil {
		return nil, err
	}
	agents, err := st.AgentIDsBetween(mon, next)
	if err != nil {
		return nil, err
	}
	costs, err := st.RequestCostsBetween(mon, next)
	if err != nil {
		return nil, err
	}
	w := build(sum, pc, mon, folders)
	w.Week = weekName(mon)
	w.Personality = personalityOf(w)
	w.Facts = factsOf(w, sum, agents, costs, mon)
	return w, nil
}

// sessionInfo is one session with its moves, active time and prompts.
type sessionInfo struct {
	s        summary.Session
	moves    int
	activeMS int64
	prompts  int
}

func activeOf(times []time.Time) int64 {
	sort.Slice(times, func(i, j int) bool { return times[i].Before(times[j]) })
	var ms int64
	for i := 1; i < len(times); i++ {
		if d := times[i].Sub(times[i-1]); d <= gap {
			ms += d.Milliseconds()
		}
	}
	return ms
}

func parseTS(ts string) (time.Time, bool) {
	t, err := time.Parse(store.TimeFormat, ts)
	return t, err == nil
}

// counts says whether a session is counted: it has an id and did something an agent
// does (a move or a prompt), or it is a Cowork session.
func (si sessionInfo) counts(cowork bool) bool {
	return si.s.ID != "" && (si.moves > 0 || si.prompts > 0 || cowork)
}

func pct(n, total int) int {
	if total <= 0 {
		return 0
	}
	return int(math.Round(float64(n) * 100 / float64(total)))
}

func surfaceName(s summary.Session, cowork bool) string {
	switch {
	case cowork || s.Agent == "cowork":
		return "Cowork"
	case s.Surface == "code-tab":
		return "Code tab"
	case s.Surface == "cli":
		return "CLI"
	}
	return "Claude Code without telemetry"
}

func coworkSet(sum summary.DaySummary) map[string]bool {
	m := map[string]bool{}
	for _, c := range sum.Cowork {
		m[c.ID] = true
	}
	return m
}

// build derives the numbers of the week from the summary, the payload counts and the
// project folder of each session. Personality, facts and cards are left to the caller.
func build(sum summary.DaySummary, pc store.PayloadCounts, mon time.Time, folders map[string]string) *Wrapped {
	w := &Wrapped{
		From: mon.Format("2006-01-02"), To: mon.AddDate(0, 0, 6).Format("2006-01-02"),
		Surfaces: []Surface{}, Genres: []Genre{}, Sites: Sites{Top: []Site{}}, Projects: []Project{},
		Languages: []Language{}, Commands: []Command{}, MCP: []MCP{}, Skills: []Skill{},
		Subagents: Subagents{Types: []SubagentType{}}, Hours: make([]int, 24), Days: make([]Day, 7),
		Cards: []string{},
	}
	for i := range w.Days {
		w.Days[i].Date = mon.AddDate(0, 0, i).Format("2006-01-02")
	}
	dayAt := map[string]int{}
	for i, d := range w.Days {
		dayAt[d.Date] = i
	}
	cw := coworkSet(sum)

	genres, domains, mcp, cmds := counter{}, counter{}, counter{}, counter{}
	files := map[string]bool{}
	var allTimes []time.Time
	infos := make([]sessionInfo, 0, len(sum.Sessions))
	night := 0
	for _, s := range sum.Sessions {
		si := sessionInfo{s: s}
		var times []time.Time
		for _, e := range s.Events {
			if t, ok := parseTS(e.TS); ok && s.ID != "" {
				times = append(times, t)
			}
			if e.Kind == "prompt" {
				w.Prompts++
				si.prompts++
			}
			if !isMove(e) {
				continue
			}
			si.moves++
			w.Moves++
			if e.OK != nil && !*e.OK {
				w.Behind.Failed++
			}
			genres[genreOf(e)]++
			if t, ok := parseTS(e.TS); ok {
				lt := t.In(time.Local)
				w.Hours[lt.Hour()]++
				if i, ok := dayAt[lt.Format("2006-01-02")]; ok {
					w.Days[i].Moves++
				}
				if h := lt.Hour(); h >= 22 || h < 6 {
					night++
				}
			}
			switch e.Kind {
			case "web_fetch":
				if e.Domain != "" && !isLocalHost(e.Domain) {
					domains[strings.ToLower(e.Domain)]++
				}
			case "mcp_call":
				if g := mcpServer(e.Target); g != "" && !strings.HasPrefix(g, "ccd_") {
					mcp[g]++
				}
			case "shell":
				for _, c := range commandWords(e.Target) {
					cmds[c]++
				}
			case "file_write":
				if e.Phase == "after" && e.Target != "" {
					files[e.Target] = true
				}
			}
		}
		si.activeMS = activeOf(times)
		allTimes = append(allTimes, times...)
		infos = append(infos, si)
	}
	w.ActiveMS = activeOf(allTimes)
	w.Behind.FilesWritten = len(files)
	w.Behind.Lines = pc.Lines
	w.Behind.Screenshots = pc.Screenshots
	if w.Moves > 0 {
		w.NightPct = pct(night, w.Moves)
		if w.Prompts > 0 {
			w.PerPrompt = math.Round(float64(w.Moves)/float64(w.Prompts)*10) / 10
		}
		best := -1
		for h, n := range w.Hours {
			if n > best {
				best, w.BusiestHour = n, h
			}
		}
		bestDay := 0
		for _, d := range w.Days {
			if d.Moves > bestDay {
				bestDay, w.BusiestDay = d.Moves, d.Date
			}
		}
	}

	for _, e := range genres.top(0) {
		w.Genres = append(w.Genres, Genre{Name: e.name, Count: e.n, Pct: pct(e.n, w.Moves)})
	}

	totalVisits := 0
	for _, e := range domains.top(0) {
		totalVisits += e.n
	}
	w.Sites.TotalVisits = totalVisits
	for _, e := range domains.top(5) {
		w.Sites.Top = append(w.Sites.Top, Site{Domain: e.name, Visits: e.n, Public: isPublic(e.name)})
	}
	if n := len(domains) - len(w.Sites.Top); n > 0 {
		w.Sites.Other = n
	}

	langs := counter{}
	for f := range files {
		if l := languageOf(f); l != "" {
			langs[l]++
		}
	}
	langTotal := 0
	for _, n := range langs {
		langTotal += n
	}
	for _, e := range langs.top(6) {
		w.Languages = append(w.Languages, Language{Name: e.name, Files: e.n, Pct: pct(e.n, langTotal)})
	}

	for _, e := range cmds.top(5) {
		w.Commands = append(w.Commands, Command{Name: e.name, Count: e.n})
	}
	for _, e := range mcp.top(5) {
		w.MCP = append(w.MCP, MCP{Name: e.name, Calls: e.n})
	}
	for _, e := range counter(pc.Skills).top(0) {
		w.Skills = append(w.Skills, Skill{Name: e.name, Uses: e.n})
	}

	// Sessions, surfaces, projects, the longest session.
	surfaces := counter{}
	projs := map[string]*Project{}
	var longest *Project
	for _, si := range infos {
		if !si.counts(cw[si.s.ID]) {
			continue
		}
		w.Sessions++
		surfaces[surfaceName(si.s, cw[si.s.ID])]++
		if si.moves == 0 {
			continue
		}
		w.activeSessions++
		folder := folders[si.s.ID]
		key := folderKey(folder)
		p := projs[key]
		if p == nil && key != "" {
			p = &Project{Folder: baseName(folder), Conversations: []Conversation{}, path: folder, key: key}
			if isWorkspace(folder) {
				p.Chat, p.Folder = true, si.s.Title
				if p.Folder == "" {
					p.Folder = "Untitled chat"
				}
			}
			projs[key] = p
		}
		if si.activeMS > w.Longest.ActiveMS {
			w.Longest = Longest{Title: si.s.Title, ActiveMS: si.activeMS}
			longest = p
		}
		if p == nil {
			continue
		}
		p.Sessions++
		p.Moves += si.moves
		p.ActiveMS += si.activeMS
		p.Conversations = append(p.Conversations, Conversation{Title: si.s.Title, ActiveMS: si.activeMS, Moves: si.moves})
	}
	// Two folders with the same name are told apart by the folder they are in.
	same := counter{}
	for _, p := range projs {
		same[strings.ToLower(p.Folder)]++
	}
	for _, p := range projs {
		if !p.Chat && same[strings.ToLower(p.Folder)] > 1 {
			p.Folder = baseName(strings.TrimSuffix(strings.TrimRight(p.path, `/\`), p.Folder)) + "/" + p.Folder
		}
	}
	if longest != nil {
		w.Longest.Folder = longest.Folder
	}
	for _, e := range surfaces.top(0) {
		w.Surfaces = append(w.Surfaces, Surface{Name: e.name, Sessions: e.n})
	}
	w.projects = map[string]int{}
	for _, p := range projs {
		w.projects[p.key] = p.Moves
		sort.SliceStable(p.Conversations, func(i, j int) bool {
			a, b := p.Conversations[i], p.Conversations[j]
			if a.ActiveMS != b.ActiveMS {
				return a.ActiveMS > b.ActiveMS
			}
			return a.Moves > b.Moves
		})
		p.Conversations = p.Conversations[:min(len(p.Conversations), 6)]
		w.Projects = append(w.Projects, *p)
	}
	sort.Slice(w.Projects, func(i, j int) bool {
		a, b := w.Projects[i], w.Projects[j]
		if a.Moves != b.Moves {
			return a.Moves > b.Moves
		}
		return a.key < b.key
	})
	w.Projects = w.Projects[:min(len(w.Projects), 6)]

	// Subagents.
	type sub struct {
		runs   int
		models counter
	}
	subs := map[string]*sub{}
	for _, s := range sum.Sessions {
		for _, r := range s.Subagents {
			if r.Type == "" {
				continue
			}
			x := subs[r.Type]
			if x == nil {
				x = &sub{models: counter{}}
				subs[r.Type] = x
			}
			x.runs++
			w.Subagents.Runs++
			if r.Model != "" {
				x.models[r.Model]++
			}
		}
	}
	runs := counter{}
	for t, x := range subs {
		runs[t] = x.runs
	}
	for _, e := range runs.top(6) {
		model := ""
		if m := subs[e.name].models.top(1); len(m) > 0 {
			model = m[0].name
		}
		w.Subagents.Types = append(w.Subagents.Types, SubagentType{Type: e.name, Runs: e.n, Model: model})
	}

	w.Usage = usageOf(sum.Usage)
	return w
}

func usageOf(u *summary.Usage) *Usage {
	if u == nil || u.Requests == 0 {
		return nil
	}
	out := &Usage{CostUSD: u.CostUSD, Models: []ModelCost{}}
	out.Tokens = u.InputTokens + u.OutputTokens + u.CacheReadTokens + u.CacheCreationTokens
	out.CacheHitPct = pct(int(u.CacheReadTokens), int(u.InputTokens+u.CacheReadTokens+u.CacheCreationTokens))
	for _, m := range u.Models {
		out.Models = append(out.Models, ModelCost{Model: m.Model, CostUSD: m.CostUSD})
	}
	return out
}

// versus compares the week with the one before, and fills in LastMoves of its projects.
// It is nil when last week had no moves.
func versus(w, last *Wrapped) *Versus {
	if last.Moves == 0 {
		return nil
	}
	for i := range w.Projects {
		n := last.projects[w.Projects[i].key]
		w.Projects[i].LastMoves = &n
	}
	v := &Versus{
		Sessions: [2]int{w.Sessions, last.Sessions}, Prompts: [2]int{w.Prompts, last.Prompts}, Moves: [2]int{w.Moves, last.Moves},
		ActiveMS: [2]int64{w.ActiveMS, last.ActiveMS}, NightPct: [2]int{w.NightPct, last.NightPct},
	}
	for _, d := range last.Days {
		v.LastDays = append(v.LastDays, d.Moves)
	}
	if w.Usage != nil && last.Usage != nil {
		v.CostUSD = &[2]float64{w.Usage.CostUSD, last.Usage.CostUSD}
	}
	return v
}

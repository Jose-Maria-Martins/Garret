// Package record builds what the dashboard pages show from the stored events: chats,
// subagent runs, messages, tool calls, model requests and the things worth a look. It
// only reads, and knows nothing about HTTP.
package record

import (
	"cmp"
	"errors"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/Jose-Maria-Martins/Garret/internal/cowork"
	"github.com/Jose-Maria-Martins/Garret/internal/look"
	"github.com/Jose-Maria-Martins/Garret/internal/store"
	"github.com/Jose-Maria-Martins/Garret/internal/summary"
)

const (
	// runningWindow is how recent the last event of an open chat must be for it to run.
	runningWindow = 10 * time.Minute
	// startWindow is how soon after an Agent call with no agent id a SubagentStart must
	// arrive to be the run that call started.
	startWindow = 10 * time.Second
	// commandChars is how much of a command the pages get.
	commandChars = 300
)

const claudeCode = "claude-code"

// App is the reply of GET /api/app. All times are epoch milliseconds and no list is nil.
type App struct {
	Now     int64        `json:"now"`
	Since   int64        `json:"since"` // the first step in the window, or Now
	Days    int          `json:"days"`
	Older   bool         `json:"older"` // the record goes further back than the window
	Chats   []*Chat      `json:"chats"`
	Subs    []*Sub       `json:"subs"`
	Asks    []*Ask       `json:"asks"`
	Steps   []*Step      `json:"steps"`
	Reqs    []Req        `json:"reqs"`
	Found   []look.Found `json:"found"`
	Cleared []string     `json:"cleared"`
	Tools   []*Tool      `json:"tools"`
	Changed []*Changed   `json:"changed"`
}

// Chat is one session.
type Chat struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	Cwd     string `json:"cwd"`     // where it started; for a git worktree, its repository
	Surface string `json:"surface"` // code-tab | cli | cowork | ""
	Model   string `json:"model"`
	Mode    string `json:"mode"`
	Start   int64  `json:"start"`
	Last    int64  `json:"last"`
	Ended   bool   `json:"ended"`
	Running bool   `json:"running"`
	Helpers int    `json:"helpers"` // Claude Code's own background helpers
}

// Sub is one subagent run.
type Sub struct {
	ID      string `json:"id"`
	Chat    string `json:"chat"`
	Type    string `json:"type"`
	Task    string `json:"task"`
	Model   string `json:"model"`
	Start   int64  `json:"start"`
	End     int64  `json:"end"` // 0: no end recorded
	Running bool   `json:"running"`
}

// Ask is one message of the user's, or a stand-in with no text for steps before the first.
type Ask struct {
	ID   string `json:"id"`
	Chat string `json:"chat"`
	T    int64  `json:"t"`
	By   string `json:"by"`   // you | agent | task | session | schedule | app; "" for a stand-in
	Text string `json:"text"` // "" unless by is you
}

// Step is one tool call.
type Step struct {
	ID   int64  `json:"id"` // the raw row of its result, or of its start
	Key  string `json:"key"`
	Chat string `json:"chat"`
	Sub  string `json:"sub"`
	Ask  string `json:"ask"`
	T    int64  `json:"t"`
	K    string `json:"k"`
	Path string `json:"path"`
	Text string `json:"text"`
	Prog string `json:"prog"`
	Site string `json:"site"`
	Q    string `json:"q"`
	Tool string `json:"tool"`
	Call string `json:"call"`
	OK   *bool  `json:"ok"`
	MS   *int64 `json:"ms"`
}

// Req is one model request.
type Req struct {
	Chat   string  `json:"chat"`
	Sub    string  `json:"sub"`
	Ask    string  `json:"ask"`
	T      int64   `json:"t"`
	Model  string  `json:"model"`
	Effort string  `json:"effort"`
	Src    string  `json:"src"`
	Cost   float64 `json:"cost"`
	Fresh  int64   `json:"fresh"`
	Save   int64   `json:"save"`
	Cache  int64   `json:"cache"`
	Out    int64   `json:"out"`
	MS     int64   `json:"ms"`
}

// Changed is a file changed on disk with no agent write behind it.
type Changed struct {
	Path string `json:"path"`
	N    int    `json:"n"`
	Last int64  `json:"last"`
}

// call is a tool call put together from its rows.
type call struct {
	store.Step // the first row, completed by the later ones
	key        string
	raw        int64
	end        int64 // the time of the result, 0 without one
}

type chat struct {
	Chat
	lastEvent time.Time
	asks      []*Ask
	synthetic *Ask
	listed    bool // it did something in the window
}

func ms(t time.Time) int64 { return t.UnixMilli() }

var stepKinds = map[string]string{
	"file_read": "r", "file_write": "w", "shell": "shell", "web_fetch": "web", "web_search": "web",
	"mcp_call": "mcp", "skill": "skill", "other": "other",
}

// senders is who sent a message the user did not type, by its tag; any other is the app.
var senders = map[string]string{
	"agent-message": "agent", "task-notification": "task", "side-sessions-event": "session",
	"cross-session-message": "session", "scheduled-task": "schedule",
}

// Build reads the record of the last days days before now.
func Build(st *store.Store, now time.Time, days int) (*App, error) {
	cutoff := now.AddDate(0, 0, -days)
	// The four large reads run at the same time: together they are most of the reply's
	// time.
	var (
		rows     []store.Step
		searched map[int64]string
		meta     map[string]store.SessionMeta
		requests []store.Request
		failed   [4]error
		wg       sync.WaitGroup
	)
	wg.Go(func() { rows, failed[0] = st.Steps() })
	wg.Go(func() { searched, failed[1] = st.SearchPaths() })
	wg.Go(func() { meta, failed[2] = st.HookMeta() })
	wg.Go(func() { requests, failed[3] = st.RequestsSince(cutoff) })
	wg.Wait()
	if err := errors.Join(failed[:]...); err != nil {
		return nil, err
	}
	from := ms(cutoff)
	app := &App{Now: ms(now), Since: ms(now), Days: days, Chats: []*Chat{}, Subs: []*Sub{}, Asks: []*Ask{}, Steps: []*Step{},
		Reqs: []Req{}, Found: []look.Found{}, Tools: []*Tool{}, Changed: []*Changed{}}
	app.Older = len(rows) > 0 && rows[0].TS.Before(cutoff)

	chats := chatsOf(rows, from)
	calls, subRows := callsOf(rows)
	subs, subAt := subsOf(calls, subRows)

	// Messages.
	asked := map[string][]*Ask{} // by prompt id, oldest first
	for _, r := range rows {
		c := chats[r.SessionID]
		if c == nil || (r.Kind != "prompt" && r.Kind != "app_message") || r.Agent != claudeCode {
			continue
		}
		id := r.PromptID
		if id == "" {
			id = rawKey(r.RawID)
		}
		key := id
		// Messages can share a prompt id. The app's fold into the first one, which is the
		// user's if any of them is. Each further one of the user's is an ask of its own.
		if same := asked[key]; same != nil {
			if r.Kind != "prompt" {
				continue
			}
			if q := same[0]; q.By != "you" {
				q.By, q.Text = "you", r.Target
				continue
			}
			id = rawKey(r.RawID)
		}
		a := &Ask{ID: id, Chat: c.ID, T: ms(r.TS), By: "you", Text: r.Target}
		if r.Kind == "app_message" {
			a.By, a.Text = cmp.Or(senders[r.Target], "app"), ""
		}
		asked[key] = append(asked[key], a)
		c.asks = append(c.asks, a)
	}
	// askFor is the message something in a chat belongs to: the last one with its prompt
	// id that is not after it (the first, if all are), else the last one before it.
	askFor := func(c *chat, prompt string, t int64) *Ask {
		if same := asked[prompt]; same != nil && same[0].Chat == c.ID {
			a := same[0]
			for _, q := range same[1:] {
				if q.T <= t {
					a = q
				}
			}
			return a
		}
		i := sort.Search(len(c.asks), func(i int) bool { return c.asks[i].T > t })
		if i > 0 {
			return c.asks[i-1]
		}
		return c.synthetic
	}

	// Steps, over the whole record: the rules need it all.
	var steps []*Step
	var seen []look.Step
	used := map[*Ask]bool{}
	for _, x := range calls {
		c := chats[x.SessionID]
		if c == nil || x.Kind == "subagent" {
			continue
		}
		t := ms(x.TS)
		a := askFor(c, x.PromptID, t)
		if a == nil {
			c.synthetic = &Ask{ID: "x:" + c.ID, Chat: c.ID, T: t}
			a = c.synthetic
		}
		s := &Step{ID: x.raw, Key: x.key, Chat: c.ID, Sub: x.AgentID, Ask: a.ID, T: t, K: stepKinds[x.Kind], OK: x.OK, MS: x.DurationMS}
		full, line := describe(s, x, searched)
		steps = append(steps, s)
		seen = append(seen, look.Step{Key: s.Key, Chat: s.Chat, Sub: s.Sub, Ask: s.Ask, T: t, Kind: s.K, Tool: x.ToolName, Path: s.Path,
			Command: full, Line: line, Site: s.Site, Server: server(s), Call: s.Call, OK: s.OK, Partial: x.Partial, Mode: x.Mode, Cwd: c.Cwd, Dir: x.Cwd})
		if t >= from {
			app.Steps = append(app.Steps, s)
			app.Since = min(app.Since, t)
			used[a], c.listed = true, true
		}
	}

	// Model requests.
	models := map[string]map[string]float64{} // cost by model, for a chat's main loop and for each subagent
	spend := func(who, model string, cost float64) {
		if models[who] == nil {
			models[who] = map[string]float64{}
		}
		models[who][model] += cost
	}
	for _, r := range requests {
		if r.SessionID == "" {
			continue
		}
		c := chats[r.SessionID]
		if c == nil {
			c = &chat{Chat: Chat{ID: r.SessionID}}
			chats[r.SessionID] = c
		}
		t := ms(r.TS)
		c.listed = true
		c.span(t)
		a := askFor(c, r.PromptID, t)
		if a == nil && len(c.asks) > 0 {
			a = c.asks[0]
		}
		q := Req{Chat: c.ID, T: t, Model: r.Model, Effort: r.Effort, Src: r.Source, Cost: r.CostUSD, Fresh: r.Input,
			Save: r.CacheCreation, Cache: r.CacheRead, Out: r.Output, MS: r.DurationMS}
		if a != nil {
			q.Ask, used[a] = a.ID, true
		}
		if subAt[r.AgentID] != nil {
			q.Sub = r.AgentID
			spend(r.AgentID, r.Model, r.CostUSD)
		} else if r.Source == "sdk" || strings.HasPrefix(r.Source, "repl_main_thread") {
			spend(c.ID, r.Model, r.CostUSD)
		}
		switch r.Service {
		case "claude-code-desktop":
			c.Surface = "code-tab"
		case "claude-code":
			c.Surface = "cli"
		}
		app.Reqs = append(app.Reqs, q)
	}

	acted := map[string]int64{} // by agent id: the last sign of a subagent's work
	for _, x := range calls {
		acted[x.AgentID] = max(acted[x.AgentID], ms(x.TS), x.end)
	}
	for _, s := range subs {
		c := chats[s.Chat]
		if c == nil || (s.Start < from && s.End < from) {
			continue
		}
		c.listed = true
		// The end of a run is not always recorded, so one that went quiet is not running.
		s.Running = s.End == 0 && c.running(now) && max(s.Start, acted[s.ID]) >= ms(now.Add(-runningWindow))
		s.Model = top(models[s.ID])
		app.Subs = append(app.Subs, s)
	}

	for _, c := range chats {
		for _, a := range append([]*Ask{c.synthetic}, c.asks...) {
			if a != nil && (used[a] || a.T >= from) {
				app.Asks = append(app.Asks, a)
				c.listed = true
			}
		}
		if !c.listed {
			continue
		}
		c.Running = c.running(now)
		c.Title = meta[c.ID].Title
		// Telemetry first: a subagent's SessionStart can report its own model under the
		// parent's session id.
		if c.Model = top(models[c.ID]); c.Model == "" {
			c.Model = meta[c.ID].Model
		}
		app.Chats = append(app.Chats, &c.Chat)
	}
	sort.Slice(app.Chats, func(i, j int) bool {
		a, b := app.Chats[i], app.Chats[j]
		return a.Start < b.Start || a.Start == b.Start && a.ID < b.ID
	})
	sort.Slice(app.Asks, func(i, j int) bool {
		a, b := app.Asks[i], app.Asks[j]
		return a.T < b.T || a.T == b.T && a.ID < b.ID
	})

	// Worth a look.
	inWindow := map[string]bool{}
	for _, s := range app.Steps {
		inWindow[s.Key] = true
	}
	for _, f := range look.Find(seen) {
		if f.T >= from {
			steps, hits := f.Steps[:0], f.Hits[:0]
			for i, k := range f.Steps {
				if inWindow[k] {
					steps, hits = append(steps, k), append(hits, f.Hits[i])
				}
			}
			f.Steps, f.Hits = steps, hits
			app.Found = append(app.Found, f)
		}
	}
	sort.SliceStable(app.Found, func(i, j int) bool { return app.Found[i].T > app.Found[j].T })
	var err error
	if app.Cleared, err = st.Looks(); err != nil {
		return nil, err
	}
	if app.Tools, err = toolsOf(st, steps, calls, chats); err != nil {
		return nil, err
	}
	app.Changed = changedOf(rows, cutoff)
	return app, nil
}

func rawKey(id int64) string { return "r" + itoa(id) }

func (c *chat) span(t int64) {
	if c.Start == 0 || t < c.Start {
		c.Start = t
	}
	c.Last = max(c.Last, t)
}

func (c *chat) running(now time.Time) bool {
	return !c.Ended && !c.lastEvent.IsZero() && now.Sub(c.lastEvent) <= runningWindow
}

// chatsOf reads the sessions out of the hook and Cowork events.
func chatsOf(rows []store.Step, from int64) map[string]*chat {
	chats := map[string]*chat{}
	for _, r := range rows {
		if r.SessionID == "" || (r.Agent != claudeCode && r.Agent != cowork.Agent) {
			continue
		}
		c := chats[r.SessionID]
		if c == nil {
			c = &chat{Chat: Chat{ID: r.SessionID}}
			chats[r.SessionID] = c
		}
		if c.Cwd == "" {
			c.Cwd = r.Cwd
		}
		if r.Mode != "" {
			c.Mode = r.Mode
		}
		c.Ended = r.Kind == "session_end"
		c.lastEvent = r.TS
		t := ms(r.TS)
		if t < from {
			continue
		}
		c.span(t)
		switch {
		case r.Agent == cowork.Agent:
			c.Surface, c.listed = "cowork", true
		case r.Kind == "other" && r.ToolName == "" && r.Phase == "after" && r.Target == "background agent":
			c.Helpers++
		}
	}
	var cwds []string
	for _, c := range chats {
		cwds = append(cwds, c.Cwd)
	}
	sort.Strings(cwds)
	for _, c := range chats {
		c.Cwd = repoOf(c.Cwd, cwds)
	}
	return chats
}

// Folders returns the project folder of every chat, as the pages group them: where it
// started, or the repository when that is a git worktree.
func Folders(st *store.Store) (map[string]string, error) {
	folders, err := st.FirstFolders()
	if err != nil {
		return nil, err
	}
	var cwds []string
	for _, cwd := range folders {
		cwds = append(cwds, cwd)
	}
	sort.Strings(cwds)
	for id, cwd := range folders {
		folders[id] = repoOf(cwd, cwds)
	}
	return folders, nil
}

var worktree = regexp.MustCompile(`[/\\](\.claude[/\\]worktrees|\.claude-worktrees)[/\\]`)

// repoOf is the repository a git worktree folder belongs to; any other folder is itself.
// A worktree kept under the home folder, ~/.claude-worktrees/<repo>/<name>, only names
// its repository, which is then looked for among the known folders.
func repoOf(cwd string, known []string) string {
	m := worktree.FindStringSubmatchIndex(cwd)
	if m == nil {
		return cwd
	}
	before, rest := cwd[:m[0]], cwd[m[1]:]
	parts := strings.FieldsFunc(rest, func(r rune) bool { return r == '/' || r == '\\' })
	if cwd[m[2]:m[3]] != ".claude-worktrees" || len(parts) < 2 {
		return before
	}
	for _, k := range known {
		if !worktree.MatchString(k) && strings.EqualFold(k[strings.LastIndexAny(k, `/\`)+1:], parts[0]) {
			return k
		}
	}
	return cwd[:m[1]] + parts[0]
}

// callsOf pairs the rows of each tool call by tool_use_id, oldest first, and returns the
// SubagentStart and SubagentStop rows apart.
func callsOf(rows []store.Step) (calls []*call, subRows []store.Step) {
	byKey := map[string]*call{}
	for _, r := range rows {
		if r.Agent != claudeCode || r.SessionID == "" {
			continue
		}
		if r.ToolName == "" {
			if r.Kind == "subagent" {
				subRows = append(subRows, r)
			}
			continue
		}
		if r.Phase == "none" || (stepKinds[r.Kind] == "" && r.Kind != "subagent") {
			continue
		}
		key := r.ToolUseID
		if key == "" {
			key = rawKey(r.RawID)
		}
		x := byKey[key]
		if x == nil {
			x = &call{Step: r, key: key, raw: r.RawID}
			byKey[key] = x
			calls = append(calls, x)
		}
		if r.Phase != "before" {
			x.raw, x.end, x.OK, x.DurationMS = r.RawID, ms(r.TS), r.OK, r.DurationMS
			x.SpawnedID = r.SpawnedID
		}
	}
	return calls, subRows
}

// subsOf builds the subagent runs: one per Agent call, and one for every other agent id
// that started, stopped or called a tool. subAt finds them by agent id.
func subsOf(calls []*call, subRows []store.Step) (subs []*Sub, subAt map[string]*Sub) {
	subAt = map[string]*Sub{}
	started, stopped := map[string]store.Step{}, map[string]int64{}
	var order []string // agent ids by their SubagentStart
	for _, r := range subRows {
		if r.AgentID == "" {
			continue
		}
		if r.Phase == "after" {
			stopped[r.AgentID] = ms(r.TS)
		} else if _, ok := started[r.AgentID]; !ok {
			started[r.AgentID] = r
			order = append(order, r.AgentID)
		}
	}
	claimed := map[string]bool{}
	for _, x := range calls {
		if x.Kind == "subagent" {
			claimed[x.SpawnedID] = true
		}
	}
	add := func(s *Sub) {
		subs = append(subs, s)
		subAt[s.ID] = s
	}
	for _, x := range calls {
		if x.Kind != "subagent" {
			continue
		}
		typ, task, found := strings.Cut(x.Target, ": ")
		if !found && strings.Contains(typ, " ") {
			typ, task = "", typ // a description with no type
		}
		s := &Sub{ID: x.SpawnedID, Chat: x.SessionID, Type: typ, Task: task, Start: ms(x.TS)}
		if s.ID == "" { // no result yet: the run that started right after the call
			for _, id := range order {
				r := started[id]
				if d := r.TS.Sub(x.TS); !claimed[id] && r.SessionID == x.SessionID && r.Target == typ && d >= -startWindow && d <= startWindow {
					s.ID, claimed[id] = id, true
					break
				}
			}
		}
		if s.ID == "" {
			s.ID = x.key
		}
		if subAt[s.ID] != nil { // a later call that resumed the same agent
			continue
		}
		// A background call returns at once, so a run that was seen to start ends only at
		// its SubagentStop.
		if _, ok := started[s.ID]; ok || stopped[s.ID] > 0 {
			s.End = stopped[s.ID]
		} else {
			s.End = x.end
		}
		add(s)
	}
	other := func(id string, r store.Step) {
		if subAt[id] == nil {
			add(&Sub{ID: id, Chat: r.SessionID, Type: r.AgentType, Start: ms(r.TS), End: stopped[id]})
		}
	}
	for _, id := range order {
		other(id, started[id])
	}
	for _, x := range calls {
		if x.AgentID != "" {
			other(x.AgentID, x.Step)
		}
	}
	sort.SliceStable(subs, func(i, j int) bool { return subs[i].Start < subs[j].Start })
	return subs, subAt
}

func top(cost map[string]float64) string {
	best := ""
	for m, c := range cost {
		if best == "" || c > cost[best] || (c == cost[best] && m < best) {
			best = m
		}
	}
	return best
}

func firstChars(s string, n int) string {
	if len(s) <= n {
		return s
	}
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}

// describe fills the fields a step's kind has. It returns the whole command line of a
// shell step, which the rules read before it is cut, and the line as read.
func describe(s *Step, x *call, searched map[int64]string) (command string, line *look.Line) {
	switch x.Kind {
	case "file_read", "file_write":
		if x.ToolName == "Glob" || x.ToolName == "Grep" {
			s.Path = searched[x.RawID]
			s.Text = strings.TrimSuffix(x.Target, " in "+s.Path)
		} else {
			s.Path = x.Target
		}
	case "shell":
		s.Text = firstChars(x.Target, commandChars)
		line = look.Parse(x.Target, x.ToolName == "PowerShell")
		s.Prog = line.Program()
		return x.Target, line
	case "web_fetch":
		s.Site, s.Text = x.Domain, x.Target
	case "web_search":
		s.Q = x.Target
	case "mcp_call":
		s.Tool, s.Call, _ = strings.Cut(x.Target, "/")
	case "skill":
		s.Tool = x.Target
	default:
		s.Tool = x.ToolName
	}
	return "", nil
}

// server is the MCP server a step used, or "".
func server(s *Step) string {
	if s.K == "mcp" {
		return s.Tool
	}
	return ""
}

// appData reports whether a changed file lies in the Claude app's own data folder: its
// bookkeeping, not the user's files.
func appData(path string) bool {
	return strings.Contains(strings.ToLower(strings.ReplaceAll(path, `\`, "/")), "/appdata/local/claude-data/")
}

// sedTemp matches the file sed -i writes before it takes the old one's place.
var sedTemp = regexp.MustCompile(`(^|[/\\])sed[A-Za-z0-9]{6}$`)

// changedOf lists the files changed on disk since the cutoff with no agent write behind
// them.
func changedOf(rows []store.Step, cutoff time.Time) []*Changed {
	var near []store.Row
	for _, r := range rows {
		if !r.TS.Before(cutoff) && (r.Kind == "file_write" || r.Kind == "file_change") {
			near = append(near, store.Row{Agent: r.Agent, Kind: r.Kind, Target: r.Target, TS: store.FormatTime(r.TS)})
		}
	}
	kept, _ := summary.DropMatchedChanges(near)
	at := map[string]*Changed{}
	out := []*Changed{}
	for _, r := range kept {
		if r.Kind != "file_change" {
			continue
		}
		// A rename ("old -> new") counts as its new path.
		if i := strings.LastIndex(r.Target, " -> "); i >= 0 {
			r.Target = r.Target[i+len(" -> "):]
		}
		if summary.TempName(r.Target) || sedTemp.MatchString(r.Target) || appData(r.Target) {
			continue
		}
		c := at[r.Target]
		if c == nil {
			c = &Changed{Path: r.Target}
			at[r.Target] = c
			out = append(out, c)
		}
		c.N++
		t, _ := time.Parse(store.TimeFormat, r.TS)
		c.Last = ms(t)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Last > out[j].Last })
	return out
}

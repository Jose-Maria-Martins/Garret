package rewind

import (
	"math"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/Jose-Maria-Martins/Garret/internal/store"
	"github.com/Jose-Maria-Martins/Garret/internal/summary"
)

// wall is a local time without a zone, as the cards print it.
const wall = "2006-01-02T15:04:05"

// Facts are the numbers of a week that the cards are drawn from. Lists are never null.
type Facts struct {
	Marks        string      `json:"marks"` // one letter per move: c r w b t o, upper case when it failed
	Runs         []int       `json:"runs"`  // moves after each message
	Median       int         `json:"median"`
	Leash        []int       `json:"leash"` // indexes into Marks of the message with the most moves
	LeashMinutes int         `json:"leash_minutes"`
	Recovered    string      `json:"recovered"`      // one 1 or 0 per failed move
	Questions    []float64   `json:"question_costs"` // cost per prompt id, highest first
	Peak         *Peak       `json:"peak"`
	Stretch      Stretch     `json:"stretch"`
	Sprint       Sprint      `json:"sprint"`
	Latest       string      `json:"latest"`
	Late         bool        `json:"late"`
	LateOffsets  []float64   `json:"late_offsets"` // seconds since 22:00
	Heat         [7][24]int  `json:"heat"`         // Monday first
	Streak       int         `json:"streak"`
	StreakEnded  bool        `json:"streak_ended"`
	HelpersPct   int         `json:"helpers_pct"`
	WeekendPct   int         `json:"weekend_pct"`
	Tools        int         `json:"tools"`
	NewTools     int         `json:"new_tools"`
	Sites        int         `json:"sites"`
	NewModels    []ModelCost `json:"new_models"`
	// ModelDays is the cost per model on each of the 7 days.
	ModelDays []map[string]float64 `json:"model_days"`

	toolNames []string // the tools used, for NewTools
}

// Peak is the moment with the most subagents at once.
type Peak struct {
	Helpers  int     `json:"helpers"`
	At       string  `json:"at"`
	From     string  `json:"from"`
	Seconds  float64 `json:"seconds"`
	AtOffset float64 `json:"at_offset"`
	Lanes    [][]any `json:"lanes"` // [start, end, counted]
}

// Stretch is the longest run of moves with no gap over 30 minutes.
type Stretch struct {
	From    string    `json:"from"`
	To      string    `json:"to"`
	Seconds float64   `json:"seconds"`
	Offsets []float64 `json:"offsets"`
}

// Sprint is the most moves inside 10 minutes.
type Sprint struct {
	Moves   int       `json:"moves"`
	From    string    `json:"from"`
	Offsets []float64 `json:"offsets"`
}

// move is one move, with what only the facts need.
type move struct {
	store.Row
	at    time.Time // local
	agent string    // the subagent that made it, or ""
}

func (m move) failed() bool { return m.Phase == "failed" }

var letters = map[string]byte{"shell": 'c', "file_read": 'r', "file_write": 'w', "web_fetch": 'b', "web_search": 'b', "mcp_call": 't'}

func round1(x float64) float64 { return math.Round(x*10) / 10 }
func round4(x float64) float64 { return math.Round(x*1e4) / 1e4 }

func since(t, from time.Time) float64 { return round1(t.Sub(from).Seconds()) }

var commandEnd = regexp.MustCompile(`&&|;|\n|\|\|`)
var assignment = regexp.MustCompile(`^[\pL\pN_]+=`)

// firstWord is the first program a shell command runs, to tell whether a later command
// is another try at the same thing.
func firstWord(cmd string) string {
	for _, part := range commandEnd.Split(cmd, -1) {
		w := strings.Fields(part)
		for len(w) > 0 && assignment.MatchString(w[0]) {
			w = w[1:]
		}
		if len(w) == 0 {
			continue
		}
		switch w[0] {
		case "cd", "set", "export", "echo", "sleep", "{", "(", "for", "if", "then", "do":
			continue
		}
		return strings.ReplaceAll(baseName(strings.Trim(w[0], `"'(`)), ".exe", "")
	}
	return ""
}

// factsOf works out the facts of the week that starts at mon, all but NewTools and
// NewModels, which depend on the weeks before. w is the rest of that week.
func factsOf(w *Wrapped, sum summary.DaySummary, agents map[int64]string, costs []store.RequestCost, mon time.Time) *Facts {
	f := &Facts{
		Runs: []int{}, Leash: []int{}, Questions: []float64{}, LateOffsets: []float64{}, NewModels: []ModelCost{},
		Stretch: Stretch{Offsets: []float64{}}, Sprint: Sprint{Offsets: []float64{}},
		Sites: len(w.Sites.Top) + w.Sites.Other,
	}

	var rows []store.Row
	for _, s := range sum.Sessions {
		for _, e := range s.Events {
			if e.Kind == "prompt" || isMove(e) {
				rows = append(rows, e)
			}
		}
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].TS != rows[j].TS {
			return rows[i].TS < rows[j].TS
		}
		return rows[i].ID < rows[j].ID
	})

	var moves []move
	var runs [][]int            // the moves after each message
	current := map[string]int{} // session -> its latest message in runs
	var latest time.Time
	latestKey := -1
	for _, r := range rows {
		t, ok := parseTS(r.TS)
		if !ok {
			continue
		}
		t = t.In(time.Local)
		if r.Kind == "prompt" {
			current[r.SessionID] = len(runs)
			runs = append(runs, []int{})
			// The latest message, when a day starts at 06:00.
			if k := (t.Hour()+18)%24*60 + t.Minute(); k > latestKey {
				latest, latestKey = t, k
			}
			continue
		}
		if i, ok := current[r.SessionID]; ok {
			runs[i] = append(runs[i], len(moves))
		}
		moves = append(moves, move{Row: r, at: t, agent: agents[r.ID]})
	}

	for _, run := range runs {
		f.Runs = append(f.Runs, len(run))
		if len(run) > len(f.Leash) {
			f.Leash = run
		}
	}
	if len(runs) > 0 {
		sorted := slices.Clone(f.Runs)
		slices.Sort(sorted)
		f.Median = sorted[len(sorted)/2]
	}
	if n := len(f.Leash); n > 0 {
		f.LeashMinutes = int(math.Round(moves[f.Leash[n-1]].at.Sub(moves[f.Leash[0]].at).Minutes()))
	}

	f.marks(moves)
	f.recovery(moves)
	f.peak(moves)
	f.times(moves)

	if !latest.IsZero() {
		f.Latest = latest.Format(wall)
		// Minutes after 22:00, up to 06:00.
		if h := (latest.Hour() + 2) % 24; h < 8 {
			night := h*60 + latest.Minute()
			f.Late = night >= 240
			if night > 0 {
				d := latest.Add(-8 * time.Hour)
				start := time.Date(d.Year(), d.Month(), d.Day(), 22, 0, 0, 0, time.Local)
				end := latest.Add(45 * time.Minute)
				for _, m := range moves {
					if !m.at.Before(start) && !m.at.After(end) {
						f.LateOffsets = append(f.LateOffsets, since(m.at, start))
					}
				}
			}
		}
	}

	weekend, days := 0, 0
	for i, d := range w.Days {
		days += d.Moves
		if i >= 5 {
			weekend += d.Moves
		}
	}
	f.WeekendPct = pct(weekend, days)

	f.money(costs, mon)
	return f
}

// marks fills what is counted move by move.
func (f *Facts) marks(moves []move) {
	marks := make([]byte, len(moves))
	tools := map[string]bool{}
	helped, streak, end := 0, 0, 0
	for i, m := range moves {
		c, ok := letters[m.Kind]
		if !ok {
			c = 'o'
		}
		if m.failed() {
			c -= 'a' - 'A'
			streak = 0
		} else {
			streak++
		}
		marks[i] = c
		if streak > f.Streak {
			f.Streak, end = streak, i
		}
		if m.agent != "" {
			helped++
		}
		tools[m.ToolName] = true
		f.Heat[(int(m.at.Weekday())+6)%7][m.at.Hour()]++
	}
	f.Marks = string(marks)
	f.StreakEnded = f.Streak > 0 && end+1 < len(moves) && moves[end+1].failed()
	f.HelpersPct = pct(helped, len(moves))
	for t := range tools {
		f.toolNames = append(f.toolNames, t)
	}
	f.Tools = len(f.toolNames)
}

// recovery marks each failed move "1" when one of the next 5 moves of its session
// worked and did the same thing.
func (f *Facts) recovery(moves []move) {
	bySession := map[string][]int{}
	for i, m := range moves {
		bySession[m.SessionID] = append(bySession[m.SessionID], i)
	}
	key := func(m move) [2]string {
		if m.Kind == "shell" {
			return [2]string{m.Kind, firstWord(m.Target)}
		}
		return [2]string{m.Kind, m.ToolName}
	}
	up := map[int]bool{}
	for _, list := range bySession {
		for j, i := range list {
			if !moves[i].failed() {
				continue
			}
			for _, x := range list[j+1 : min(j+6, len(list))] {
				if !moves[x].failed() && key(moves[x]) == key(moves[i]) {
					up[i] = true
					break
				}
			}
		}
	}
	var b strings.Builder
	for i, m := range moves {
		switch {
		case !m.failed():
		case up[i]:
			b.WriteByte('1')
		default:
			b.WriteByte('0')
		}
	}
	f.Recovered = b.String()
}

// peak finds the most subagents at once. A subagent's lane runs from the start of its
// first call to the end of its last.
func (f *Facts) peak(moves []move) {
	type lane struct{ from, to time.Time }
	byAgent := map[string]*lane{}
	for _, m := range moves {
		if m.agent == "" {
			continue
		}
		start := m.at
		if m.DurationMS != nil {
			start = start.Add(-time.Duration(*m.DurationMS) * time.Millisecond)
		}
		l := byAgent[m.agent]
		if l == nil {
			l = &lane{from: start, to: m.at}
			byAgent[m.agent] = l
		}
		l.to = m.at
		if start.Before(l.from) {
			l.from = start
		}
	}
	type edge struct {
		t time.Time
		d int
	}
	var lanes []lane
	var edges []edge
	for _, l := range byAgent {
		lanes = append(lanes, *l)
		edges = append(edges, edge{l.from, 1}, edge{l.to, -1})
	}
	sort.Slice(lanes, func(i, j int) bool {
		if !lanes[i].from.Equal(lanes[j].from) {
			return lanes[i].from.Before(lanes[j].from)
		}
		return lanes[i].to.Before(lanes[j].to)
	})
	// Ends come before starts at the same moment.
	sort.Slice(edges, func(i, j int) bool {
		if !edges[i].t.Equal(edges[j].t) {
			return edges[i].t.Before(edges[j].t)
		}
		return edges[i].d < edges[j].d
	})
	n, best := 0, 0
	var at time.Time
	for _, e := range edges {
		n += e.d
		if n > best {
			best, at = n, e.t
		}
	}
	if best == 0 {
		return
	}
	counted := func(l lane) bool { return !l.from.After(at) && !l.to.Before(at) }
	var from, to time.Time
	for _, l := range lanes {
		if !counted(l) {
			continue
		}
		if from.IsZero() || l.from.Before(from) {
			from = l.from
		}
		if l.to.After(to) {
			to = l.to
		}
	}
	p := &Peak{Helpers: best, At: at.Format(wall), From: from.Format(wall), Seconds: since(to, from), AtOffset: since(at, from), Lanes: [][]any{}}
	for _, l := range lanes {
		if !l.to.After(from) || !l.from.Before(to) {
			continue
		}
		a, b := l.from, l.to
		if a.Before(from) {
			a = from
		}
		if b.After(to) {
			b = to
		}
		p.Lanes = append(p.Lanes, []any{since(a, from), since(b, from), counted(l)})
	}
	f.Peak = p
}

// times finds the longest stretch and the fastest ten minutes.
func (f *Facts) times(moves []move) {
	if len(moves) == 0 {
		return
	}
	var start, from, to int // indexes of the running stretch and the longest
	for i, m := range moves {
		if i > 0 && m.at.Sub(moves[i-1].at) > 30*time.Minute {
			start = i
		}
		if m.at.Sub(moves[start].at) > moves[to].at.Sub(moves[from].at) {
			from, to = start, i
		}
	}
	first, last := moves[from].at, moves[to].at
	f.Stretch.From, f.Stretch.To, f.Stretch.Seconds = first.Format(wall), last.Format(wall), last.Sub(first).Seconds()
	for _, m := range moves {
		if !m.at.Before(first) && !m.at.After(last) {
			f.Stretch.Offsets = append(f.Stretch.Offsets, since(m.at, first))
		}
	}

	j := 0
	var began time.Time
	for i, m := range moves {
		for m.at.Sub(moves[j].at) > 10*time.Minute {
			j++
		}
		if i-j+1 > f.Sprint.Moves {
			f.Sprint.Moves, began = i-j+1, moves[j].at
		}
	}
	f.Sprint.From = began.Format(wall)
	for _, m := range moves {
		if !m.at.Before(began) && !m.at.After(began.Add(10*time.Minute)) && len(f.Sprint.Offsets) < f.Sprint.Moves {
			f.Sprint.Offsets = append(f.Sprint.Offsets, since(m.at, began))
		}
	}
}

// money fills the cost per question and per model and day. Without telemetry there are
// no requests and both stay empty.
func (f *Facts) money(costs []store.RequestCost, mon time.Time) {
	f.ModelDays = make([]map[string]float64, 7)
	at := map[string]int{}
	for i := range f.ModelDays {
		f.ModelDays[i] = map[string]float64{}
		at[mon.AddDate(0, 0, i).Format("2006-01-02")] = i
	}
	byPrompt := map[string]float64{}
	for _, c := range costs {
		if c.PromptID != "" {
			byPrompt[c.PromptID] += c.CostUSD
		}
		if i, ok := at[c.TS.In(time.Local).Format("2006-01-02")]; ok {
			f.ModelDays[i][c.Model] += c.CostUSD
		}
	}
	for _, day := range f.ModelDays {
		for m, c := range day {
			day[m] = round4(c)
		}
	}
	for _, c := range byPrompt {
		f.Questions = append(f.Questions, round4(c))
	}
	sort.Sort(sort.Reverse(sort.Float64Slice(f.Questions)))
}

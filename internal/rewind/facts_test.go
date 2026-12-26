package rewind

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Jose-Maria-Martins/Garret/internal/store"
	"github.com/Jose-Maria-Martins/Garret/internal/summary"
)

// monday starts 2026-W48.
var monday = time.Date(2026, 11, 23, 0, 0, 0, 0, time.Local)

// on is a moment of that week: day 0 is Monday.
func on(day, h, m, sec int) time.Time { return time.Date(2026, 11, 23+day, h, m, sec, 0, time.Local) }

// rows builds the events of a week for factsOf.
type rows struct {
	list   []store.Row
	agents map[int64]string
}

func (r *rows) add(at time.Time, sess, phase, kind, tool, target string) *store.Row {
	r.list = append(r.list, store.Row{ID: int64(len(r.list) + 1), TS: store.FormatTime(at), SessionID: sess, Phase: phase, Kind: kind, ToolName: tool, Target: target})
	return &r.list[len(r.list)-1]
}

func (r *rows) say(at time.Time, sess string) { r.add(at, sess, "none", "prompt", "", "hi") }
func (r *rows) sh(at time.Time, sess, phase, cmd string) {
	r.add(at, sess, phase, "shell", "Bash", cmd)
}

// helper is a move made by a subagent, which took ms.
func (r *rows) helper(at time.Time, agent string, ms int64) {
	x := r.add(at, "s", "after", "file_read", "Read", "a")
	x.DurationMS = &ms
	if r.agents == nil {
		r.agents = map[int64]string{}
	}
	r.agents[x.ID] = agent
}

func (r *rows) facts(costs ...store.RequestCost) *Facts {
	w := &Wrapped{Sites: Sites{Top: []Site{{Domain: "a.com"}}, Other: 2}, Days: make([]Day, 7)}
	for _, x := range r.list {
		if t, ok := parseTS(x.TS); ok && isMove(x) {
			w.Days[(int(t.In(time.Local).Weekday())+6)%7].Moves++
		}
	}
	return factsOf(w, summary.DaySummary{Sessions: []summary.Session{{Events: r.list}}}, r.agents, costs, monday)
}

func TestFacts(t *testing.T) {
	cases := []struct {
		name string
		rows func(*rows)
		got  func(*Facts) any
		want any
	}{
		{"marks", func(r *rows) {
			for i, k := range []string{"shell", "file_read", "file_write", "web_fetch", "web_search", "mcp_call", "subagent", "other"} {
				r.add(on(0, 9, i, 0), "s", "after", k, "T", "")
			}
			r.add(on(0, 9, 30, 0), "s", "failed", "mcp_call", "T", "ccd_x/y")
			r.add(on(0, 9, 31, 0), "s", "failed", "shell", "Bash", "")
			r.add(on(0, 9, 32, 0), "s", "before", "shell", "Bash", "") // not a move
		}, func(f *Facts) any { return f.Marks }, "crwbbtooTC"},
		{"runs, median and leash", func(r *rows) {
			r.sh(on(0, 8, 0, 0), "a", "after", "x") // before any message
			r.say(on(0, 9, 0, 0), "a")
			r.say(on(0, 9, 0, 1), "b")
			r.sh(on(0, 9, 1, 0), "a", "after", "x")
			r.sh(on(0, 9, 2, 0), "b", "after", "x")
			r.sh(on(0, 9, 12, 0), "b", "after", "x") // still the message of its own session
			r.say(on(0, 9, 13, 0), "a")
			r.say(on(0, 9, 14, 0), "c")
			r.say(on(0, 9, 15, 0), "d")
		}, func(f *Facts) any { return []any{f.Runs, f.Median, f.Leash, f.LeashMinutes} }, []any{[]int{1, 2, 0, 0, 0}, 0, []int{2, 3}, 10}},
		{"recovered", func(r *rows) {
			r.sh(on(0, 9, 0, 0), "a", "failed", "cd x && go test ./...")
			r.sh(on(0, 9, 1, 0), "a", "after", "go vet") // same first word
			r.sh(on(0, 9, 2, 0), "a", "failed", "npm i")
			for i := range 5 {
				r.sh(on(0, 9, 3+i, 0), "a", "after", "ls")
			}
			r.sh(on(0, 9, 9, 0), "a", "after", "npm i") // the sixth move after: too late
			r.add(on(0, 9, 10, 0), "a", "failed", "file_write", "Edit", "f")
			r.add(on(0, 9, 11, 0), "b", "after", "file_write", "Edit", "f") // another session
			r.add(on(0, 9, 12, 0), "a", "after", "file_write", "Write", "f")
			r.sh(on(0, 9, 13, 0), "a", "failed", "A=1 make.exe")
			r.sh(on(0, 9, 14, 0), "a", "after", "echo hi; make")
		}, func(f *Facts) any { return f.Recovered }, "1001"},
		{"no subagents", func(r *rows) { r.sh(on(0, 9, 0, 0), "a", "after", "x") }, func(f *Facts) any { return f.Peak }, (*Peak)(nil)},
		{"peak", func(r *rows) {
			r.helper(on(0, 9, 0, 10), "one", 10000)  // 09:00:00 to 09:00:30
			r.helper(on(0, 9, 0, 30), "one", 1000)   // ...
			r.helper(on(0, 9, 0, 40), "two", 30000)  // 09:00:10 to 09:00:40
			r.helper(on(0, 9, 1, 0), "three", 40000) // 09:00:20 to 09:01:00
			r.helper(on(0, 10, 0, 0), "four", 5000)  // alone, outside the window
		}, func(f *Facts) any { return *f.Peak }, Peak{Helpers: 3, At: "2026-11-23T09:00:20", From: "2026-11-23T09:00:00", Seconds: 60, AtOffset: 20,
			Lanes: [][]any{{0.0, 30.0, true}, {10.0, 40.0, true}, {20.0, 60.0, true}}}},
		{"stretch", func(r *rows) {
			r.sh(on(0, 9, 0, 0), "a", "after", "x")
			r.sh(on(0, 9, 10, 0), "a", "after", "x")
			r.sh(on(0, 12, 0, 0), "a", "after", "x")
			r.sh(on(0, 12, 30, 0), "a", "after", "x") // exactly 30 minutes: same stretch
		}, func(f *Facts) any { return f.Stretch }, Stretch{"2026-11-23T12:00:00", "2026-11-23T12:30:00", 1800, []float64{0, 1800}}},
		{"sprint", func(r *rows) {
			r.sh(on(0, 9, 0, 0), "a", "after", "x")
			r.sh(on(0, 9, 20, 0), "a", "after", "x")
			r.sh(on(0, 9, 25, 0), "a", "after", "x")
			r.sh(on(0, 9, 30, 0), "a", "after", "x") // exactly 10 minutes counts
			r.sh(on(0, 9, 30, 1), "a", "after", "x")
		}, func(f *Facts) any { return f.Sprint }, Sprint{3, "2026-11-23T09:20:00", []float64{0, 300, 600}}},
		{"late", func(r *rows) {
			r.say(on(1, 23, 0, 0), "a")
			r.say(on(2, 2, 0, 0), "a") // latest when a day starts at 06:00
			r.sh(on(1, 21, 59, 0), "a", "after", "x")
			r.sh(on(1, 22, 1, 0), "a", "after", "x")
			r.sh(on(2, 2, 45, 0), "a", "after", "x")
			r.sh(on(2, 2, 46, 0), "a", "after", "x")
		}, func(f *Facts) any { return []any{f.Latest, f.Late, f.LateOffsets} }, []any{"2026-11-25T02:00:00", true, []float64{60, 17100}}},
		{"not late before 02:00", func(r *rows) {
			r.say(on(2, 1, 59, 0), "a")
			r.say(on(2, 15, 0, 0), "a")
			r.sh(on(2, 2, 0, 0), "a", "after", "x")
		}, func(f *Facts) any { return []any{f.Latest, f.Late, len(f.LateOffsets)} }, []any{"2026-11-25T01:59:00", false, 1}},
		{"late ends at 06:00", func(r *rows) {
			r.say(on(2, 6, 0, 0), "a")
			r.say(on(2, 5, 59, 0), "a")
			r.sh(on(2, 5, 59, 0), "a", "after", "x")
		}, func(f *Facts) any { return []any{f.Latest, f.Late} }, []any{"2026-11-25T05:59:00", true}},
		{"heat and weekend", func(r *rows) {
			r.sh(on(0, 9, 0, 0), "a", "after", "x")
			r.sh(on(5, 14, 0, 0), "a", "after", "x")
			r.sh(on(6, 23, 0, 0), "a", "after", "x")
			r.sh(on(6, 23, 1, 0), "a", "after", "x")
		}, func(f *Facts) any { return []int{f.Heat[0][9], f.Heat[5][14], f.Heat[6][23], f.WeekendPct} }, []int{1, 1, 2, 75}},
		{"streak ended by a failure", func(r *rows) {
			for i, p := range []string{"failed", "after", "after", "after", "failed", "after"} {
				r.sh(on(0, 9, i, 0), "a", p, "x")
			}
		}, func(f *Facts) any { return []any{f.Streak, f.StreakEnded} }, []any{3, true}},
		{"streak still going", func(r *rows) {
			r.sh(on(0, 9, 0, 0), "a", "failed", "x")
			r.sh(on(0, 9, 1, 0), "a", "after", "x")
		}, func(f *Facts) any { return []any{f.Streak, f.StreakEnded} }, []any{1, false}},
		{"helpers, tools and sites", func(r *rows) {
			r.helper(on(0, 9, 0, 0), "one", 0)
			r.sh(on(0, 9, 1, 0), "a", "after", "x")
			r.sh(on(0, 9, 2, 0), "a", "after", "x")
		}, func(f *Facts) any { return []int{f.HelpersPct, f.Tools, f.Sites} }, []int{33, 2, 3}},
	}
	for _, c := range cases {
		r := &rows{}
		c.rows(r)
		if got := c.got(r.facts()); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s = %+v, want %+v", c.name, got, c.want)
		}
	}
}

func TestMoneyFacts(t *testing.T) {
	cost := func(day int, prompt, model string, usd float64) store.RequestCost {
		return store.RequestCost{TS: on(day, 9, 0, 0), PromptID: prompt, Model: model, CostUSD: usd}
	}
	f := (&rows{}).facts(cost(0, "p1", "m1", 1), cost(0, "p1", "m2", 0.5), cost(6, "p2", "m1", 2.000049), cost(6, "", "m1", 9))
	if !reflect.DeepEqual(f.Questions, []float64{2, 1.5}) {
		t.Errorf("question costs = %v", f.Questions)
	}
	want := []map[string]float64{{"m1": 1, "m2": 0.5}, {}, {}, {}, {}, {}, {"m1": 11}}
	if !reflect.DeepEqual(f.ModelDays, want) {
		t.Errorf("model days = %v", f.ModelDays)
	}

	// Without telemetry the money facts are empty, and no list is null.
	b, err := json.Marshal((&rows{}).facts())
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{`"question_costs":[]`, `"new_models":[]`, `"model_days":[{},{},{},{},{},{},{}]`, `"peak":null`, `"runs":[]`, `"leash":[]`, `"late_offsets":[]`, `"offsets":[]`} {
		if !strings.Contains(string(b), s) {
			t.Errorf("empty facts lack %s: %s", s, b)
		}
	}
}

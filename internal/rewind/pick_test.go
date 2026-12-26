package rewind

import (
	"reflect"
	"slices"
	"strings"
	"testing"
)

// picked is a quiet full week: it tells only mix, hour and clean.
func picked() *Wrapped {
	w := &Wrapped{Moves: 200, Prompts: 10, Days: make([]Day, 7), Projects: []Project{}, Facts: &Facts{
		Marks: strings.Repeat("c", 100) + strings.Repeat("r", 100), Leash: make([]int, 10), Median: 5,
	}}
	for i := range w.Days {
		w.Days[i].Moves = 29
	}
	return w
}

type three struct {
	a, b  *Wrapped
	older []*Wrapped
}

func projects(moves, last []int) []Project {
	var out []Project
	for i := range moves {
		p := Project{Moves: moves[i], key: string(rune('a' + i))}
		if last != nil {
			p.LastMoves = &last[i]
		}
		out = append(out, p)
	}
	return out
}

func told(x three) []string {
	var out []string
	for _, list := range tell(x.a, x.b, x.older) {
		for _, t := range list {
			out = append(out, t.id)
		}
	}
	return out
}

// Every rule of every telling, at its threshold and just short of it.
func TestTell(t *testing.T) {
	money := func(x three, cost float64, prompts int) {
		x.a.Usage, x.a.Prompts = &Usage{CostUSD: cost}, prompts
	}
	two := func(x *three, set func(*Wrapped)) {
		x.older = []*Wrapped{picked(), picked()}
		for _, o := range x.older {
			set(o)
		}
	}
	cases := []struct {
		id      string
		yes, no func(*three)
	}{
		{"leash", func(x *three) { x.a.Facts.Leash = make([]int, 40) }, func(x *three) { x.a.Facts.Leash = make([]int, 39) }},
		{"record", func(x *three) { two(x, func(*Wrapped) {}); x.a.Facts.Leash = make([]int, 11) },
			func(x *three) { two(x, func(*Wrapped) {}) }},
		{"record", func(x *three) { two(x, func(*Wrapped) {}); x.a.Facts.Leash = make([]int, 11) },
			func(x *three) { x.a.Facts.Leash = make([]int, 11); x.older = []*Wrapped{picked()} }},
		{"skyline", func(x *three) { x.a.Prompts, x.a.Facts.Leash = 20, make([]int, 75) },
			func(x *three) { x.a.Prompts, x.a.Facts.Leash = 20, make([]int, 74) }},
		{"skyline", func(x *three) { x.a.Prompts, x.a.Facts.Leash = 20, make([]int, 75) },
			func(x *three) { x.a.Prompts, x.a.Facts.Leash = 19, make([]int, 75) }},
		{"sprint", func(x *three) { two(x, func(o *Wrapped) { o.Facts.Sprint.Moves = 30 }); x.a.Facts.Sprint.Moves = 31 },
			func(x *three) { two(x, func(o *Wrapped) { o.Facts.Sprint.Moves = 30 }); x.a.Facts.Sprint.Moves = 30 }},
		{"mix", func(x *three) {}, nil},
		{"shift", func(x *three) {
			x.b = picked()
			x.a.Facts.Marks = strings.Repeat("c", 116) + strings.Repeat("r", 84)
		}, func(x *three) {
			x.b = picked()
			x.a.Facts.Marks = strings.Repeat("c", 115) + strings.Repeat("r", 85)
		}},
		{"ratio", func(x *three) { x.a.Facts.Marks = strings.Repeat("w", 10) + strings.Repeat("R", 20) },
			func(x *three) { x.a.Facts.Marks = strings.Repeat("w", 10) + strings.Repeat("r", 19) }},
		{"ratio", func(x *three) { x.a.Facts.Marks = strings.Repeat("w", 10) + strings.Repeat("r", 20) },
			func(x *three) { x.a.Facts.Marks = strings.Repeat("w", 9) + strings.Repeat("r", 90) }},
		{"clock+", func(x *three) { x.b = picked(); x.a.NightPct = 8 }, func(x *three) { x.b = picked(); x.a.NightPct = 7 }},
		{"clock-", func(x *three) { x.b = picked(); x.b.NightPct = 8 }, func(x *three) { x.b = picked(); x.b.NightPct = 7 }},
		{"day", func(x *three) { x.a.Days = []Day{{Moves: 35}, {Moves: 33}, {Moves: 32}} },
			func(x *three) { x.a.Days = []Day{{Moves: 34}, {Moves: 33}, {Moves: 33}} }},
		{"stretch", func(x *three) { x.a.Facts.Stretch.Seconds = 3600 }, func(x *three) { x.a.Facts.Stretch.Seconds = 3599 }},
		{"hour", func(x *three) {}, nil},
		{"weekend", func(x *three) { x.b = picked(); x.a.Facts.WeekendPct = 15 }, func(x *three) { x.b = picked(); x.a.Facts.WeekendPct = 14 }},
		{"weekend", func(x *three) { x.b = picked(); x.b.Facts.WeekendPct, x.a.Facts.WeekendPct = 10, 20 },
			func(x *three) { x.b = picked(); x.b.Facts.WeekendPct, x.a.Facts.WeekendPct = 11, 21 }},
		{"late", func(x *three) { x.a.Facts.Late = true }, func(x *three) {}},
		{"share", func(x *three) { x.a.Projects = projects([]int{100, 10}, nil) }, func(x *three) { x.a.Projects = projects([]int{100}, nil) }},
		{"climb", func(x *three) { x.b = picked(); x.a.Projects = projects([]int{100, 90}, []int{5, 6}) },
			func(x *three) { x.b = picked(); x.a.Projects = projects([]int{100, 90}, []int{6, 6}) }},
		{"climb", func(x *three) { x.b = picked(); x.a.Projects = projects([]int{100}, []int{0}) },
			func(x *three) { x.a.Projects = projects([]int{100}, []int{0}) }},
		{"many", func(x *three) { x.a.Projects = projects([]int{20, 20, 20, 20}, nil) },
			func(x *three) { x.a.Projects = projects([]int{20, 20, 20, 19}, nil) }},
		{"comeback", func(x *three) {
			x.b, x.older = picked(), []*Wrapped{picked()}
			x.older[0].Projects = projects([]int{9}, nil)
			x.a.Projects = projects([]int{50}, []int{0})
		}, func(x *three) {
			x.b, x.older = picked(), []*Wrapped{picked()}
			x.older[0].Projects = projects([]int{9}, nil)
			x.a.Projects = projects([]int{49}, []int{0})
		}},
		{"comeback", func(x *three) {
			x.b, x.older = picked(), []*Wrapped{picked()}
			x.older[0].Projects = projects([]int{9}, nil)
			x.a.Projects = projects([]int{50}, []int{0})
		}, func(x *three) { x.b = picked(); x.a.Projects = projects([]int{50}, []int{0}) }},
		{"team", func(x *three) { x.a.Subagents.Runs = 5 }, func(x *three) { x.a.Subagents.Runs = 4 }},
		{"parallel", func(x *three) { x.a.Facts.Peak = &Peak{Helpers: 3} }, func(x *three) { x.a.Facts.Peak = &Peak{Helpers: 2} }},
		{"helpers", func(x *three) { x.a.Facts.HelpersPct = 30 }, func(x *three) { x.a.Facts.HelpersPct = 29 }},
		{"receipt", func(x *three) { money(*x, 10, 10) }, func(x *three) {}},
		{"receipt", func(x *three) { money(*x, 10, 1) }, func(x *three) { money(*x, 10, 0) }},
		{"priciest", func(x *three) { money(*x, 10, 10); x.a.Facts.Questions = []float64{1} },
			func(x *three) { money(*x, 10, 10); x.a.Facts.Questions = []float64{0.99} }},
		{"change", func(x *three) { money(*x, 14, 10); x.b = picked(); x.b.Usage = &Usage{CostUSD: 10} },
			func(x *three) { money(*x, 13.9, 10); x.b = picked(); x.b.Usage = &Usage{CostUSD: 10} }},
		{"change", func(x *three) { money(*x, 10, 10); x.b = picked(); x.b.Usage = &Usage{CostUSD: 14} },
			func(x *three) { money(*x, 10, 10); x.b = picked() }},
		{"model", func(x *three) { money(*x, 100, 10); x.a.Facts.NewModels = []ModelCost{{"claude-x-9", 5}} },
			func(x *three) { money(*x, 100, 10); x.a.Facts.NewModels = []ModelCost{{"claude-x-9", 4.9}} }},
		{"model", func(x *three) { money(*x, 100, 10); x.a.Facts.NewModels = []ModelCost{{"a", 1}, {"b", 50}} },
			func(x *three) { money(*x, 100, 10) }},
		{"falls", func(x *three) { x.a.Facts.Recovered = strings.Repeat("0", 20) },
			func(x *three) { x.a.Facts.Recovered = strings.Repeat("1", 19) }},
		{"clean", func(x *three) { x.a.Moves = 20 }, func(x *three) { x.a.Moves = 19 }},
		{"streak", func(x *three) { x.a.Facts.Streak = 100 }, func(x *three) { x.a.Facts.Streak = 99 }},
		{"streak", func(x *three) { x.a.Facts.Streak = 100 }, func(x *three) { x.a.Facts.Streak, x.a.Moves = 100, 19 }},
		{"film", func(x *three) { x.b = picked(); x.b.Behind.Screenshots, x.a.Behind.Screenshots = 50, 100 },
			func(x *three) { x.b = picked(); x.b.Behind.Screenshots, x.a.Behind.Screenshots = 51, 101 }},
		{"film", func(x *three) { x.b = picked(); x.a.Behind.Screenshots = 100 }, func(x *three) { x.b = picked(); x.a.Behind.Screenshots = 99 }},
		{"book", func(x *three) { x.a.Behind.Lines = 5000 }, func(x *three) { x.a.Behind.Lines = 4999 }},
		{"sites", func(x *three) { x.b = picked(); x.a.Facts.Sites = 10 }, func(x *three) { x.b = picked(); x.a.Facts.Sites = 9 }},
		{"sites", func(x *three) { x.b = picked(); x.b.Facts.Sites, x.a.Facts.Sites = 10, 20 },
			func(x *three) { x.b = picked(); x.b.Facts.Sites, x.a.Facts.Sites = 10, 19 }},
		{"tools", func(x *three) { x.b = picked(); x.a.Facts.NewTools = 20 }, func(x *three) { x.b = picked(); x.a.Facts.NewTools = 19 }},
		{"tools", func(x *three) { x.b = picked(); x.b.Facts.NewTools, x.a.Facts.NewTools = 15, 30 },
			func(x *three) { x.b = picked(); x.b.Facts.NewTools, x.a.Facts.NewTools = 15, 29 }},
		{"biggest", func(x *three) { two(x, func(*Wrapped) {}); x.a.Moves = 201 }, func(x *three) { two(x, func(*Wrapped) {}) }},
	}
	covered := map[string]bool{}
	for i, c := range cases {
		covered[c.id] = true
		for want, set := range map[bool]func(*three){true: c.yes, false: c.no} {
			if set == nil {
				continue
			}
			x := three{a: picked()}
			set(&x)
			if got := slices.Contains(told(x), c.id); got != want {
				t.Errorf("case %d: %s told = %v, want %v", i, c.id, got, want)
			}
		}
	}
	if len(covered) != 33 { // 32 cards, clock counted twice
		t.Errorf("%d tellings covered", len(covered))
	}
	if got := told(three{a: picked()}); !reflect.DeepEqual(got, []string{"mix", "hour", "clean"}) {
		t.Errorf("a quiet week tells %v", got)
	}
}

// The tiers that depend on the week before.
func TestTiers(t *testing.T) {
	tier := func(x three, id string) int {
		for _, list := range tell(x.a, x.b, x.older) {
			for _, t := range list {
				if t.id == id {
					return t.tier
				}
			}
		}
		return -1
	}
	a, b := picked(), picked()
	a.Subagents.Runs, b.Subagents.Runs = 10, 6
	a.Facts.HelpersPct, b.Facts.HelpersPct = 40, 21
	a.Facts.Streak, a.Facts.Stretch.Seconds = 100, 7200
	a.Projects = projects([]int{120, 80}, nil)
	x := three{a: a, b: b, older: []*Wrapped{b}}
	for id, want := range map[string]int{"team": 1, "helpers": 1, "streak": 3, "stretch": 2, "share": 2} {
		if got := tier(x, id); got != want {
			t.Errorf("%s tier = %d, want %d", id, got, want)
		}
	}
	b.Subagents.Runs, b.Facts.HelpersPct, b.Facts.Streak = 5, 20, 100
	a.Facts.Stretch.Seconds, a.Projects = 7199, projects([]int{119, 81}, nil)
	for id, want := range map[string]int{"team": 2, "helpers": 3, "streak": 2, "stretch": 1, "share": 1} {
		if got := tier(x, id); got != want {
			t.Errorf("%s tier = %d, want %d", id, got, want)
		}
	}
}

func TestChoose(t *testing.T) {
	shown := func(ids ...string) map[string]bool {
		m := map[string]bool{}
		for _, id := range ids {
			m[id] = true
		}
		return m
	}
	stretch := picked() // time: stretch (1), hour (0)
	stretch.Facts.Stretch.Seconds = 3600
	late := picked()
	late.Facts.Late = true
	evened := picked() // time: day (2), stretch (2)
	evened.Days = []Day{{Moves: 100}, {Moves: 100}}
	evened.Facts.Stretch.Seconds = 7200

	cases := []struct {
		name  string
		a     *Wrapped
		shown []map[string]bool
		want  []string
	}{
		{"no memory", stretch, nil, []string{"mix", "stretch", "clean"}},
		{"a tie goes to the first", evened, nil, []string{"mix", "day", "clean"}},
		{"never two weeks running", stretch, []map[string]bool{shown("mix", "stretch", "clean")}, []string{"hour"}},
		{"unless it is a record", late, []map[string]bool{shown("late")}, []string{"mix", "late", "clean"}},
		{"two weeks ago costs one", stretch, []map[string]bool{shown("stretch"), shown()}, []string{"mix", "hour", "clean"}},
		{"new beats seen", evened, []map[string]bool{shown("day"), shown(), shown()}, []string{"mix", "stretch", "clean"}},
	}
	for _, c := range cases {
		if got := choose(c.a, nil, nil, c.shown); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}

// Eight topics have something to say; the weakest goes and the rest keep topic order.
func TestSevenTopics(t *testing.T) {
	a, b := picked(), picked()
	a.Facts.Leash = make([]int, 40)                                // message 2
	a.Facts.Late = true                                            // time 4
	a.Projects = projects([]int{150, 50}, []int{1, 2})             // projects climb 3
	a.Subagents.Runs = 5                                           // crew 1
	a.Usage, a.Facts.Questions = &Usage{CostUSD: 10}, []float64{5} // money 3
	a.Behind.Lines = 5000                                          // odd 4
	a.NightPct = 10                                                // clock+ (3)
	got := choose(a, b, nil, nil)
	want := []string{"leash", "mix", "late", "climb", "team", "priciest", "book"}
	if !reflect.DeepEqual(got, want) { // falls (clean, 1) ties with mix and team and is last
		t.Errorf("chosen = %v, want %v", got, want)
	}
	a.Facts.Late = false
	a.Before = b
	cards := cardsFor(a, choose(a, b, nil, nil))
	want = []string{"cover", "leash", "mix", "clock", "climb", "team", "priciest", "book", "versus", "ending"}
	if !reflect.DeepEqual(cards, want) {
		t.Errorf("cards = %v, want %v", cards, want)
	}
	a.Partial = true
	if got := cardsFor(a, nil); !reflect.DeepEqual(got, []string{"cover", "ending"}) {
		t.Errorf("partial = %v", got)
	}
}

func TestIsFull(t *testing.T) {
	cases := []struct {
		moves, a, b int
		want        bool
	}{{100, 99, 1, true}, {99, 98, 1, false}, {100, 100, 0, false}}
	for _, c := range cases {
		w := &Wrapped{Moves: c.moves, Days: []Day{{Moves: c.a}, {Moves: c.b}}}
		if got := isFull(w); got != c.want {
			t.Errorf("%+v: full = %v", c, got)
		}
	}
}

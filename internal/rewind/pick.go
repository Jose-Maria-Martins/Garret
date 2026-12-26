package rewind

import (
	"slices"
	"sort"
	"strings"
)

// Which cards a week gets. Each topic has several tellings; the week shows at most one
// per topic, and the memory of what earlier weeks showed keeps them from repeating.

// telling is one way to tell a topic, and how much of a story it is.
type telling struct {
	id   string
	tier int
}

// The topics, in the order their cards are shown.
const (
	topicMessage = iota
	topicWork
	topicTime
	topicProjects
	topicCrew
	topicMoney
	topicFalls
	topicOdd
	topics
)

// maxTopics is how many topic cards a week shows.
const maxTopics = 7

// isFull says whether a week has enough in it to be compared with and remembered.
func isFull(w *Wrapped) bool {
	days := 0
	for _, d := range w.Days {
		if d.Moves > 0 {
			days++
		}
	}
	return w.Moves >= 100 && days >= 2
}

// mixOf is the share of each sort of move, out of 100, in the order commands, reading,
// writing, web, connected tools.
func mixOf(w *Wrapped) (mix [5]float64) {
	if w.Moves == 0 {
		return
	}
	for i, c := range "crwbt" {
		n := strings.Count(w.Facts.Marks, string(c)) + strings.Count(w.Facts.Marks, strings.ToUpper(string(c)))
		mix[i] = float64(n) * 100 / float64(w.Moves)
	}
	return
}

// count is the number of moves of one letter of Marks, failed ones included.
func count(w *Wrapped, letter string) int {
	return strings.Count(w.Facts.Marks, letter) + strings.Count(w.Facts.Marks, strings.ToUpper(letter))
}

// perQuestion is the cost per message; false without telemetry or messages.
func perQuestion(w *Wrapped) (float64, bool) {
	if w == nil || w.Usage == nil || w.Prompts == 0 {
		return 0, false
	}
	return w.Usage.CostUSD / float64(w.Prompts), true
}

// tell lists every telling that is true of week a. b is the week before when it is a
// full one, or nil. older is every full week before a, oldest first.
func tell(a, b *Wrapped, older []*Wrapped) (out [topics][]telling) {
	add := func(topic int, id string, tier int) { out[topic] = append(out[topic], telling{id, tier}) }
	f := a.Facts
	// record says whether a is above every one of at least min earlier weeks.
	record := func(of func(*Wrapped) int, min int) bool {
		if len(older) < min {
			return false
		}
		for _, o := range older {
			if of(a) <= of(o) {
				return false
			}
		}
		return true
	}

	// message
	if a.Prompts > 0 {
		n := len(f.Leash)
		if n >= 40 {
			add(topicMessage, "leash", 2)
		}
		if record(func(w *Wrapped) int { return len(w.Facts.Leash) }, 2) {
			add(topicMessage, "record", 4)
		}
		if a.Prompts >= 20 && n >= 15*f.Median {
			add(topicMessage, "skyline", 2)
		}
		if record(func(w *Wrapped) int { return w.Facts.Sprint.Moves }, 2) {
			add(topicMessage, "sprint", 3)
		}
	}

	// work
	mix := mixOf(a)
	add(topicWork, "mix", 1)
	if b != nil {
		last := mixOf(b)
		up, down := -100.0, 100.0
		for i := range mix {
			up, down = max(up, mix[i]-last[i]), min(down, mix[i]-last[i])
		}
		if up >= 8 {
			add(topicWork, "shift", 3)
		}
	}
	if r, w := count(a, "r"), count(a, "w"); w >= 10 && r >= 2*w {
		add(topicWork, "ratio", 2)
	}

	// time
	if b != nil {
		if d := a.NightPct - b.NightPct; d >= 8 {
			add(topicTime, "clock+", 3)
		} else if d <= -8 {
			add(topicTime, "clock-", 3)
		}
	}
	most, days := 0, 0
	for _, d := range a.Days {
		most, days = max(most, d.Moves), days+d.Moves
	}
	if days > 0 && float64(most)/float64(days) >= .35 {
		add(topicTime, "day", 2)
	}
	if s := f.Stretch.Seconds; s >= 7200 {
		add(topicTime, "stretch", 2)
	} else if s >= 3600 {
		add(topicTime, "stretch", 1)
	}
	add(topicTime, "hour", 0)
	if b != nil && f.WeekendPct >= 15 && f.WeekendPct >= 2*b.Facts.WeekendPct {
		add(topicTime, "weekend", 3)
	}
	if f.Late {
		add(topicTime, "late", 4)
	}

	// projects
	pr := a.Projects
	if len(pr) > 1 {
		if float64(pr[0].Moves)/float64(a.Moves) >= .6 {
			add(topicProjects, "share", 2)
		} else {
			add(topicProjects, "share", 1)
		}
	}
	if b != nil && len(pr) > 0 && pr[0].LastMoves != nil {
		was := *pr[0].LastMoves
		passed := was == 0
		for _, p := range pr[1:] {
			passed = passed || p.LastMoves != nil && was < *p.LastMoves
		}
		if passed {
			add(topicProjects, "climb", 3)
		}
	}
	busy := 0
	for _, p := range pr {
		if p.Moves >= 20 {
			busy++
		}
	}
	if busy >= 4 {
		add(topicProjects, "many", 1)
	}
	if b != nil {
		// One of the three biggest was quiet last week and had been worked on before.
		back := slices.ContainsFunc(pr[:min(len(pr), 3)], func(p Project) bool {
			if p.LastMoves == nil || *p.LastMoves != 0 || p.Moves < 50 {
				return false
			}
			return slices.ContainsFunc(older, func(o *Wrapped) bool {
				return slices.ContainsFunc(o.Projects, func(q Project) bool { return q.key == p.key })
			})
		})
		if back {
			add(topicProjects, "comeback", 3)
		}
	}

	// crew
	if runs := a.Subagents.Runs; runs >= 5 {
		if b == nil || runs < 2*b.Subagents.Runs {
			add(topicCrew, "team", 1)
		} else {
			add(topicCrew, "team", 2)
		}
	}
	if f.Peak != nil && f.Peak.Helpers >= 3 {
		add(topicCrew, "parallel", 4)
	}
	if f.HelpersPct >= 30 {
		if b != nil && f.HelpersPct >= 2*b.Facts.HelpersPct {
			add(topicCrew, "helpers", 3)
		} else {
			add(topicCrew, "helpers", 1)
		}
	}

	// money
	if q, ok := perQuestion(a); ok {
		cost := a.Usage.CostUSD
		add(topicMoney, "receipt", 1)
		if len(f.Questions) > 0 && cost > 0 && f.Questions[0]/cost >= .1 {
			add(topicMoney, "priciest", 3)
		}
		if last, ok := perQuestion(b); ok && (q >= 1.4*last || last >= 1.4*q) {
			add(topicMoney, "change", 3)
		}
		if len(f.NewModels) > 0 {
			top := f.NewModels[0].CostUSD
			for _, m := range f.NewModels[1:] {
				top = max(top, m.CostUSD)
			}
			if top >= .05*cost {
				add(topicMoney, "model", 4)
			}
		}
	}

	// falls
	if a.Moves >= 20 {
		if len(f.Recovered) >= 20 {
			add(topicFalls, "falls", 2)
		}
		add(topicFalls, "clean", 1)
		if f.Streak >= 100 {
			if record(func(w *Wrapped) int { return w.Facts.Streak }, 1) {
				add(topicFalls, "streak", 3)
			} else {
				add(topicFalls, "streak", 2)
			}
		}
	}

	// odd
	if shots := a.Behind.Screenshots; shots >= 100 && b != nil && shots >= 2*b.Behind.Screenshots {
		add(topicOdd, "film", 4)
	}
	if a.Behind.Lines >= 5000 {
		add(topicOdd, "book", 4)
	}
	if b != nil && f.Sites >= 10 && f.Sites >= 2*b.Facts.Sites {
		add(topicOdd, "sites", 2)
	}
	if b != nil && f.NewTools >= 20 && f.NewTools >= 2*b.Facts.NewTools {
		add(topicOdd, "tools", 3)
	}
	if record(func(w *Wrapped) int { return w.Moves }, 2) {
		add(topicOdd, "biggest", 4)
	}
	return out
}

// choose picks the tellings a week shows, in topic order. shown is what each full week
// before it showed, oldest first.
func choose(a, b *Wrapped, older []*Wrapped, shown []map[string]bool) []string {
	// ago says whether id was shown in the nth full week back.
	ago := func(id string, n int) bool { return len(shown) >= n && shown[len(shown)-n][id] }
	type pick struct {
		id    string
		topic int
		score float64
	}
	var picks []pick
	for topic, list := range tell(a, b, older) {
		best := pick{topic: topic}
		for _, t := range list {
			// Never the same telling two weeks running, unless it is a record.
			if ago(t.id, 1) && t.tier < 4 {
				continue
			}
			score := float64(t.tier)
			if len(shown) > 0 && !slices.ContainsFunc(shown, func(s map[string]bool) bool { return s[t.id] }) {
				score += .5
			}
			if ago(t.id, 1) {
				score -= 2
			}
			if ago(t.id, 2) {
				score--
			}
			if best.id == "" || score > best.score {
				best.id, best.score = t.id, score
			}
		}
		if best.id != "" {
			picks = append(picks, best)
		}
	}
	sort.SliceStable(picks, func(i, j int) bool { return picks[i].score > picks[j].score })
	picks = picks[:min(len(picks), maxTopics)]
	sort.Slice(picks, func(i, j int) bool { return picks[i].topic < picks[j].topic })
	out := []string{}
	for _, p := range picks {
		out = append(out, p.id)
	}
	return out
}

// cardsFor lists the card ids of a week: the cover, its chosen tellings, the comparison
// with the week before, and the ending.
func cardsFor(w *Wrapped, chosen []string) []string {
	out := []string{"cover"}
	if w.Moves > 0 {
		for _, id := range chosen {
			// The two clock tellings are one card.
			out = append(out, strings.TrimRight(id, "+-"))
		}
		if w.Before != nil && !w.Partial {
			out = append(out, "versus")
		}
	}
	return append(out, "ending")
}

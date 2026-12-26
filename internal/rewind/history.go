package rewind

import (
	"slices"
	"sync"
	"time"

	"github.com/Jose-Maria-Martins/Garret/internal/record"
	"github.com/Jose-Maria-Martins/Garret/internal/store"
)

// Earlier is a full week before the one shown.
type Earlier struct {
	From   string `json:"from"`
	Moves  int    `json:"moves"`
	Leash  int    `json:"leash"`
	Sprint int    `json:"sprint"`
}

// A week's cards depend on what every week before it showed, so each call needs all of
// them. Finished weeks are kept here: one lock, no eviction. The stamp in the key makes
// a rebuilt or pruned week be read again.
var (
	cacheMu sync.Mutex
	cache   = map[cacheKey]*Wrapped{}
)

type cacheKey struct {
	st    *store.Store
	week  string
	stamp store.Stamp
}

// reader reads weeks for one call to Week.
type reader struct {
	st            *store.Store
	now           time.Time
	folders       map[string]string
	tools, models map[string]time.Time // when each was first used
}

func newReader(st *store.Store, now time.Time) (*reader, error) {
	r := &reader{st: st, now: now}
	var err error
	if r.folders, err = record.Folders(st); err != nil {
		return nil, err
	}
	if r.tools, err = st.FirstToolUses(); err != nil {
		return nil, err
	}
	r.models, err = st.FirstModelUses()
	return r, err
}

// week is the week that starts at mon, without anything that compares it with another
// week. The caller may change what it returns.
func (r *reader) week(mon time.Time) (*Wrapped, error) {
	next := mon.AddDate(0, 0, 7)
	stamp, err := r.st.StampBetween(mon, next)
	if err != nil {
		return nil, err
	}
	key := cacheKey{r.st, weekName(mon), stamp}
	kept := cache[key]
	if kept == nil {
		if kept, err = load(r.st, mon, r.folders); err != nil {
			return nil, err
		}
		if !r.now.Before(next) {
			cache[key] = kept
		}
	}

	w, f := *kept, *kept.Facts
	w.Facts, w.Projects = &f, slices.Clone(kept.Projects)
	w.Partial = r.now.Before(next)

	// What is new depends on the whole record before the week, so it is not kept.
	for _, t := range f.toolNames {
		if !r.tools[t].Before(mon) {
			f.NewTools++
		}
	}
	old := false
	for _, at := range r.models {
		old = old || at.Before(mon)
	}
	if old && w.Usage != nil {
		for _, m := range w.Usage.Models {
			if !r.models[m.Model].Before(mon) {
				f.NewModels = append(f.NewModels, m)
			}
		}
	}
	return &w, nil
}

// compare fills in what w says about the weeks before it and returns the tellings that
// were chosen for it. prev is the calendar week before, full the full weeks before w and
// shown what each of those showed.
func compare(w, prev *Wrapped, full []*Wrapped, shown []map[string]bool) []string {
	w.VsLastWeek = versus(w, prev)
	w.Earlier = []Earlier{}
	for _, o := range full {
		w.Earlier = append(w.Earlier, Earlier{From: o.From, Moves: o.Moves, Leash: len(o.Facts.Leash), Sprint: o.Facts.Sprint.Moves})
	}
	for i := range w.Projects {
		p := &w.Projects[i]
		p.History = []int{}
		for _, o := range full {
			p.History = append(p.History, o.projects[p.key])
		}
		p.History = append(p.History, p.Moves)
	}
	var b *Wrapped
	if isFull(prev) {
		before := *prev
		before.Before, before.Earlier, before.Cards = nil, []Earlier{}, []string{}
		w.Before = &before
		w.Personality.Again = before.Personality.ID == w.Personality.ID
		b = prev
	}
	chosen := choose(w, b, full, shown)
	w.Cards = cardsFor(w, chosen)
	return chosen
}

// story is the week that starts at mon, told with every week before it in mind. It goes
// through them from the first one, so a week always shows the same cards.
func (r *reader) story(mon, first time.Time) (*Wrapped, error) {
	var full []*Wrapped
	var shown []map[string]bool
	start := mon
	if !first.IsZero() && first.Before(mon) {
		start = mondayOf(first)
	}
	prev, err := r.week(start.AddDate(0, 0, -7))
	if err != nil {
		return nil, err
	}
	// Weeks after the current one are empty: there is no need to go through them.
	for m := start; m.Before(mon) && !m.After(r.now); m = m.AddDate(0, 0, 7) {
		w, err := r.week(m)
		if err != nil {
			return nil, err
		}
		chosen := compare(w, prev, full, shown)
		if isFull(w) {
			ids := map[string]bool{}
			for _, id := range chosen {
				ids[id] = true
			}
			full, shown = append(full, w), append(shown, ids)
		}
		prev = w
	}
	if last := mon.AddDate(0, 0, -7); prev.From != last.Format("2006-01-02") {
		if prev, err = r.week(last); err != nil {
			return nil, err
		}
	}
	w, err := r.week(mon)
	if err != nil {
		return nil, err
	}
	compare(w, prev, full, shown)
	return w, nil
}

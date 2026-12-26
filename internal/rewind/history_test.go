package rewind

import (
	"encoding/json"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/Jose-Maria-Martins/Garret/internal/store"
	"github.com/Jose-Maria-Martins/Garret/internal/telemetry"
)

// fill records n shell moves after a message, split over the Monday and Tuesday of a week.
func fill(t *testing.T, st *store.Store, mon time.Time, tool string, n int) {
	t.Helper()
	for d := range 2 {
		at := mon.AddDate(0, 0, d).Add(9 * time.Hour)
		event(t, st, at, "s", `C:\Code\App`, "none", "prompt", "", "hi", "", nil)
		for i := range (n + 1 - d) / 2 {
			event(t, st, at.Add(time.Duration(i+1)*time.Second), "s", `C:\Code\App`, "after", "shell", tool, "ls", "", nil)
		}
	}
}

func get(t *testing.T, st *store.Store, week string, now time.Time) *Wrapped {
	t.Helper()
	w, err := Week(st, week, now)
	if err != nil {
		t.Fatal(err)
	}
	return w
}

func TestStory(t *testing.T) {
	st := newStore(t)
	week := func(n int) time.Time { return monday.AddDate(0, 0, 7*(n-48)) }
	fill(t, st, week(45), "Bash", 100)
	fill(t, st, week(46), "Bash", 120)
	fill(t, st, week(47), "Bash", 99) // not full
	fill(t, st, week(48), "Bash", 200)
	fill(t, st, week(49), "Other", 110)
	now := week(52)

	w := get(t, st, "2026-W48", now)
	if w.Before != nil {
		t.Errorf("a week that is not full is the week before: %+v", w.Before.Week)
	}
	if w.VsLastWeek == nil || w.VsLastWeek.Moves != [2]int{200, 99} {
		t.Errorf("versus = %+v", w.VsLastWeek)
	}
	want := []Earlier{{"2026-11-02", 100, 50, 50}, {"2026-11-09", 120, 60, 60}}
	if !reflect.DeepEqual(w.Earlier, want) {
		t.Errorf("earlier = %+v, want %+v", w.Earlier, want)
	}
	if !reflect.DeepEqual(w.Projects[0].History, []int{100, 120, 200}) || *w.Projects[0].LastMoves != 99 {
		t.Errorf("project = %+v", w.Projects[0])
	}
	if slices.Contains(w.Cards, "versus") || w.Cards[0] != "cover" || w.Cards[len(w.Cards)-1] != "ending" || w.Personality.Again {
		t.Errorf("cards %v again %v", w.Cards, w.Personality.Again)
	}

	next := get(t, st, "2026-W49", now)
	b := next.Before
	if b == nil || b.Week != "2026-W48" || b.Before != nil || len(b.Earlier) != 0 || len(b.Cards) != 0 || b.Facts == nil ||
		!reflect.DeepEqual(b.Projects[0].History, []int{100, 120, 200}) {
		t.Fatalf("before = %+v", b)
	}
	if next.Cards[len(next.Cards)-2] != "versus" || !next.Personality.Again || next.Facts.NewTools != 1 {
		t.Errorf("cards %v again %v new tools %d", next.Cards, next.Personality.Again, next.Facts.NewTools)
	}
	// No telemetry: no money card.
	for _, id := range []string{"receipt", "priciest", "change", "model"} {
		if slices.Contains(next.Cards, id) {
			t.Errorf("%s without telemetry", id)
		}
	}

	// The same past week tells the same story, asked again and after later events.
	first := asJSON(t, w)
	if again := asJSON(t, get(t, st, "2026-W48", now)); again != first {
		t.Errorf("asked twice:\n%s\n%s", first, again)
	}
	cards := slices.Clone(next.Cards)
	fill(t, st, week(50), "New", 500)
	later := get(t, st, "2026-W48", now)
	if later.Next != "2026-W49" || asJSON(t, later) != first {
		t.Errorf("after later events:\n%s\n%s", first, asJSON(t, later))
	}
	if got := get(t, st, "2026-W49", now).Cards; !reflect.DeepEqual(got, cards) {
		t.Errorf("W49 cards = %v, were %v", got, cards)
	}

	// An event added to a finished week is noticed.
	event(t, st, week(48).Add(50*time.Hour), "s", `C:\Code\App`, "after", "shell", "Bash", "ls", "", nil)
	if got := get(t, st, "2026-W48", now).Moves; got != 201 {
		t.Errorf("moves after a late event = %d", got)
	}

	// The week in progress is never compared on a card.
	cur := get(t, st, "", week(50).Add(100*time.Hour))
	if !cur.Partial || cur.Before == nil || slices.Contains(cur.Cards, "versus") {
		t.Errorf("partial: before %v cards %v", cur.Before != nil, cur.Cards)
	}

	// A week with nothing in it.
	empty := get(t, st, "2026-W52", now)
	if !reflect.DeepEqual(empty.Cards, []string{"cover", "ending"}) || empty.Before != nil || empty.Facts == nil || len(empty.Earlier) != 5 {
		t.Errorf("empty: cards %v earlier %d", empty.Cards, len(empty.Earlier))
	}
}

// Models and tools are new against the whole record before the week, not only full weeks.
func TestNewModelsAndShownMemory(t *testing.T) {
	st := newStore(t)
	ask := func(at time.Time, prompt, model string, cost float64) {
		t.Helper()
		rec := telemetry.Record{TS: at, Name: telemetry.APIName, SessionID: "s", Service: "claude-code", Attrs: map[string]any{},
			API: &telemetry.APIRequest{Model: model, CostUSD: cost, PromptID: prompt, RequestID: prompt + model}}
		if err := st.InsertTelemetry(at, []telemetry.Record{rec}); err != nil {
			t.Fatal(err)
		}
	}
	prev := monday.AddDate(0, 0, -7)
	fill(t, st, prev, "Bash", 100)
	fill(t, st, monday, "Bash", 100)
	ask(monday.Add(time.Hour), "p1", "claude-new-2", 3)
	now := monday.AddDate(0, 0, 14)

	// No usage before the week: nothing is new.
	w := get(t, st, "2026-W48", now)
	if len(w.Facts.NewModels) != 0 || !reflect.DeepEqual(w.Facts.Questions, []float64{3}) || !slices.Contains(w.Cards, "receipt") && !slices.Contains(w.Cards, "priciest") {
		t.Errorf("first usage: %+v %v", w.Facts.NewModels, w.Cards)
	}
	ask(prev.Add(time.Hour), "p0", "claude-old-1", 1)
	w = get(t, st, "2026-W48", now)
	if !reflect.DeepEqual(w.Facts.NewModels, []ModelCost{{"claude-new-2", 3}}) || !slices.Contains(w.Cards, "model") {
		t.Errorf("new model: %+v %v", w.Facts.NewModels, w.Cards)
	}
	if w.Before == nil || w.Before.Usage == nil || w.Before.Facts.Questions[0] != 1 {
		t.Errorf("before = %+v", w.Before)
	}
	// The week before showed these, so this one does not.
	last := get(t, st, "2026-W47", now).Cards
	if !slices.Contains(last, "mix") || !slices.Contains(last, "streak") || slices.Contains(w.Cards, "mix") || slices.Contains(w.Cards, "streak") {
		t.Errorf("two weeks running: %v then %v", last, w.Cards)
	}
}

func asJSON(t *testing.T, w *Wrapped) string {
	t.Helper()
	c := *w
	c.Next = ""
	b, err := json.Marshal(c)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

package rewind

import (
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/Jose-Maria-Martins/Garret/internal/adapter"
	"github.com/Jose-Maria-Martins/Garret/internal/store"
)

func TestCommandWords(t *testing.T) {
	cases := []struct {
		cmd  string
		want []string
	}{
		{`cd x && go test ./...`, []string{"go"}},
		{`$env:Path = "C:\Program Files\Go\bin;" + $env:Path; go build`, []string{"go"}},
		{`& "C:\Users\Host\Desktop\Garret\garret.exe" stop`, []string{"garret"}},
		{`FOO=1 /usr/bin/python3 x.py`, []string{"python3"}},
		{`git status | head`, []string{"git", "head"}},
		{`echo "a && b" && ls`, []string{"ls"}},
		{`sudo apt install x || true`, []string{"apt"}},
		{`go vet ./... 2>&1 | tail -5`, []string{"go", "tail"}},
		{`if [ -f x ]; then cat x; fi`, []string{"cat"}},
		{`(cd a && make)`, []string{"make"}},
		{`Set-Location x; Get-ChildItem`, []string{"get-childitem"}},
		{"cat <<'EOF'\nnot a command\nEOF", []string{"cat"}},
		{"ls\npwd", []string{"ls", "pwd"}},
		{``, nil},
	}
	for _, c := range cases {
		if got := commandWords(c.cmd); !reflect.DeepEqual(got, c.want) {
			t.Errorf("commandWords(%q) = %v, want %v", c.cmd, got, c.want)
		}
	}
}

func TestIsWorkspace(t *testing.T) {
	for cwd, want := range map[string]bool{
		`C:\Code\proj`:           false,
		"/home/u/scratch-2026-1": false,
		`C:\X\scratch-workspaces\a\b\scratch-2026-01-02-abc123`:     true,
		`C:\X\scratch-workspaces\a\b\scratch-2026-01-02-abc123\web`: true,
	} {
		if got := isWorkspace(cwd); got != want {
			t.Errorf("isWorkspace(%q) = %v, want %v", cwd, got, want)
		}
	}
}

// Projects are grouped by where each chat started, as on the other pages.
func TestWeekProjects(t *testing.T) {
	st := newStore(t)
	n := 0
	moves := func(day int, sess, cwd string, count int) {
		for range count {
			n++
			event(t, st, time.Date(2026, 11, day, 10, 0, n, 0, time.Local), sess, cwd, "after", "shell", "Bash", "ls", "", nil)
		}
	}
	title := func(day int, sess, title string) {
		body := `{"hook_event_name":"UserPromptSubmit","session_id":"` + sess + `","session_title":"` + title + `"}`
		if _, err := st.InsertRaw("claude-code", time.Date(2026, 11, day, 9, 0, 0, 0, time.Local), []byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	const scratch = `C:\X\scratch-workspaces\a\scratch-2026-01-02-`
	moves(17, "app", `C:\Code\App`, 3) // the week before
	moves(24, "app", `C:\Code\App\web\ui`, 4)
	moves(24, "tree", `C:\Code\App\.claude\worktrees\x`, 2)
	moves(24, "map", scratch+"abc", 1)
	moves(24, "map", scratch+`abc\site`, 7)
	title(24, "map", "City map")
	moves(24, "other", scratch+"def", 5)
	moves(24, "one", "/a/one/site", 2)
	moves(24, "two", "/a/two/site", 1)

	w, err := Week(st, "2026-W48", time.Date(2026, 12, 2, 12, 0, 0, 0, time.Local))
	if err != nil {
		t.Fatal(err)
	}
	type row struct {
		folder      string
		chat        bool
		moves, last int
	}
	var got []row
	for _, p := range w.Projects {
		if p.LastMoves == nil {
			t.Fatalf("%s has no count for the week before", p.Folder)
		}
		got = append(got, row{p.Folder, p.Chat, p.Moves, *p.LastMoves})
	}
	want := []row{{"City map", true, 8, 0}, {"App", false, 6, 3}, {"Untitled chat", true, 5, 0}, {"one/site", false, 2, 0}, {"two/site", false, 1, 0}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("projects = %+v, want %+v", got, want)
	}
	if w.Projects[1].Sessions != 2 || w.Longest.Folder != "City map" {
		t.Errorf("sessions %d, longest %+v", w.Projects[1].Sessions, w.Longest)
	}
}

func TestLanguageOf(t *testing.T) {
	cases := map[string]string{
		`C:\a\b.GO`: "Go", "/x/y.mjs": "JavaScript", "a.jsx": "JavaScript", "a.tsx": "TypeScript",
		"a.py": "Python", "README.md": "Markdown", "a.h": "C", "a.cpp": "C++", "a.cs": "C#",
		"a.yml": "YAML", "a.yaml": "YAML", "a.ps1": "PowerShell", "a.txt": "Text", "a.ipynb": "",
		"Makefile": "", "a.tar.gz": "", "dir.go/file": "",
	}
	for in, want := range cases {
		if got := languageOf(in); got != want {
			t.Errorf("languageOf(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestPublicAndLocalDomains(t *testing.T) {
	public := map[string]bool{
		"github.com": true, "docs.python.org": true, "raw.githubusercontent.com": true, "pkg.go.dev": true,
		"yuekistimky.itch.io": false, "someone.github.io": false, "me.workers.dev": false, "x.pages.dev": false,
		"a.vercel.app": false, "b.netlify.app": false, "c.substack.com": false, "vercel.com": true,
		"example.org": false, "notgithub.com": false, "GitHub.com": true,
	}
	for d, want := range public {
		if got := isPublic(d); got != want {
			t.Errorf("isPublic(%q) = %v, want %v", d, got, want)
		}
	}
	for _, d := range []string{"127.0.0.1", "localhost", "app.localhost", "10.0.0.5", "192.168.1.2", "169.254.1.1", "::1", "172.16.0.1", "0.0.0.0"} {
		if !isLocalHost(d) {
			t.Errorf("isLocalHost(%q) = false", d)
		}
	}
	for _, d := range []string{"github.com", "8.8.8.8", "localhost.example.com"} {
		if isLocalHost(d) {
			t.Errorf("isLocalHost(%q) = true", d)
		}
	}
}

func TestGenres(t *testing.T) {
	cases := []struct {
		row  store.Row
		want string
		move bool
	}{
		{store.Row{Kind: "shell", ToolName: "Bash", Phase: "after"}, genreShell, true},
		{store.Row{Kind: "file_read", ToolName: "Read", Phase: "after"}, genreReading, true},
		{store.Row{Kind: "file_write", ToolName: "Edit", Phase: "failed"}, genreWriting, true},
		{store.Row{Kind: "web_fetch", ToolName: "WebFetch", Phase: "after"}, genreWeb, true},
		{store.Row{Kind: "web_search", ToolName: "WebSearch", Phase: "after"}, genreWeb, true},
		{store.Row{Kind: "mcp_call", ToolName: "mcp__gh__x", Target: "gh/x", Phase: "after"}, genreMCP, true},
		{store.Row{Kind: "mcp_call", ToolName: "mcp__ccd_session__x", Target: "ccd_session/x", Phase: "after"}, genreHouse, true},
		{store.Row{Kind: "subagent", ToolName: "Agent", Phase: "after"}, genreSubagents, true},
		{store.Row{Kind: "other", ToolName: "TodoWrite", Phase: "after"}, genreHouse, true},
		{store.Row{Kind: "shell", ToolName: "Bash", Phase: "before"}, genreShell, false},
		{store.Row{Kind: "subagent", ToolName: "", Phase: "after"}, genreSubagents, false},
		{store.Row{Kind: "prompt", Phase: "none"}, genreHouse, false},
	}
	for _, c := range cases {
		if got := genreOf(c.row); got != c.want {
			t.Errorf("genreOf(%+v) = %q, want %q", c.row, got, c.want)
		}
		if got := isMove(c.row); got != c.move {
			t.Errorf("isMove(%+v) = %v, want %v", c.row, got, c.move)
		}
	}
}

// week builds a Wrapped with the given genre counts; the rest is set by the caller.
func week(genres map[string]int) *Wrapped {
	w := &Wrapped{Genres: []Genre{}, Sites: Sites{Top: []Site{}}, Projects: []Project{}, Languages: []Language{},
		MCP: []MCP{}, Skills: []Skill{}, Subagents: Subagents{Types: []SubagentType{}}, activeSessions: 4}
	for _, name := range []string{genreShell, genreReading, genreWriting, genreWeb, genreMCP, genreSubagents} {
		if n := genres[name]; n > 0 {
			w.Genres = append(w.Genres, Genre{Name: name, Count: n})
			w.Moves += n
		}
	}
	if h := genres[genreHouse]; h > 0 {
		w.Moves += h
	}
	return w
}

func TestPersonalities(t *testing.T) {
	night := week(map[string]int{genreShell: 100})
	night.NightPct = 35

	delegator := week(map[string]int{genreShell: 100})
	delegator.Subagents = Subagents{Runs: 8, Types: []SubagentType{{Type: "implementer", Runs: 5}, {Type: "Plan", Runs: 3}}}

	tourist := week(map[string]int{genreWeb: 20, genreShell: 80})
	tourist.Sites = Sites{Top: []Site{{Domain: "a.com"}, {Domain: "b.com"}}, Other: 1}

	integrator := week(map[string]int{genreMCP: 30, genreShell: 70})
	integrator.MCP = []MCP{{Name: "Claude_Browser", Calls: 1043}}

	librarian := week(map[string]int{genreReading: 30, genreWriting: 10, genreShell: 60})

	operator := week(map[string]int{genreShell: 45, genreWriting: 55})

	sprinter := week(map[string]int{genreWriting: 100})
	sprinter.activeSessions = 3
	sprinter.Longest.ActiveMS = (4*60 + 12) * 60000

	builder := week(map[string]int{genreWriting: 100})
	builder.Behind = Behind{FilesWritten: 1043, Lines: 2336}

	cases := []struct {
		name string
		w    *Wrapped
		id   string
		mood string
		why  string
	}{
		{"night", night, "night", "night", "35% of its moves came after 22:00."},
		{"delegator", delegator, "delegator", "builder", "It handed 8 jobs to subagents. implementer took 5 of them."},
		{"tourist", tourist, "tourist", "quirky", "It made 20 trips to the web, across 3 sites."},
		{"integrator", integrator, "integrator", "quirky", "30% of its moves went through MCP. Claude_Browser alone took 1,043."},
		{"librarian", librarian, "librarian", "quirky", "It read 3 files for every one it wrote."},
		{"operator", operator, "operator", "builder", "Most of its moves were shell commands. 45 of 100, to be exact."},
		{"sprinter", sprinter, "sprinter", "builder", "Few sessions, long ones. The longest ran 4h 12m."},
		{"builder", builder, "builder", "builder", "It wrote 1,043 files and 2,336 lines this week."},
	}
	for _, c := range cases {
		got := personalityOf(c.w)
		if got.ID != c.id || got.Mood != c.mood || got.Reason != c.why {
			t.Errorf("%s: got %+v", c.name, got)
		}
	}

	// Just under each threshold falls through.
	almost := week(map[string]int{genreWeb: 19, genreShell: 81})
	if got := personalityOf(almost).ID; got != "operator" && got != "builder" {
		t.Errorf("19%% web = %s", got)
	}
	few := week(map[string]int{genreShell: 100})
	few.Subagents = Subagents{Runs: 7, Types: []SubagentType{{Type: "x", Runs: 7}}}
	few.NightPct = 34
	if got := personalityOf(few).ID; got != "operator" {
		t.Errorf("7 runs, 34%% night = %s, want operator", got)
	}
	many := week(map[string]int{genreShell: 100})
	many.activeSessions = 5
	many.Subagents = Subagents{Runs: 9, Types: []SubagentType{{Type: "x", Runs: 9}}}
	if got := personalityOf(many).ID; got != "operator" {
		t.Errorf("9 runs over 5 sessions (under 2 per session) = %s, want operator", got)
	}

	// Tie order: when two rules match, the earlier one wins.
	pair := func(name, want string, w *Wrapped) {
		t.Helper()
		if got := personalityOf(w).ID; got != want {
			t.Errorf("tie %s: got %s, want %s", name, got, want)
		}
	}
	a := week(map[string]int{genreShell: 100})
	a.NightPct = 50
	a.Subagents = Subagents{Runs: 20, Types: []SubagentType{{Type: "x", Runs: 20}}}
	pair("night over delegator", "night", a)

	b := week(map[string]int{genreWeb: 20, genreMCP: 30, genreHouse: 50})
	b.MCP = []MCP{{Name: "m", Calls: 30}}
	b.Subagents = Subagents{Runs: 20, Types: []SubagentType{{Type: "x", Runs: 20}}}
	pair("delegator over tourist", "delegator", b)
	b.Subagents = Subagents{}
	pair("tourist over integrator", "tourist", b)
	b.Genres[0].Count = 19
	b.Moves--
	b.Genres = b.Genres[1:]
	pair("integrator", "integrator", b)

	c := week(map[string]int{genreMCP: 30, genreReading: 30, genreWriting: 10, genreShell: 30})
	c.MCP = []MCP{{Name: "m", Calls: 30}}
	pair("integrator over librarian", "integrator", c)

	d := week(map[string]int{genreReading: 25, genreWriting: 8, genreShell: 45, genreHouse: 22})
	pair("librarian over operator", "librarian", d)

	e := week(map[string]int{genreShell: 45, genreHouse: 55})
	e.activeSessions, e.Longest.ActiveMS = 1, 5*3600000
	pair("operator over sprinter", "operator", e)
	e.Genres = nil
	pair("sprinter over builder", "sprinter", e)
	e.activeSessions = 4
	pair("four sessions is no sprint", "builder", e)
}

func TestCards(t *testing.T) {
	full := func() *Wrapped {
		w := week(map[string]int{genreShell: 40, genreReading: 30})
		w.Sites = Sites{Top: []Site{{Domain: "a.com"}, {Domain: "b.com"}}}
		w.Projects = []Project{{Folder: "A"}, {Folder: "B", Conversations: []Conversation{{Title: "x"}, {Title: "y"}}}}
		w.Languages = []Language{{Name: "Go", Files: 3}}
		w.Behind = Behind{FilesWritten: 3}
		w.commandTotal = 5
		w.MCP = []MCP{{Name: "m", Calls: 1}}
		w.Subagents = Subagents{Runs: 1, Types: []SubagentType{{Type: "x", Runs: 1}}}
		w.Usage = &Usage{}
		w.NightPct = 15
		w.VsLastWeek = &Versus{Moves: [2]int{70, 20}}
		w.Personality = Personality{ID: "builder"}
		return w
	}
	all := []string{"cover", "moves", "genres", "sites", "projects", "conversations", "languages", "commands", "tools", "crew", "bill", "behind", "busiest", "night", "versus", "personality", "wrap"}
	if got := cardsOf(full()); !reflect.DeepEqual(got, all) {
		t.Fatalf("all cards = %v", got)
	}

	// Each threshold: change one thing and one card goes.
	drop := map[string]func(*Wrapped){
		"genres":        func(w *Wrapped) { w.Genres = w.Genres[:1] },
		"sites":         func(w *Wrapped) { w.Sites.Top = w.Sites.Top[:1] },
		"projects":      func(w *Wrapped) { w.Projects = w.Projects[:1] },
		"conversations": func(w *Wrapped) { w.Projects[1].Conversations[1].Title = "" },
		"languages":     func(w *Wrapped) { w.Behind.FilesWritten = 2; w.Behind.Screenshots = 1 },
		"commands":      func(w *Wrapped) { w.commandTotal = 4 },
		"tools":         func(w *Wrapped) { w.MCP = []MCP{} },
		"crew":          func(w *Wrapped) { w.Subagents.Runs = 0 },
		"bill":          func(w *Wrapped) { w.Usage = nil },
		"behind":        func(w *Wrapped) { w.Behind = Behind{} },
		"busiest":       func(w *Wrapped) { w.Genres = w.Genres[:1]; w.Moves = 19 },
		"night":         func(w *Wrapped) { w.NightPct = 14 },
		"versus":        func(w *Wrapped) { w.VsLastWeek.Moves[1] = 19 },
	}
	for card, f := range drop {
		w := full()
		f(w)
		for _, id := range cardsOf(w) {
			if id == card {
				t.Errorf("%s stays when its threshold is missed", card)
			}
		}
	}
	// A skill alone is enough for tools; the night personality hides the night card.
	w := full()
	w.MCP, w.Skills = []MCP{}, []Skill{{Name: "s", Uses: 1}}
	w.Personality.ID = "night"
	got := cardsOf(w)
	has := func(id string) bool {
		for _, g := range got {
			if g == id {
				return true
			}
		}
		return false
	}
	if !has("tools") || has("night") {
		t.Errorf("skill-only tools / night personality: %v", got)
	}
}

func TestWeekStart(t *testing.T) {
	cases := []struct {
		in   string
		want time.Time
		err  bool
	}{
		{"2026-W48", time.Date(2026, 11, 23, 0, 0, 0, 0, time.Local), false},
		{"2026-W01", time.Date(2025, 12, 29, 0, 0, 0, 0, time.Local), false},
		{"2025-W01", time.Date(2024, 12, 30, 0, 0, 0, 0, time.Local), false},
		{"2020-W53", time.Date(2020, 12, 28, 0, 0, 0, 0, time.Local), false},
		{"2026-W53", time.Date(2026, 12, 28, 0, 0, 0, 0, time.Local), false}, // 2026 starts on a Thursday: 53 weeks
		{"2025-W53", time.Time{}, true},                                      // 2025 has 52
		{"2026-W00", time.Time{}, true},
		{"2026-W54", time.Time{}, true},
		{"2026-48", time.Time{}, true},
		{"2026-w48", time.Time{}, true},
		{"26-W48", time.Time{}, true},
		{"", time.Time{}, true},
		{"2026-W4", time.Time{}, true},
		{"nonsense", time.Time{}, true},
	}
	for _, c := range cases {
		got, err := weekStart(c.in)
		if c.err {
			if !errors.Is(err, ErrBadWeek) {
				t.Errorf("weekStart(%q) err = %v, want ErrBadWeek", c.in, err)
			}
			continue
		}
		if err != nil || !got.Equal(c.want) {
			t.Errorf("weekStart(%q) = %v, %v; want %v", c.in, got, err, c.want)
		}
	}
	if got := weekName(time.Date(2026, 11, 29, 23, 0, 0, 0, time.Local)); got != "2026-W48" {
		t.Errorf("weekName = %s", got)
	}
	if got := mondayOf(time.Date(2026, 11, 29, 23, 0, 0, 0, time.Local)); !got.Equal(time.Date(2026, 11, 23, 0, 0, 0, 0, time.Local)) {
		t.Errorf("mondayOf(Sunday) = %v", got)
	}
	if got := mondayOf(time.Date(2026, 11, 23, 0, 0, 0, 0, time.Local)); !got.Equal(time.Date(2026, 11, 23, 0, 0, 0, 0, time.Local)) {
		t.Errorf("mondayOf(Monday) = %v", got)
	}
}

func TestFormatting(t *testing.T) {
	for n, want := range map[int]string{0: "0", 999: "999", 1000: "1,000", 1043: "1,043", 1234567: "1,234,567", -1500: "-1,500"} {
		if got := commas(n); got != want {
			t.Errorf("commas(%d) = %q, want %q", n, got, want)
		}
	}
	for ms, want := range map[int64]string{0: "0m", 59000: "0m", 12 * 60000: "12m", (4*60 + 12) * 60000: "4h 12m", 60 * 60000: "1h 0m"} {
		if got := duration(ms); got != want {
			t.Errorf("duration(%d) = %q, want %q", ms, got, want)
		}
	}
}

func newStore(t *testing.T) *store.Store {
	t.Helper()
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return st
}

func event(t *testing.T, st *store.Store, ts time.Time, sess, cwd, phase, kind, tool, target, domain string, ok *bool) {
	t.Helper()
	id, err := st.InsertRaw("claude-code", ts, []byte("{}"))
	if err != nil {
		t.Fatal(err)
	}
	e := adapter.Event{TS: ts, Agent: "claude-code", SessionID: sess, Cwd: cwd, Phase: phase, Kind: kind, ToolName: tool, Target: target, Domain: domain, OK: ok}
	if err := st.InsertEvents(id, []adapter.Event{e}); err != nil {
		t.Fatal(err)
	}
}

func TestEmptyWeek(t *testing.T) {
	st := newStore(t)
	now := time.Date(2026, 12, 2, 12, 0, 0, 0, time.Local)
	w, err := Week(st, "2026-W48", now)
	if err != nil {
		t.Fatal(err)
	}
	if w.Week != "2026-W48" || w.From != "2026-11-23" || w.To != "2026-11-29" || w.Partial {
		t.Errorf("week header: %+v", w)
	}
	if !reflect.DeepEqual(w.Cards, []string{"cover", "personality", "wrap"}) {
		t.Errorf("cards = %v", w.Cards)
	}
	if w.Personality.ID != "builder" || w.Moves != 0 || w.Usage != nil || w.VsLastWeek != nil {
		t.Errorf("empty week: %+v", w)
	}
	if len(w.Hours) != 24 || len(w.Days) != 7 || w.Next != "2026-W49" || w.Prev != "" {
		t.Errorf("hours %d days %d next %q prev %q", len(w.Hours), len(w.Days), w.Next, w.Prev)
	}
	if w.Surfaces == nil || w.Genres == nil || w.Sites.Top == nil || w.Projects == nil || w.Languages == nil ||
		w.Commands == nil || w.MCP == nil || w.Skills == nil || w.Subagents.Types == nil {
		t.Errorf("a list is nil: %+v", w)
	}
	if _, err := Week(st, "2026-W99", now); !errors.Is(err, ErrBadWeek) {
		t.Errorf("bad week err = %v", err)
	}
	if cur, err := Week(st, "", now); err != nil || cur.Week != "2026-W49" || !cur.Partial || cur.Next != "" {
		t.Errorf("current week: %+v %v", cur, err)
	}
}

func TestWeekCountsMoves(t *testing.T) {
	st := newStore(t)
	at := func(day, h, m int) time.Time { return time.Date(2026, 11, day, h, m, 0, 0, time.Local) }
	no := false
	// Last week: 1 move, so there is data before the week and a Prev link.
	event(t, st, at(17, 10, 0), "old", `C:\x\Old`, "after", "shell", "Bash", "ls", "", nil)

	event(t, st, at(23, 9, 0), "s1", `C:\Users\Host\Garret`, "none", "prompt", "", "hello", "", nil)
	event(t, st, at(23, 9, 1), "s1", `C:\Users\Host\Garret`, "before", "shell", "Bash", "go test ./...", "", nil)
	event(t, st, at(23, 9, 2), "s1", `C:\Users\Host\Garret`, "after", "shell", "Bash", "go test ./... && git status", "", nil)
	event(t, st, at(23, 9, 3), "s1", `C:\Users\Host\Garret`, "failed", "file_write", "Write", "/g/a.go", "", &no)
	event(t, st, at(23, 9, 4), "s1", `C:\Users\Host\Garret`, "after", "file_write", "Write", "/g/a.go", "", nil)
	event(t, st, at(23, 9, 5), "s1", `C:\Users\Host\Garret`, "after", "web_fetch", "WebFetch", "github.com/x", "github.com", nil)
	event(t, st, at(23, 9, 6), "s1", `C:\Users\Host\Garret`, "after", "web_fetch", "WebFetch", "localhost:3000/", "localhost", nil)
	event(t, st, at(23, 9, 7), "s1", `C:\Users\Host\Garret`, "after", "mcp_call", "mcp__gh__get", "gh/get", "", nil)
	event(t, st, at(23, 9, 8), "s1", `C:\Users\Host\Garret`, "after", "mcp_call", "mcp__ccd_session__x", "ccd_session/x", "", nil)
	event(t, st, at(23, 9, 9), "s1", `C:\Users\Host\Garret`, "after", "other", "TodoWrite", "TodoWrite", "", nil)
	// A gap of an hour does not count as active time.
	event(t, st, at(23, 10, 9), "s1", `C:\Users\Host\Garret`, "after", "file_read", "Read", "/g/a.go", "", nil)
	// After dark, on the 24th.
	event(t, st, at(24, 23, 0), "s2", "/home/me/proj", "after", "shell", "Bash", "ls", "", nil)

	now := time.Date(2026, 11, 25, 12, 0, 0, 0, time.Local)
	w, err := Week(st, "", now)
	if err != nil {
		t.Fatal(err)
	}
	if w.Week != "2026-W48" || !w.Partial || w.Prev != "2026-W47" || w.Next != "" {
		t.Errorf("header: %s partial %v prev %q next %q", w.Week, w.Partial, w.Prev, w.Next)
	}
	// Moves: 2 shell, failed + after write, 2 web, 2 mcp, 1 todo, 1 read = 10.
	if w.Moves != 10 || w.Prompts != 1 || w.Sessions != 2 {
		t.Errorf("moves %d prompts %d sessions %d", w.Moves, w.Prompts, w.Sessions)
	}
	genres := map[string]int{}
	for _, g := range w.Genres {
		genres[g.Name] = g.Count
	}
	want := map[string]int{genreShell: 2, genreWriting: 2, genreWeb: 2, genreHouse: 2, genreMCP: 1, genreReading: 1}
	if !reflect.DeepEqual(genres, want) {
		t.Errorf("genres = %v, want %v", genres, want)
	}
	if w.Genres[0].Count != 2 || w.Genres[0].Pct != 20 {
		t.Errorf("top genre = %+v", w.Genres[0])
	}
	if len(w.Sites.Top) != 1 || w.Sites.Top[0].Domain != "github.com" || !w.Sites.Top[0].Public || w.Sites.TotalVisits != 1 {
		t.Errorf("sites = %+v", w.Sites)
	}
	if len(w.MCP) != 1 || w.MCP[0].Name != "gh" {
		t.Errorf("mcp = %+v", w.MCP)
	}
	if !reflect.DeepEqual(w.Commands, []Command{{"git", 1}, {"go", 1}, {"ls", 1}}) || w.commandTotal != 3 {
		t.Errorf("commands = %+v (%d)", w.Commands, w.commandTotal)
	}
	if w.Behind.FilesWritten != 1 || w.Behind.Failed != 1 {
		t.Errorf("behind = %+v", w.Behind)
	}
	if len(w.Languages) != 1 || w.Languages[0].Name != "Go" || w.Languages[0].Pct != 100 {
		t.Errorf("languages = %+v", w.Languages)
	}
	if w.Hours[9] != 8 || w.Hours[10] != 1 || w.Hours[23] != 1 || w.BusiestHour != 9 {
		t.Errorf("hours = %v busiest %d", w.Hours, w.BusiestHour)
	}
	if w.Days[0].Moves != 9 || w.Days[1].Moves != 1 || w.BusiestDay != "2026-11-23" {
		t.Errorf("days = %+v busiest %s", w.Days, w.BusiestDay)
	}
	if w.NightPct != 10 {
		t.Errorf("night pct = %d", w.NightPct)
	}
	// s1: 9:00 to 9:09 is 9 minutes, the hour gap is skipped.
	if w.Longest.Folder != "Garret" || w.Longest.ActiveMS != 9*60000 {
		t.Errorf("longest = %+v", w.Longest)
	}
	if len(w.Projects) != 2 || w.Projects[0].Folder != "Garret" || w.Projects[0].Moves != 9 || w.Projects[0].Sessions != 1 ||
		w.Projects[0].ActiveMS != 9*60000 || len(w.Projects[0].Conversations) != 1 || w.Projects[1].Folder != "proj" {
		t.Errorf("projects = %+v", w.Projects)
	}
	if w.ActiveMS != 9*60000 {
		t.Errorf("active = %d", w.ActiveMS)
	}
	if w.PerPrompt != 10 {
		t.Errorf("per prompt = %v", w.PerPrompt)
	}
	if w.VsLastWeek == nil || w.VsLastWeek.Moves != [2]int{10, 1} || w.VsLastWeek.Prompts != [2]int{1, 0} || w.VsLastWeek.ActiveMS != [2]int64{9 * 60000, 0} || w.VsLastWeek.NightPct != [2]int{10, 0} || !reflect.DeepEqual(w.VsLastWeek.LastDays, []int{0, 1, 0, 0, 0, 0, 0}) || w.VsLastWeek.CostUSD != nil {
		t.Errorf("vs last week = %+v", w.VsLastWeek)
	}
	if w.Personality.ID == "" || len(w.Cards) < 3 || w.Cards[0] != "cover" || w.Cards[len(w.Cards)-1] != "wrap" {
		t.Errorf("personality %+v cards %v", w.Personality, w.Cards)
	}
}

package rewind

import (
	"fmt"
	"io"
	"strings"
)

// WriteText prints the week as plain text, for `garret rewind`.
func WriteText(out io.Writer, w *Wrapped) {
	p := func(f string, a ...any) { fmt.Fprintf(out, f+"\n", a...) }
	partial := ""
	if w.Partial {
		partial = " (so far)"
	}
	p("Agents Wrapped, %s: %s to %s%s", w.Week, w.From, w.To, partial)
	if w.Moves == 0 {
		p("\nNothing recorded this week.")
	}

	surfaces := make([]string, 0, len(w.Surfaces))
	for _, s := range w.Surfaces {
		surfaces = append(surfaces, fmt.Sprintf("%s %d", s.Name, s.Sessions))
	}
	p("\nSessions: %d  (%s)", w.Sessions, orNone(strings.Join(surfaces, ", ")))
	p("Prompts: %d   Moves: %d   Moves per prompt: %.1f   Active time: %s", w.Prompts, w.Moves, w.PerPrompt, duration(w.ActiveMS))

	genres := make([]string, 0, len(w.Genres))
	for _, g := range w.Genres {
		genres = append(genres, fmt.Sprintf("%s %d (%d%%)", g.Name, g.Count, g.Pct))
	}
	p("Genres: %s", orNone(strings.Join(genres, ", ")))

	sites := make([]string, 0, len(w.Sites.Top))
	for _, s := range w.Sites.Top {
		sites = append(sites, fmt.Sprintf("%s %d", s.Domain, s.Visits))
	}
	p("Sites: %s   (%d visits, %d more sites)", orNone(strings.Join(sites, ", ")), w.Sites.TotalVisits, w.Sites.Other)

	projects := make([]string, 0, len(w.Projects))
	for _, pr := range w.Projects {
		projects = append(projects, fmt.Sprintf("%s %d moves, %d sessions, %s", pr.Folder, pr.Moves, pr.Sessions, duration(pr.ActiveMS)))
	}
	p("Projects: %s", orNone(strings.Join(projects, "; ")))

	langs := make([]string, 0, len(w.Languages))
	for _, l := range w.Languages {
		langs = append(langs, fmt.Sprintf("%s %d (%d%%)", l.Name, l.Files, l.Pct))
	}
	p("Languages: %s", orNone(strings.Join(langs, ", ")))

	cmds := make([]string, 0, len(w.Commands))
	for _, c := range w.Commands {
		cmds = append(cmds, fmt.Sprintf("%s %d", c.Name, c.Count))
	}
	p("Commands: %s", orNone(strings.Join(cmds, ", ")))

	mcp := make([]string, 0, len(w.MCP))
	for _, m := range w.MCP {
		mcp = append(mcp, fmt.Sprintf("%s %d", m.Name, m.Calls))
	}
	p("MCP servers: %s", orNone(strings.Join(mcp, ", ")))

	skills := make([]string, 0, len(w.Skills))
	for _, s := range w.Skills {
		skills = append(skills, fmt.Sprintf("%s %d", s.Name, s.Uses))
	}
	p("Skills: %s", orNone(strings.Join(skills, ", ")))

	subs := make([]string, 0, len(w.Subagents.Types))
	for _, s := range w.Subagents.Types {
		subs = append(subs, fmt.Sprintf("%s %d (%s)", s.Type, s.Runs, orNone(s.Model)))
	}
	p("Subagents: %d runs   %s", w.Subagents.Runs, strings.Join(subs, ", "))

	if u := w.Usage; u != nil {
		models := make([]string, 0, len(u.Models))
		for _, m := range u.Models {
			models = append(models, fmt.Sprintf("%s US$%.2f", m.Model, m.CostUSD))
		}
		p("Cost at API prices: US$%.2f   %.1fM tokens, %d%% from cache   %s", u.CostUSD, float64(u.Tokens)/1e6, u.CacheHitPct, strings.Join(models, ", "))
	} else {
		p("Cost at API prices: no telemetry")
	}
	b := w.Behind
	p("Behind the scenes: %d files written, %d lines, %d screenshots, %d failed calls", b.FilesWritten, b.Lines, b.Screenshots, b.Failed)
	if w.Moves > 0 {
		p("Busiest hour: %02d:00   Busiest day: %s   After 22:00: %d%%", w.BusiestHour, w.BusiestDay, w.NightPct)
	}
	if w.Longest.ActiveMS > 0 {
		p("Longest session: %s, %s", orNone(w.Longest.Folder), duration(w.Longest.ActiveMS))
	}
	if v := w.VsLastWeek; v != nil {
		p("Last week: %d sessions, %d moves", v.Sessions[1], v.Moves[1])
	}
	p("\nPersonality: %s. %s", w.Personality.Name, w.Personality.Reason)
	p("Cards: %s", strings.Join(w.Cards, ", "))
}

func orNone(s string) string {
	if s == "" {
		return "none"
	}
	return s
}

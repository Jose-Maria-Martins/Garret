package rewind

import (
	"fmt"
	"strconv"
	"strings"
)

// Personality is the character of the week.
type Personality struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Reason string `json:"reason"`
	Mood   string `json:"mood"` // "night", "builder" or "quirky": picks the music
}

// commas writes n with thousands separators: 1043 becomes "1,043".
func commas(n int) string {
	s := strconv.Itoa(n)
	neg := strings.HasPrefix(s, "-")
	s = strings.TrimPrefix(s, "-")
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	if neg {
		s = "-" + s
	}
	return s
}

// duration writes milliseconds as "4h 12m", or "12m" under an hour.
func duration(ms int64) string {
	m := ms / 60000
	if m >= 60 {
		return fmt.Sprintf("%dh %dm", m/60, m%60)
	}
	return fmt.Sprintf("%dm", m)
}

func genreCount(w *Wrapped, name string) int {
	for _, g := range w.Genres {
		if g.Name == name {
			return g.Count
		}
	}
	return 0
}

// share says whether n is at least percent of the moves.
func share(n, percent, moves int) bool { return moves > 0 && n*100 >= percent*moves }

// personalityOf picks the first rule that matches, in order. Shares are of all moves.
func personalityOf(w *Wrapped) Personality {
	moves := w.Moves
	web, mcp := genreCount(w, genreWeb), genreCount(w, genreMCP)
	reads, writes, shell := genreCount(w, genreReading), genreCount(w, genreWriting), genreCount(w, genreShell)
	subs := w.Subagents

	switch {
	case w.NightPct >= 35:
		return Personality{"night", "The Night Shift", fmt.Sprintf("%d%% of its moves came after 22:00.", w.NightPct), "night"}

	case subs.Runs >= 8 && subs.Runs >= 2*w.activeSessions:
		top := subs.Types[0]
		return Personality{"delegator", "The Delegator", fmt.Sprintf("It handed %s jobs to subagents. %s took %s of them.", commas(subs.Runs), top.Type, commas(top.Runs)), "builder"}

	case share(web, 20, moves):
		sites := len(w.Sites.Top) + w.Sites.Other
		reason := fmt.Sprintf("It made %s trips to the web, across %s sites.", commas(web), commas(sites))
		switch sites {
		case 0:
			reason = fmt.Sprintf("It made %s trips to the web.", commas(web))
		case 1:
			reason = fmt.Sprintf("It made %s trips to the web, across 1 site.", commas(web))
		}
		return Personality{"tourist", "The Tourist", reason, "quirky"}

	case share(mcp, 30, moves) && len(w.MCP) > 0:
		return Personality{"integrator", "The Integrator", fmt.Sprintf("%d%% of its moves went through MCP. %s alone took %s.", pct(mcp, moves), w.MCP[0].Name, commas(w.MCP[0].Calls)), "quirky"}

	case reads >= 3*writes && share(reads, 25, moves):
		reason := fmt.Sprintf("It read %s files and wrote none.", commas(reads))
		if writes > 0 {
			ratio := float64(reads) / float64(writes)
			r := strconv.FormatFloat(ratio, 'f', 1, 64)
			if ratio >= 10 {
				r = strconv.Itoa(int(ratio + 0.5))
			}
			reason = fmt.Sprintf("It read %s files for every one it wrote.", strings.TrimSuffix(r, ".0"))
		}
		return Personality{"librarian", "The Librarian", reason, "quirky"}

	case share(shell, 45, moves):
		return Personality{"operator", "The Operator", fmt.Sprintf("Most of its moves were shell commands. %s of %s, to be exact.", commas(shell), commas(moves)), "builder"}

	case w.activeSessions >= 1 && w.activeSessions <= 3 && w.Longest.ActiveMS >= 3*60*60*1000:
		return Personality{"sprinter", "The Sprinter", fmt.Sprintf("Few sessions, long ones. The longest ran %s.", duration(w.Longest.ActiveMS)), "builder"}
	}
	return Personality{"builder", "The Builder", fmt.Sprintf("It wrote %s files and %s lines this week.", commas(w.Behind.FilesWritten), commas(w.Behind.Lines)), "builder"}
}

// cardsOf lists the card ids in order, keeping those with enough data.
func cardsOf(w *Wrapped) []string {
	if w.Moves == 0 {
		return []string{"cover", "personality", "wrap"}
	}
	chats := false // a project with two titled conversations
	for _, p := range w.Projects {
		titled := 0
		for _, c := range p.Conversations {
			if c.Title != "" {
				titled++
			}
		}
		chats = chats || titled >= 2
	}
	night := w.Personality.ID != "night"
	rules := []struct {
		id string
		ok bool
	}{
		{"cover", true},
		{"moves", w.Moves >= 1},
		{"genres", len(w.Genres) >= 2},
		{"sites", len(w.Sites.Top) >= 2},
		{"projects", len(w.Projects) >= 2},
		{"conversations", chats},
		{"languages", w.Behind.FilesWritten >= 3 && len(w.Languages) >= 1},
		{"commands", w.commandTotal >= 5},
		{"tools", len(w.MCP)+len(w.Skills) >= 1},
		{"crew", w.Subagents.Runs >= 1},
		{"bill", w.Usage != nil},
		{"behind", w.Behind.FilesWritten >= 1 || w.Behind.Screenshots >= 1},
		{"busiest", w.Moves >= 20},
		{"night", w.NightPct >= 15 && night},
		{"versus", w.VsLastWeek != nil && w.VsLastWeek.Moves[1] >= 20},
		{"personality", true},
		{"wrap", true},
	}
	out := []string{}
	for _, r := range rules {
		if r.ok {
			out = append(out, r.id)
		}
	}
	return out
}

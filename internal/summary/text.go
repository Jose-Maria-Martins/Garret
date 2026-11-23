package summary

import (
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/Jose-Maria-Martins/Garret/internal/store"
)

const listLimit = 15

// WriteText prints the summary as plain text (used by `garret today`).
func WriteText(w io.Writer, s DaySummary) {
	fmt.Fprintf(w, "Garret, %s (local time)\n\n", s.Date)
	c := s.Counts
	fmt.Fprintf(w, "Sessions: %d   Sites: %d   Files written: %d   Files changed by commands: %d   Commands: %d   MCP calls: %d\n",
		c.Sessions, c.Sites, c.FilesWritten, c.FilesChanged, c.Commands, c.MCPCalls)
	if u := s.Usage; u != nil && u.Requests > 0 {
		fmt.Fprintf(w, "Usage: US$%.2f   Requests: %d   %s\n", u.CostUSD, u.Requests, tokens(u.Tally))
		for _, m := range u.Models {
			fmt.Fprintf(w, "  %s  US$%.2f   %d requests   %s\n", m.Model, m.CostUSD, m.Requests, tokens(m.Tally))
		}
	}

	fmt.Fprintf(w, "\nSessions\n")
	if len(s.Sessions) == 0 {
		fmt.Fprintln(w, "  none")
	}
	for _, se := range s.Sessions {
		id := se.ID
		if id == "" {
			id = "(no session id)"
		}
		fmt.Fprintf(w, "  %s  %s to %s  %d events  %s\n", id, clock(se.Start), clock(se.End), len(se.Events), se.Cwd)
	}
	writeCowork(w, s.Cowork)
	list(w, "Top sites", s.Domains)
	list(w, "Files written", s.FilesWritten)
	list(w, "Files changed by commands", s.FilesChanged)
	list(w, "Commands run", s.Commands)
	list(w, "MCP tools called", s.MCP)
}

func tokens(t Tally) string {
	return fmt.Sprintf("input %d, output %d, cache read %d, cache write %d tokens", t.InputTokens, t.OutputTokens, t.CacheReadTokens, t.CacheCreationTokens)
}

func list(w io.Writer, title string, items []Named) {
	fmt.Fprintf(w, "\n%s\n", title)
	if len(items) == 0 {
		fmt.Fprintln(w, "  none")
		return
	}
	for i, it := range items {
		if i == listLimit {
			fmt.Fprintf(w, "  ... and %d more\n", len(items)-listLimit)
			break
		}
		name := it.Name
		if r := []rune(name); len(r) > 100 {
			name = string(r[:100]) + "..."
		}
		fmt.Fprintf(w, "  %4d  %s\n", it.Count, name)
	}
}

func clock(ts string) string {
	t, err := time.Parse(store.TimeFormat, ts)
	if err != nil {
		return ts
	}
	return t.Local().Format("15:04:05")
}

// writeCowork prints the Cowork block. It is left out when no session was seen.
func writeCowork(w io.Writer, items []Cowork) {
	if len(items) == 0 {
		return
	}
	fmt.Fprintf(w, "\nCowork\n")
	for i, c := range items {
		if i == listLimit {
			fmt.Fprintf(w, "  ... and %d more\n", len(items)-listLimit)
			break
		}
		fmt.Fprintf(w, "  %s  %d file changes  %s\n", c.ID, c.FileChanges, strings.Join(c.Folders, "; "))
	}
}

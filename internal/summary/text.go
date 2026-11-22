package summary

import (
	"fmt"
	"io"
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
	list(w, "Top sites", s.Domains)
	list(w, "Files written", s.FilesWritten)
	list(w, "Files changed by commands", s.FilesChanged)
	list(w, "Commands run", s.Commands)
	list(w, "MCP tools called", s.MCP)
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

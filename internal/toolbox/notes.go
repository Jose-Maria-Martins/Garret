package toolbox

import (
	"encoding/json"
	"io"
	"net/url"
	"os"
	"strings"
	"time"
)

// NotesFile is the file Claude writes its notes to, next to the database.
const NotesFile = "toolbox-notes.json"

const (
	maxNotesBytes = 1 << 20
	maxNotes      = 2000
)

// Note is what Claude found out about one item.
type Note struct {
	K      string `json:"k"`
	Name   string `json:"name"`
	Label  string `json:"label"`
	What   string `json:"what"`
	Status string `json:"status"`
	Theirs string `json:"theirs"`
	URL    string `json:"url"`
	Note   string `json:"note"`
}

// Notes is the notes file as Garret takes it.
type Notes struct {
	Checked string `json:"checked"`
	Items   []Note `json:"items"`
}

// ReadNotes reads the notes file. A missing, too large or broken one is no notes. Its
// text is untrusted: it is cut, and only ever shown as text.
func ReadNotes(path string) Notes {
	none := Notes{Items: []Note{}}
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return none
	}
	f, err := os.Open(path)
	if err != nil {
		return none
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxNotesBytes+1))
	if err != nil || len(data) > maxNotesBytes {
		return none
	}
	var file struct {
		Version int               `json:"version"`
		Checked string            `json:"checked"`
		Items   []json.RawMessage `json:"items"`
	}
	// Notepad and PowerShell like to start a file with a byte order mark.
	if json.Unmarshal([]byte(strings.TrimPrefix(string(data), "\ufeff")), &file) != nil || file.Version != 1 {
		return none
	}
	out := none
	if _, err := time.Parse("2006-01-02", file.Checked); err == nil {
		out.Checked = file.Checked
	}
	for _, raw := range file.Items {
		var n Note
		if json.Unmarshal(raw, &n) != nil || len(out.Items) >= maxNotes {
			continue
		}
		switch n.K {
		case Skill, Agent, "mcp":
		default:
			continue
		}
		switch n.Status {
		case "same", "newer", "retired", "unknown":
		default:
			continue
		}
		if u, err := url.Parse(n.URL); err != nil || u.Scheme != "https" || u.Host == "" || len(n.URL) > 500 {
			n.URL = ""
		}
		n.Name, n.Label, n.What = cut(n.Name, 200), cut(n.Label, 100), cut(n.What, 300)
		n.Theirs, n.Note = cut(n.Theirs, 40), cut(n.Note, 300)
		out.Items = append(out.Items, n)
	}
	return out
}

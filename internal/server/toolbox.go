package server

import (
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/Jose-Maria-Martins/Garret/internal/inventory"
	"github.com/Jose-Maria-Martins/Garret/internal/toolbox"
)

// lookDelay is how long after the recorder starts it first looks at the skills and
// agents already there.
const lookDelay = 2 * time.Second

// Looking at skills and agents is the writer goroutine's work, but a first look can take
// a while. So it is a list of small steps (one folder, one item) that the writer does
// only while no event is waiting, and within an item it takes the waiting events before
// each file. What is still on the list when the recorder stops is dropped: the next
// start does it again.

// look puts the user's (cwd "") or a project's folders on the list, once.
func (s *Server) look(cwd string) {
	if s.home == "" || s.looking[cwd] {
		return
	}
	if s.looking == nil {
		s.looking = map[string]bool{}
	}
	s.looking[cwd] = true
	s.looks = append(s.looks, func() { s.lookAt(cwd) })
}

// lookAtStart looks at the user's own, and at the projects already recorded.
func (s *Server) lookAtStart() {
	if s.home == "" {
		return
	}
	s.look("")
	projects, err := s.st.ToolboxProjects()
	if err != nil {
		log.Printf("toolbox: read projects: %v", err)
	}
	for _, p := range projects {
		s.look(p)
	}
}

// lookNext does the next step of the list.
func (s *Server) lookNext() {
	step := s.looks[0]
	s.looks = s.looks[1:]
	step()
}

func (s *Server) lookAt(cwd string) {
	delete(s.looking, cwd)
	var groups []toolbox.Group
	if cwd == "" {
		groups = toolbox.List(s.home, "")
	} else if _, err := os.Stat(cwd); err == nil || errors.Is(err, fs.ErrNotExist) {
		// A folder that is gone lists as empty. One that cannot be read is left as it was.
		if filepath.IsAbs(cwd) {
			groups = toolbox.List(s.home, cwd)
		}
	}
	for _, g := range groups {
		if err := s.st.RemoveToolbox(g, time.Now()); err != nil {
			log.Printf("toolbox: mark removed: %v", err)
		}
		for _, ref := range g.Refs {
			s.looks = append(s.looks, func() { s.lookAtItem(ref) })
		}
	}
}

// takeEvents processes the events that are waiting, between the files of an item. False
// says that the recorder is stopping.
func (s *Server) takeEvents() bool {
	for {
		select {
		case it, ok := <-s.queue:
			if !ok {
				return false
			}
			s.process(it)
		default:
			return true
		}
	}
}

// lookAtItem reads one item if its files changed. A file system error is not logged: it
// would carry a path.
func (s *Server) lookAtItem(ref toolbox.Ref) {
	last, err := s.st.ToolboxStamp(ref.Key)
	if err != nil {
		log.Printf("toolbox: read: %v", err)
		return
	}
	item, unchanged, err := ref.Look(last, s.takeEvents)
	switch {
	case err != nil:
		return
	case unchanged:
		err = s.st.TouchToolbox(ref.Key, time.Now())
	default:
		err = s.st.SaveToolbox(item, time.Now())
	}
	if err != nil {
		log.Printf("toolbox: store: %v", err)
	}
}

type toolboxReply struct {
	Items []toolbox.Entry `json:"items"`
	Notes toolbox.Notes   `json:"notes"`
	// File is where Claude writes the notes, so that the page can ask for them.
	File string `json:"file"`
	// Twins are the servers that have the same address, by the names their calls carry.
	// The address itself is not sent.
	Twins [][]string `json:"twins"`
}

// handleToolbox sends what the looks stored. It never looks itself.
func (s *Server) handleToolbox(w http.ResponseWriter, r *http.Request) {
	items, err := s.st.Toolbox()
	if err != nil {
		log.Printf("toolbox: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	raw, err := s.st.NewestInventory()
	if err != nil {
		log.Printf("toolbox: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	file := filepath.Join(s.st.Dir(), toolbox.NotesFile)
	writeJSON(w, toolboxReply{Items: items, Notes: toolbox.ReadNotes(file), File: file, Twins: twins(raw)})
}

// notInToolName are the characters Claude Code replaces in a server's name when it names
// its tools.
var notInToolName = regexp.MustCompile(`[^A-Za-z0-9_-]`)

// twins groups the http and sse servers of an inventory that have the same host. A server
// on this computer says nothing by its host: many different ones share it.
func twins(payload string) [][]string {
	out := [][]string{}
	var inv inventory.Inventory
	if payload == "" || json.Unmarshal([]byte(payload), &inv) != nil {
		return out
	}
	byHost := map[string][]string{}
	for _, m := range inv.MCP {
		host := strings.ToLower(m.Host)
		if (m.Type != "http" && m.Type != "sse") || host == "" || onThisComputer(host) {
			continue
		}
		name := notInToolName.ReplaceAllString(m.Name, "_")
		if !slices.Contains(byHost[host], name) {
			byHost[host] = append(byHost[host], name)
		}
	}
	for _, names := range byHost {
		if len(names) > 1 {
			slices.Sort(names)
			out = append(out, names)
		}
	}
	slices.SortFunc(out, slices.Compare)
	return out
}

func onThisComputer(hostport string) bool {
	host, _, err := net.SplitHostPort(hostport)
	if err != nil {
		host = strings.Trim(hostport, "[]")
	}
	if host == "localhost" || strings.HasSuffix(host, ".localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && (ip.IsLoopback() || ip.IsUnspecified())
}

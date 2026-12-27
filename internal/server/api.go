package server

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/Jose-Maria-Martins/Garret/internal/cowork"
	"github.com/Jose-Maria-Martins/Garret/internal/inventory"
	"github.com/Jose-Maria-Martins/Garret/internal/look"
	"github.com/Jose-Maria-Martins/Garret/internal/record"
	"github.com/Jose-Maria-Martins/Garret/internal/rewind"
	"github.com/Jose-Maria-Martins/Garret/internal/sources"
	"github.com/Jose-Maria-Martins/Garret/internal/store"
	"github.com/Jose-Maria-Martins/Garret/internal/summary"
)

// defaultDays and maxDays bound how far back /api/app reads.
const (
	defaultDays = 90
	maxDays     = 400
	// maxFindID is the longest id of a find that POST /looks accepts.
	maxFindID = 200
)

// signID is the id of the red signs of one skill or agent. It carries the fingerprint
// of its files, so they are pointed at again once they change.
var signID = regexp.MustCompile(`^sign:[0-9a-f]{64}$`)

func (s *Server) routeAPI(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/app", s.handleApp)
	mux.HandleFunc("GET /api/data", s.handleData)
	mux.HandleFunc("GET /api/rewind", s.handleRewind)
	mux.HandleFunc("GET /api/toolbox", s.handleToolbox)
	// Outside /api/, which is read only.
	mux.HandleFunc("POST /looks/{id}", s.handleLook)
}

func (s *Server) handleApp(w http.ResponseWriter, r *http.Request) {
	days := defaultDays
	if v := r.URL.Query().Get("days"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > maxDays {
			http.Error(w, "days must be 1 to 400", http.StatusBadRequest)
			return
		}
		days = n
	}
	app, err := record.Build(s.st, time.Now(), days)
	if err != nil {
		log.Printf("app: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	writeJSON(w, app)
}

// handleLook marks a find as fine (?fine=1) or puts it back (?fine=0). It writes only
// Garret's own list, and only for the recorder's own page: a request with no Origin is
// refused too.
func (s *Server) handleLook(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("Origin") != "http://"+r.Host {
		http.Error(w, "forbidden origin", http.StatusForbidden)
		return
	}
	id, fine := r.PathValue("id"), r.URL.Query().Get("fine")
	rule, _, _ := strings.Cut(id, ":")
	if !look.Rules[rule] && !signID.MatchString(id) || len(id) > maxFindID || (fine != "0" && fine != "1") {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	if err := s.st.SetLook(id, fine == "1", time.Now()); err != nil {
		log.Printf("looks: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type dataReply struct {
	Data      store.DataInfo  `json:"data"`
	Prune     store.PrunePlan `json:"prune"`
	Sources   sourcesReply    `json:"sources"`
	Counts    store.Totals    `json:"counts"`
	Inventory inventoryReply  `json:"inventory"`
}

type sourcesReply struct {
	Hooks     []sources.Hook `json:"hooks"`
	Telemetry struct {
		On   bool   `json:"on"`
		Last string `json:"last"`
	} `json:"telemetry"`
	Watcher struct {
		Running bool   `json:"running"`
		Last    string `json:"last"` // the newest file change
	} `json:"watcher"`
	Cowork struct {
		Running   bool   `json:"running"`
		FileFound bool   `json:"file_found"`
		Sessions  int    `json:"sessions"`
		Last      string `json:"last"`
	} `json:"cowork"`
	LastEvent string `json:"last_event"`
}

// The inventory carries names and scopes only. A server's command, host, arguments,
// headers and environment stay out.
type inventoryReply struct {
	MCP        []invMCP          `json:"mcp"`
	Skills     []inventory.Skill `json:"skills"`
	Plugins    []string          `json:"plugins"`
	HookEvents []string          `json:"hook_events"`
	Agents     []string          `json:"agents"` // subagent types seen in the last 30 days
}

type invMCP struct {
	Name  string `json:"name"`
	Type  string `json:"type"`
	Scope string `json:"scope"`
}

func (s *Server) handleData(w http.ResponseWriter, r *http.Request) {
	fail := func(what string, err error) {
		log.Printf("data %s: %v", what, err)
		http.Error(w, "database error", http.StatusInternalServerError)
	}
	var out dataReply
	var err error
	if out.Data, err = s.st.DataInfo(); err != nil {
		fail("info", err)
		return
	}
	if out.Prune, err = s.st.PrunePlan(time.Now().UTC(), 30, 365); err != nil {
		fail("prune", err)
		return
	}
	if out.Counts, err = s.st.Totals(); err != nil {
		fail("totals", err)
		return
	}
	src := &out.Sources
	src.Hooks = sources.Hooks(s.SettingsPath)
	for _, h := range src.Hooks {
		if h.Telemetry {
			src.Telemetry.On = true
		}
	}
	src.Telemetry.Last = out.Counts.LastTelemetry
	src.Watcher.Running = s.watcher != nil
	if src.Watcher.Last, err = s.st.LastEventOfKind("file_change"); err != nil {
		fail("watcher", err)
		return
	}
	src.Cowork.Running = s.cowork != nil
	src.Cowork.FileFound = len(cowork.Find(cowork.Patterns)) > 0
	src.Cowork.Sessions, src.Cowork.Last = out.Counts.CoworkSessions, out.Counts.LastCowork
	src.LastEvent = out.Counts.LastEvent

	inv := inventoryReply{MCP: []invMCP{}, Skills: []inventory.Skill{}, Plugins: []string{}, HookEvents: []string{}, Agents: []string{}}
	raw, err := s.st.NewestInventory()
	if err != nil {
		fail("inventory", err)
		return
	}
	var parsed inventory.Inventory
	if raw != "" && json.Unmarshal([]byte(raw), &parsed) == nil {
		for _, m := range parsed.MCP {
			inv.MCP = append(inv.MCP, invMCP{Name: m.Name, Type: m.Type, Scope: m.Scope})
		}
		if parsed.Skills != nil {
			inv.Skills = parsed.Skills
		}
		if parsed.Plugins != nil {
			inv.Plugins = parsed.Plugins
		}
		if parsed.HookEvents != nil {
			inv.HookEvents = parsed.HookEvents
		}
	}
	today := time.Now()
	ag, err := summary.Agents(s.st, today.AddDate(0, 0, -30), today)
	if err != nil {
		fail("agents", err)
		return
	}
	for _, a := range ag.Subagents {
		inv.Agents = append(inv.Agents, a.Type)
	}
	out.Inventory = inv
	writeJSON(w, out)
}

func (s *Server) handleRewind(w http.ResponseWriter, r *http.Request) {
	v, err := rewind.Week(s.st, r.URL.Query().Get("week"), time.Now())
	if errors.Is(err, rewind.ErrBadWeek) {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if err != nil {
		log.Printf("rewind: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	writeJSON(w, v)
}

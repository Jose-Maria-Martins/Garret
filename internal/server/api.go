package server

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"time"

	"github.com/Jose-Maria-Martins/Garret/internal/cowork"
	"github.com/Jose-Maria-Martins/Garret/internal/inventory"
	"github.com/Jose-Maria-Martins/Garret/internal/rewind"
	"github.com/Jose-Maria-Martins/Garret/internal/sources"
	"github.com/Jose-Maria-Martins/Garret/internal/store"
	"github.com/Jose-Maria-Martins/Garret/internal/summary"
)

// maxRangeDays is the longest span the range endpoints accept.
const maxRangeDays = 400

// rangeOf reads the from and to query parameters, YYYY-MM-DD local days, both inclusive.
// A missing one is today.
func rangeOf(r *http.Request) (from, to time.Time, err error) {
	now := time.Now()
	day := func(name string) (time.Time, error) {
		v := r.URL.Query().Get(name)
		if v == "" {
			return time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local), nil
		}
		return time.ParseInLocation("2006-01-02", v, time.Local)
	}
	if from, err = day("from"); err != nil {
		return from, to, errors.New("from must be YYYY-MM-DD")
	}
	if to, err = day("to"); err != nil {
		return from, to, errors.New("to must be YYYY-MM-DD")
	}
	if from.After(to) {
		return from, to, errors.New("from is after to")
	}
	if to.Sub(from) > maxRangeDays*24*time.Hour {
		return from, to, errors.New("the range is longer than 400 days")
	}
	return from, to, nil
}

// ranged wraps a handler that answers for a range of days.
func (s *Server) ranged(name string, f func(from, to, now time.Time) (any, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		from, to, err := rangeOf(r)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		v, err := f(from, to, time.Now().UTC())
		if err != nil {
			log.Printf("%s: %v", name, err)
			http.Error(w, "database error", http.StatusInternalServerError)
			return
		}
		writeJSON(w, v)
	}
}

func (s *Server) routeAPI(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/sessions", s.ranged("sessions", func(from, to, _ time.Time) (any, error) {
		return summary.Sessions(s.st, from, to)
	}))
	mux.HandleFunc("GET /api/session/{id}", s.handleSession)
	mux.HandleFunc("GET /api/models", s.ranged("models", func(from, to, _ time.Time) (any, error) {
		return summary.Models(s.st, from, to)
	}))
	mux.HandleFunc("GET /api/agents", s.ranged("agents", func(from, to, _ time.Time) (any, error) {
		return summary.Agents(s.st, from, to)
	}))
	mux.HandleFunc("GET /api/sites", s.ranged("sites", func(from, to, now time.Time) (any, error) {
		return summary.Sites(s.st, from, to, now)
	}))
	mux.HandleFunc("GET /api/files", s.ranged("files", func(from, to, now time.Time) (any, error) {
		return summary.Files(s.st, from, to, now)
	}))
	mux.HandleFunc("GET /api/data", s.handleData)
	mux.HandleFunc("GET /api/rewind", s.handleRewind)
}

func (s *Server) handleSession(w http.ResponseWriter, r *http.Request) {
	d, err := summary.SessionDetail(s.st, r.PathValue("id"))
	if err != nil {
		log.Printf("session: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	if d == nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	writeJSON(w, d)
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

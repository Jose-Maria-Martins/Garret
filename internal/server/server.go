// Package server is the recorder: it accepts hook POSTs, stores them and serves the dashboard.
package server

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"mime"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Jose-Maria-Martins/Garret/internal/adapter"
	"github.com/Jose-Maria-Martins/Garret/internal/adapter/claudecode"
	"github.com/Jose-Maria-Martins/Garret/internal/app"
	"github.com/Jose-Maria-Martins/Garret/internal/background"
	"github.com/Jose-Maria-Martins/Garret/internal/cowork"
	"github.com/Jose-Maria-Martins/Garret/internal/inventory"
	"github.com/Jose-Maria-Martins/Garret/internal/store"
	"github.com/Jose-Maria-Martins/Garret/internal/telemetry"
	"github.com/Jose-Maria-Martins/Garret/internal/watch"
)

const (
	// MaxBody is the largest payload stored whole.
	MaxBody = 1 << 20
	// QueueSize is the capacity of the buffered channel between handlers and the writer.
	QueueSize = 1024
	// MaxTelemetryBody is the largest telemetry body read; a larger one is dropped.
	MaxTelemetryBody = 4 << 20
)

//go:embed web
var webFS embed.FS

type item struct {
	agent     string
	at        time.Time
	body      []byte
	telemetry bool // body is an OTLP logs payload, not a hook body
}

// Server holds the recorder state.
type Server struct {
	st      *store.Store
	port    int
	hosts   map[string]bool
	queue   chan item
	done    chan struct{}
	hub     *hub
	dropped atomic.Int64
	started sync.Once

	// Telemetry bodies refused (not JSON) or unreadable are counted, and logged once.
	refused    atomic.Int64
	refusedLog sync.Once
	badLog     sync.Once

	// DataDir is the data folder. When set, Run keeps garret.pid there and the watcher
	// never watches it.
	DataDir string

	// SettingsPath is the agent settings file the Data page reads; empty means the default.
	SettingsPath string

	// OnListening, if set, is called by Run once the port is taken, before it serves.
	OnListening func()

	// Set by Run (tests set them directly). Both are used only by the writer goroutine.
	watcher     *watch.Watcher  // nil: no file watching
	cowork      *cowork.Poller  // nil: Cowork sessions are not looked for
	coworkEvery time.Duration   // how often to look for Cowork sessions; 0: every 30 seconds
	home        string          // the home folder for the session inventory; "": no inventory
	looks       []func()        // skills and agents still to look at
	looking     map[string]bool // folders on that list, not yet listed
}

// New creates a server on the given port (use app.Port outside tests).
func New(st *store.Store, port int) *Server {
	p := strconv.Itoa(port)
	return &Server{
		st:    st,
		port:  port,
		hosts: map[string]bool{"127.0.0.1:" + p: true, "localhost:" + p: true},
		queue: make(chan item, QueueSize),
		done:  make(chan struct{}),
		hub:   newHub(),
	}
}

func init() {
	// The registry can map .js to text/plain on Windows, and nosniff would then stop
	// the browser running the page's scripts.
	mime.AddExtensionType(".js", "text/javascript; charset=utf-8")
	mime.AddExtensionType(".css", "text/css; charset=utf-8")
	mime.AddExtensionType(".svg", "image/svg+xml")
	mime.AddExtensionType(".woff2", "font/woff2")
	mime.AddExtensionType(".ogg", "audio/ogg")
}

// StartWriter starts the single writer goroutine. Safe to call once.
func (s *Server) StartWriter() {
	s.started.Do(func() { go s.writer() })
}

// Drain stops the writer after it has handled everything queued. Call only after
// no handler can enqueue any more.
func (s *Server) Drain() {
	s.StartWriter()
	if s.cowork != nil {
		s.cowork.Stop() // it enqueues rows too
	}
	if s.watcher != nil {
		s.watcher.Stop() // it enqueues file changes, so it must stop before the queue closes
	}
	close(s.queue)
	<-s.done
}

// Dropped returns the number of events dropped because the queue was full.
func (s *Server) Dropped() int64 { return s.dropped.Load() }

func (s *Server) writer() {
	defer close(s.done)
	// Fill the columns an older Garret did not write, once, before the first write.
	// Hooks are answered meanwhile and wait in the queue. If it fails the old events are
	// still whole and recording goes on; the next start tries again.
	if err := s.st.Migrate(); err != nil {
		log.Printf("migrate the database: %v", err)
	}
	start := time.After(lookDelay)
	for {
		if len(s.looks) > 0 {
			// Events go first; a step is taken only when none is waiting.
			select {
			case it, ok := <-s.queue:
				if !ok {
					return
				}
				s.process(it)
			default:
				s.lookNext()
			}
			continue
		}
		select {
		case it, ok := <-s.queue:
			if !ok {
				return
			}
			s.process(it)
		case <-start:
			s.lookAtStart()
		}
	}
}

func (s *Server) process(it item) {
	if it.telemetry {
		s.processTelemetry(it)
		return
	}
	rawID, err := s.st.InsertRaw(it.agent, it.at, it.body)
	if err != nil {
		log.Printf("store raw event: %v", err)
		return
	}
	evs, err := adapter.Derive(it.agent, it.at, it.body)
	if err != nil {
		log.Printf("normalise raw event %d (%s): %v", rawID, it.agent, err)
		return
	}
	if err := s.st.InsertEvents(rawID, evs); err != nil {
		log.Printf("store derived events for raw %d: %v", rawID, err)
	} else {
		s.publishRows(rawID, len(evs))
	}
	if it.agent == claudecode.Name {
		s.observe(it.at, evs)
	}
}

// processTelemetry sanitises one OTLP logs body and stores the result. The body itself
// is never stored: it carries the user's email.
func (s *Server) processTelemetry(it item) {
	recs, err := telemetry.Parse(it.body, it.at)
	if err != nil {
		s.refused.Add(1)
		s.badLog.Do(func() { log.Printf("telemetry: a body was not valid OTLP JSON (later ones are counted, not logged)") })
		return
	}
	if err := s.st.InsertTelemetry(it.at, recs); err != nil {
		log.Printf("store telemetry: %v", err)
		return
	}
	for _, r := range recs {
		if r.API != nil {
			s.hub.publish("usage", []byte("{}"))
			break
		}
	}
}

// publishRows sends the events derived from one raw row to the open live streams. It
// runs on the writer goroutine after the insert, and does nothing when nobody listens.
func (s *Server) publishRows(rawID int64, derived int) {
	if derived == 0 || !s.hub.active() {
		return
	}
	rows, err := s.st.EventsForRaw(rawID)
	if err != nil {
		log.Printf("read derived events for raw %d: %v", rawID, err)
		return
	}
	for _, r := range rows {
		if data, err := json.Marshal(r); err == nil {
			s.hub.publish("row", data)
		}
	}
}

// Handler returns the HTTP handler.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /hooks/{agent}", s.handleHook)
	mux.HandleFunc("POST /v1/logs", s.handleLogs)
	mux.HandleFunc("GET /api/status", s.handleStatus)
	mux.HandleFunc("GET /api/raw/{id}", s.handleRaw)
	mux.HandleFunc("GET /api/live", s.handleLive)
	s.routeAPI(mux)
	web, _ := fs.Sub(webFS, "web")
	mux.Handle("GET /", http.FileServerFS(web))
	guarded := s.guard(mux)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", contentSecurityPolicy)
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		guarded.ServeHTTP(w, r)
	})
}

const contentSecurityPolicy = "default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self' data: blob:; media-src 'self' blob:; connect-src 'self'; font-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'"

// guard enforces loopback-only, the Host check and read-only /api/.
func (s *Server) guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, _, err := net.SplitHostPort(r.RemoteAddr)
		if err != nil || !net.ParseIP(host).IsLoopback() {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		if !s.hosts[r.Host] {
			http.Error(w, "forbidden host", http.StatusForbidden)
			return
		}
		// A browser sends Origin on cross-site requests; the agent's hooks do not.
		// This stops a web page from posting forged events or reading the API.
		if o := r.Header.Get("Origin"); o != "" && !s.hosts[strings.TrimPrefix(o, "http://")] {
			http.Error(w, "forbidden origin", http.StatusForbidden)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/api/") && r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) handleHook(w http.ResponseWriter, r *http.Request) {
	agent := r.PathValue("agent")
	if _, ok := adapter.Get(agent); !ok {
		http.Error(w, "unknown agent", http.StatusNotFound)
		return
	}
	at := time.Now().UTC()
	body, err := io.ReadAll(io.LimitReader(r.Body, MaxBody+1))
	if err == nil && len(body) > MaxBody {
		rest, _ := io.Copy(io.Discard, r.Body)
		wrapped, _ := json.Marshal(map[string]any{
			"truncated":      true,
			"original_bytes": int64(len(body)) + rest,
			"head":           string(body[:MaxBody]),
		})
		body = wrapped
	}
	s.enqueue(agent, at, body)
	w.Header().Set("Content-Type", "application/json")
	io.WriteString(w, "{}")
}

// handleLogs receives Claude Code's OpenTelemetry log export. Like handleHook it
// replies {} before parsing or touching the database.
func (s *Server) handleLogs(w http.ResponseWriter, r *http.Request) {
	if mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mt != "application/json" {
		s.refused.Add(1)
		s.refusedLog.Do(func() {
			log.Printf("telemetry: refused a body that is not JSON; Claude Code needs OTEL_EXPORTER_OTLP_LOGS_PROTOCOL=http/json (later ones are counted, not logged)")
		})
		http.Error(w, "send application/json (OTLP over http/json)", http.StatusUnsupportedMediaType)
		return
	}
	at := time.Now().UTC()
	body, err := io.ReadAll(io.LimitReader(r.Body, MaxTelemetryBody+1))
	if err == nil && len(body) > MaxTelemetryBody {
		io.Copy(io.Discard, r.Body)
		s.dropped.Add(1)
	} else if err == nil {
		s.put(item{at: at, body: body, telemetry: true})
	}
	w.Header().Set("Content-Type", "application/json")
	io.WriteString(w, "{}")
}

// Status is the reply of /api/status.
type Status struct {
	Running bool `json:"running"`
	store.Totals
	Dropped int64 `json:"dropped"`
}

func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	t, err := s.st.Totals()
	if err != nil {
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	writeJSON(w, Status{Running: true, Totals: t, Dropped: s.dropped.Load()})
}

func (s *Server) handleRaw(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, "bad id", http.StatusBadRequest)
		return
	}
	raw, err := s.st.GetRaw(id)
	if err != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	io.WriteString(w, raw.Payload)
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	json.NewEncoder(w).Encode(v)
}

// httpServer returns the HTTP server Run uses. Shutdown ends the open live streams,
// so stopping Garret never waits for a browser tab.
func (s *Server) httpServer() *http.Server {
	srv := &http.Server{
		Handler:           s.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
	}
	srv.RegisterOnShutdown(s.hub.close)
	return srv
}

// Run listens on 127.0.0.1 and serves until ctx is cancelled, then drains the queue.
func (s *Server) Run(ctx context.Context) error {
	ln, err := net.Listen("tcp", "127.0.0.1:"+strconv.Itoa(s.port))
	if err != nil {
		return fmt.Errorf("cannot listen on 127.0.0.1:%d (is another recorder running?): %w", s.port, err)
	}
	if s.DataDir != "" {
		if err := background.WritePID(s.DataDir); err != nil {
			log.Printf("write PID file: %v", err)
		}
		defer background.RemovePID(s.DataDir)
	}
	s.startServices()
	s.StartWriter()
	if s.OnListening != nil {
		s.OnListening()
	}
	srv := s.httpServer()
	errc := make(chan error, 1)
	go func() { errc <- srv.Serve(ln) }()
	log.Printf("%s recorder listening on %s", app.Name, ln.Addr())
	select {
	case err := <-errc:
		s.Drain()
		return err
	case <-ctx.Done():
	}
	log.Printf("stopping: draining queue")
	sctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	err = srv.Shutdown(sctx)
	s.Drain()
	if err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// enqueue puts a body on the queue without waiting; a full queue drops it and counts it.
// Handlers use it for hooks, and Garret's own sources (file changes, inventory) use it
// too, so nothing but the single writer ever touches the database.
func (s *Server) enqueue(agent string, at time.Time, body []byte) {
	s.put(item{agent: agent, at: at, body: body})
}

func (s *Server) put(it item) {
	select {
	case s.queue <- it:
	default:
		s.dropped.Add(1)
	}
}

// observe runs in the writer goroutine after a claude-code event is stored. It tells
// the file watcher which sessions are active and records the inventory when a
// session starts. Both are cheap and neither runs in the HTTP handler.
func (s *Server) observe(at time.Time, evs []adapter.Event) {
	for _, e := range evs {
		if s.watcher != nil {
			s.watcher.Note(e.SessionID, e.Cwd, at, e.Kind == "session_end")
		}
		if e.Kind == "session_start" && s.home != "" {
			s.recordInventory(e.SessionID, e.Cwd, at)
			s.look("")
			if e.Cwd != "" {
				s.look(e.Cwd)
			}
		}
	}
}

// recordInventory stores what is installed for a session. If it is the same as the
// last inventory for that folder it stores a small link to it instead.
func (s *Server) recordInventory(session, cwd string, at time.Time) {
	inv := inventory.Collect(s.home, cwd)
	inv.SessionID = session
	var body []byte
	id, prev, err := s.st.LatestInventory(cwd)
	if err != nil {
		log.Printf("read last inventory: %v", err)
	}
	var old inventory.Inventory
	if id > 0 && json.Unmarshal([]byte(prev), &old) == nil && inventory.Same(old, inv) {
		body, _ = json.Marshal(inventory.Link{SessionID: session, Cwd: cwd, SameAs: id})
	} else {
		body, _ = json.Marshal(inv)
	}
	s.process(item{agent: inventory.Agent, at: at, body: body})
}

// startServices starts the file watcher and turns the inventory on. Only Run does this.
func (s *Server) startServices() {
	s.watcher = watch.New(watch.Options{
		DataDir: s.DataDir,
		Home:    userHome(),
		Emit: func(c watch.Change) {
			body, _ := json.Marshal(c)
			s.enqueue(watch.Agent, time.Now().UTC(), body)
		},
	})
	s.watcher.Start()
	s.startCowork()
	s.home = userHome()
}

func userHome() string {
	h, _ := os.UserHomeDir()
	return h
}

// startCowork starts looking for Cowork sessions. Sessions recorded by an earlier run
// are loaded first, so a restart does not write them again. New sessions go to the
// file watcher as well.
func (s *Server) startCowork() {
	payloads, err := s.st.PayloadsByAgent(cowork.Agent)
	if err != nil {
		log.Printf("cowork: read earlier sessions: %v", err)
	}
	s.cowork = cowork.New(cowork.Options{
		Known:    cowork.KnownFrom(payloads),
		Interval: s.coworkEvery,
		Emit:     func(at time.Time, body []byte) { s.enqueue(cowork.Agent, at.UTC(), body) },
		Watch:    s.watcher.NoteCowork,
	})
	s.cowork.Start()
}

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
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Jose-Maria-Martins/Garret/internal/adapter"
	"github.com/Jose-Maria-Martins/Garret/internal/app"
	"github.com/Jose-Maria-Martins/Garret/internal/store"
	"github.com/Jose-Maria-Martins/Garret/internal/summary"
)

const (
	// MaxBody is the largest payload stored whole.
	MaxBody = 1 << 20
	// QueueSize is the capacity of the buffered channel between handlers and the writer.
	QueueSize = 1024
)

//go:embed web
var webFS embed.FS

type item struct {
	agent string
	at    time.Time
	body  []byte
}

// Server holds the recorder state.
type Server struct {
	st      *store.Store
	port    int
	hosts   map[string]bool
	queue   chan item
	done    chan struct{}
	dropped atomic.Int64
	started sync.Once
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
	}
}

// StartWriter starts the single writer goroutine. Safe to call once.
func (s *Server) StartWriter() {
	s.started.Do(func() { go s.writer() })
}

// Drain stops the writer after it has handled everything queued. Call only after
// no handler can enqueue any more.
func (s *Server) Drain() {
	s.StartWriter()
	close(s.queue)
	<-s.done
}

// Dropped returns the number of events dropped because the queue was full.
func (s *Server) Dropped() int64 { return s.dropped.Load() }

func (s *Server) writer() {
	defer close(s.done)
	for it := range s.queue {
		s.process(it)
	}
}

func (s *Server) process(it item) {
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
	}
}

// Handler returns the HTTP handler.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /hooks/{agent}", s.handleHook)
	mux.HandleFunc("GET /api/status", s.handleStatus)
	mux.HandleFunc("GET /api/day", s.handleDay)
	mux.HandleFunc("GET /api/raw/{id}", s.handleRaw)
	web, _ := fs.Sub(webFS, "web")
	mux.Handle("GET /", http.FileServerFS(web))
	return s.guard(mux)
}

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
	select {
	case s.queue <- item{agent: agent, at: at, body: body}:
	default:
		s.dropped.Add(1)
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

func (s *Server) handleDay(w http.ResponseWriter, r *http.Request) {
	day := time.Now()
	if d := r.URL.Query().Get("date"); d != "" {
		p, err := time.ParseInLocation("2006-01-02", d, time.Local)
		if err != nil {
			http.Error(w, "date must be YYYY-MM-DD", http.StatusBadRequest)
			return
		}
		day = p
	}
	sum, err := summary.Day(s.st, day)
	if err != nil {
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	writeJSON(w, sum)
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

// Run listens on 127.0.0.1 and serves until ctx is cancelled, then drains the queue.
func (s *Server) Run(ctx context.Context) error {
	ln, err := net.Listen("tcp", "127.0.0.1:"+strconv.Itoa(s.port))
	if err != nil {
		return fmt.Errorf("cannot listen on 127.0.0.1:%d (is another recorder running?): %w", s.port, err)
	}
	s.StartWriter()
	srv := &http.Server{
		Handler:           s.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
	}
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

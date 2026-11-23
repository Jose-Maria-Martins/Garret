package server

import (
	"fmt"
	"net/http"
	"sync"
	"time"
)

const (
	// maxSubscribers is how many open /api/live streams the recorder serves at once.
	maxSubscribers = 16
	// subscriberBuffer is how many messages wait for one slow stream before new ones are dropped.
	subscriberBuffer = 64
	// pingEvery keeps an idle stream from looking dead to the browser and to proxies.
	pingEvery = 20 * time.Second
)

// message is one server-sent event.
type message struct {
	name string
	data []byte
}

// hub fans messages out to the open /api/live streams. publish never blocks: a stream
// whose buffer is full misses the message, and the page catches up with its next fetch.
type hub struct {
	mu     sync.Mutex
	subs   map[chan message]struct{}
	closed bool
}

func newHub() *hub { return &hub{subs: map[chan message]struct{}{}} }

// subscribe adds a stream. ok is false when the hub is full or closed. unsubscribe is
// safe to call more than once, and after close.
func (h *hub) subscribe() (ch <-chan message, unsubscribe func(), ok bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed || len(h.subs) >= maxSubscribers {
		return nil, func() {}, false
	}
	c := make(chan message, subscriberBuffer)
	h.subs[c] = struct{}{}
	return c, func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		if _, ok := h.subs[c]; ok {
			delete(h.subs, c)
			close(c)
		}
	}, true
}

// active reports whether any stream is open.
func (h *hub) active() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.subs) > 0
}

// publish sends to every stream without waiting; a full stream drops the message.
func (h *hub) publish(name string, data []byte) {
	m := message{name, data}
	h.mu.Lock()
	defer h.mu.Unlock()
	for c := range h.subs {
		select {
		case c <- m:
		default:
		}
	}
}

// close ends every stream so that handlers return. Later subscribes fail.
func (h *hub) close() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.closed = true
	for c := range h.subs {
		delete(h.subs, c)
		close(c)
	}
}

// handleLive streams events to the page. The server's read and write timeouts would
// end a stream that is open for minutes, so both deadlines are cleared for it. No
// payload content is logged.
func (s *Server) handleLive(w http.ResponseWriter, r *http.Request) {
	ch, unsubscribe, ok := s.hub.subscribe()
	if !ok {
		http.Error(w, "too many open streams", http.StatusServiceUnavailable)
		return
	}
	defer unsubscribe()
	rc := http.NewResponseController(w)
	_ = rc.SetWriteDeadline(time.Time{}) // not supported by every writer; the stream still works
	_ = rc.SetReadDeadline(time.Time{})
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	if _, err := fmt.Fprint(w, ": ok\n\n"); err != nil {
		return
	}
	_ = rc.Flush()
	tick := time.NewTicker(pingEvery)
	defer tick.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-tick.C:
			if _, err := fmt.Fprint(w, ": ping\n\n"); err != nil {
				return
			}
		case m, open := <-ch:
			if !open {
				return
			}
			if _, err := fmt.Fprintf(w, "event: %s\ndata: %s\n\n", m.name, m.data); err != nil {
				return
			}
		}
		_ = rc.Flush()
	}
}

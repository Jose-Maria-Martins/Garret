package watch

import (
	"context"
	"log"
	"os"
	"time"
)

// Options configure a Watcher. Only Emit is required.
type Options struct {
	Emit    func(Change) // called from the watcher's own goroutine
	DataDir string       // Garret's data folder, never watched
	Home    string       // the user's home folder, never watched
	Now     func() time.Time
	Idle    time.Duration // a session with no event for this long is over (default 30 minutes)
	Window  time.Duration // merge changes to one path for this long (default 1 second)
	Tick    time.Duration // how often to check timers (default 200 ms)
	// Open starts watching root and calls out for every change until stop is called.
	// The default is the OS implementation.
	Open func(root string, out func(RawEvent)) (stop func(), err error)
}

type note struct {
	session, cwd string
	at           time.Time
	ended        bool
	cowork       bool // the session is a Cowork session (see NoteCowork)
}

// Watcher watches the folders of active sessions. Note is the only call made from
// the recorder's writer; everything else happens in the watcher's own goroutine.
type Watcher struct {
	o       Options
	notes   chan note
	events  chan RawEvent
	ctx     context.Context
	cancel  context.CancelFunc
	done    chan struct{}
	started bool

	// The fields below belong to the watcher goroutine (or to tests that call the
	// methods directly, without Start).
	tr      *tracker
	co      *coalescer
	open    map[string]func() // root -> stop
	owner   map[string]string // root -> most recently active session
	refused map[string]bool   // roots refused as unsafe (logged once)
	failed  map[string]bool   // roots that could not be opened (logged once while wanted)
	isDir   func(string) bool
}

// New creates a Watcher. Call Start to run it.
func New(o Options) *Watcher {
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.Idle == 0 {
		o.Idle = 30 * time.Minute
	}
	if o.Window == 0 {
		o.Window = time.Second
	}
	if o.Tick == 0 {
		o.Tick = 200 * time.Millisecond
	}
	if o.Open == nil {
		o.Open = startRoot
	}
	ctx, cancel := context.WithCancel(context.Background())
	return &Watcher{
		o: o, notes: make(chan note, 256), events: make(chan RawEvent, 4096),
		ctx: ctx, cancel: cancel, done: make(chan struct{}),
		tr: newTracker(o.Idle), co: newCoalescer(o.Window),
		open: map[string]func(){}, owner: map[string]string{}, refused: map[string]bool{}, failed: map[string]bool{},
		isDir: func(p string) bool { fi, err := os.Stat(p); return err == nil && fi.IsDir() },
	}
}

// Start runs the watcher in its own goroutine.
func (w *Watcher) Start() {
	w.started = true
	go w.loop()
}

// Stop closes every handle, emits what is still pending and waits for the goroutine.
func (w *Watcher) Stop() {
	w.cancel()
	if w.started {
		<-w.done
	}
}

// Note tells the watcher that a session is active in cwd at time at, or has ended.
// It never blocks: if the buffer is full the note is dropped.
func (w *Watcher) Note(session, cwd string, at time.Time, ended bool) {
	select {
	case w.notes <- note{session, cwd, at, ended, false}:
	default:
	}
}

// NoteCowork tells the watcher that a Cowork session is connected to the folder cwd.
// It works like Note, except that the session counts as active while files change
// inside cwd, because Cowork leaves no hook events to keep it alive. It never blocks.
func (w *Watcher) NoteCowork(session, cwd string, at time.Time) {
	select {
	case w.notes <- note{session, cwd, at, false, true}:
	default:
	}
}

func (w *Watcher) loop() {
	defer close(w.done)
	t := time.NewTicker(w.o.Tick)
	defer t.Stop()
	for {
		select {
		case n := <-w.notes:
			w.handleNote(n)
		case ev := <-w.events:
			w.handleEvent(ev, w.o.Now())
		case <-t.C:
			w.tick(w.o.Now())
		case <-w.ctx.Done():
			for root, stop := range w.open {
				stop()
				delete(w.open, root)
			}
			w.flush(w.o.Now(), true)
			return
		}
	}
}

func (w *Watcher) handleNote(n note) {
	if n.ended {
		w.tr.end(n.session)
	} else if n.cwd != "" {
		if n.cowork {
			w.tr.touchCowork(n.session, n.cwd, n.at)
		} else {
			w.tr.touch(n.session, n.cwd, n.at)
		}
	}
	w.sync(w.o.Now())
}

// send is what an open root calls for each change. It gives up if the watcher stops.
func (w *Watcher) send(ev RawEvent) {
	select {
	case w.events <- ev:
	case <-w.ctx.Done():
	}
}

func (w *Watcher) handleEvent(ev RawEvent, now time.Time) {
	if !ev.Overflow && (ignored(ev.Root, ev.Path) || (ev.Old != "" && ignored(ev.Root, ev.Old))) {
		return
	}
	if !ev.Overflow {
		w.tr.refreshCowork(ev.Path, now)
	}
	w.co.add(ev, now)
}

func (w *Watcher) tick(now time.Time) {
	w.sync(now)
	w.flush(now, false)
}

func (w *Watcher) flush(now time.Time, all bool) {
	for _, ch := range w.co.take(now, all) {
		if len(ch.Ops) == 1 && ch.Ops[0] == "modified" && w.isDir(ch.Path) {
			continue // a folder's timestamp changed because something inside it did
		}
		if ch.Ops == nil {
			ch.Ops = []string{}
		}
		ch.SessionID = w.owner[ch.Root]
		w.o.Emit(ch)
	}
}

func (w *Watcher) allow(root string) bool {
	why := unsafeRoot(root, w.o.Home, w.o.DataDir)
	if why == "" {
		return true
	}
	if !w.refused[root] {
		w.refused[root] = true
		log.Printf("watch: not watching %s: %s", root, why)
	}
	return false
}

// sync opens handles for roots that became active and closes those that no longer are.
func (w *Watcher) sync(now time.Time) {
	want := w.tr.roots(now, w.allow)
	for root, id := range want {
		w.owner[root] = id
		if _, ok := w.open[root]; ok || w.failed[root] {
			continue
		}
		stop, err := w.o.Open(root, w.send)
		if err != nil {
			w.failed[root] = true
			log.Printf("watch: cannot watch %s: %v", root, err)
			continue
		}
		w.open[root] = stop
	}
	for root, stop := range w.open {
		if _, ok := want[root]; !ok {
			stop()
			delete(w.open, root)
		}
	}
	for root := range w.failed {
		if _, ok := want[root]; !ok {
			delete(w.failed, root)
		}
	}
}

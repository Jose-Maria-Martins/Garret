// Package tray shows Garret's icon in the Windows notification area. It only reads
// what the recorder already holds in memory and never opens a network connection.
// Every failure is logged and ignored, so the tray cannot stop or slow the recorder.
package tray

import (
	"fmt"
	"time"
)

// ClassName is the window class of the tray's hidden window. `garret stop` finds the
// window by it.
const ClassName = "GarretTray"

// Status is what the tooltip says.
type Status struct {
	LastEvent time.Time // zero: no event yet
	Dropped   int64
}

// Options is everything the tray needs from the rest of the program.
type Options struct {
	URL          string                 // opened by "Open Garret"
	Status       func() (Status, error) // read on the tray's thread, every 30 seconds
	Quit         func()                 // ends the recorder like Ctrl+C; safe to call more than once
	Autostart    func() (bool, error)   // is "Start with Windows" on? read when the menu opens
	SetAutostart func(on bool) error    // turn it on or off
	Logf         func(string, ...any)   // nil: say nothing
}

func (o Options) logf(format string, args ...any) {
	if o.Logf != nil {
		o.Logf(format, args...)
	}
}

// Tooltip is the text shown when the mouse rests on the icon.
func Tooltip(s Status, now time.Time) string {
	t := "Garret: recording, no events yet"
	if !s.LastEvent.IsZero() {
		t = "Garret: recording, last event " + Ago(s.LastEvent, now)
	}
	if s.Dropped > 0 {
		t += fmt.Sprintf(", %d dropped", s.Dropped)
	}
	return t
}

// Ago says how long before now t was, the way the page does: just now, N min ago,
// N h ago, N d ago.
func Ago(t, now time.Time) string {
	min := int(now.Sub(t) / time.Minute)
	switch {
	case min < 1:
		return "just now"
	case min < 60:
		return fmt.Sprintf("%d min ago", min)
	case min < 1440:
		return fmt.Sprintf("%d h ago", min/60)
	}
	return fmt.Sprintf("%d d ago", min/1440)
}

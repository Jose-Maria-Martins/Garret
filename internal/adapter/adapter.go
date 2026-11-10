// Package adapter defines the event type and the Adapter interface.
package adapter

import (
	"sort"
	"time"
)

// Event is one normalised row.
type Event struct {
	TS         time.Time
	Agent      string
	SessionID  string
	Cwd        string
	Phase      string // before | after | failed | none
	Kind       string
	ToolName   string
	Target     string
	Domain     string
	OK         *bool
	BytesIn    *int64
	BytesOut   *int64
	DurationMS *int64
}

// InstallOpts says where to install and which binary is running.
type InstallOpts struct {
	SettingsPath string
	BinaryPath   string
	Out          func(format string, args ...any) // progress lines; may be nil
}

// Printf writes a progress line when Out is set.
func (o InstallOpts) Printf(format string, args ...any) {
	if o.Out != nil {
		o.Out(format, args...)
	}
}

// InstallStatus describes the install state of one adapter.
type InstallStatus struct {
	Installed bool
	Events    []string // events that have a Garret hook
	Detail    string
}

// Adapter turns one agent's hook payloads into events and manages its hooks.
type Adapter interface {
	Name() string
	Normalize(raw []byte) ([]Event, error) // TS is left zero; the caller sets it to the receive time
	Install(opts InstallOpts) error
	Uninstall(opts InstallOpts) error
	Status(opts InstallOpts) (InstallStatus, error)
}

var registry = map[string]Adapter{}

// Register adds an adapter.
func Register(a Adapter) { registry[a.Name()] = a }

// Get returns the adapter with the given name.
func Get(name string) (Adapter, bool) {
	a, ok := registry[name]
	return a, ok
}

// Names returns the registered adapter names, sorted.
func Names() []string {
	var n []string
	for k := range registry {
		n = append(n, k)
	}
	sort.Strings(n)
	return n
}

// Derive normalises one raw payload with the named adapter and stamps each event
// with the receive time and agent name. Live ingestion and rebuild both use it.
func Derive(agent string, receivedAt time.Time, raw []byte) ([]Event, error) {
	a, ok := Get(agent)
	if !ok {
		return nil, nil
	}
	evs, err := a.Normalize(raw)
	if err != nil {
		return nil, err
	}
	for i := range evs {
		evs[i].TS = receivedAt
		evs[i].Agent = agent
	}
	return evs, nil
}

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

	ToolUseID string // pairs the before and after rows of one call
	PromptID  string // the message the event belongs to
	Mode      string // the permission mode
	AgentID   string // the subagent that acted, "" for the main loop
	AgentType string
	SpawnedID string // the subagent an Agent call started
	MCPName   string
	MCPSource string
	Partial   bool // a Read that started at an offset
}

// InstallOpts says where to install and which binary is running.
type InstallOpts struct {
	SettingsPath string
	BinaryPath   string
	Telemetry    bool                             // Install also turns on the agent's usage telemetry to the recorder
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
	Telemetry bool     // the agent's usage telemetry is set to send to the recorder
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

// internal holds sources that only Garret itself writes (the file watcher and the
// session inventory). They derive events like an adapter but are not in the
// registry, so /hooks/{agent} answers 404 for them and web clients cannot forge them.
var internal = map[string]func(raw []byte) ([]Event, error){}

// RegisterInternal adds a derive function for an internal source.
func RegisterInternal(name string, derive func(raw []byte) ([]Event, error)) {
	internal[name] = derive
}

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
	var evs []Event
	var err error
	if f, ok := internal[agent]; ok {
		evs, err = f(raw)
	} else if a, ok := Get(agent); ok {
		evs, err = a.Normalize(raw)
	} else {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	for i := range evs {
		evs[i].TS = receivedAt
		evs[i].Agent = agent
	}
	return evs, nil
}

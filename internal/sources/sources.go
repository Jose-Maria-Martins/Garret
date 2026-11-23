// Package sources says what Garret listens to: the agents' hooks, their usage telemetry
// and Cowork. The status command and the Data page share it.
package sources

import (
	"fmt"

	"github.com/Jose-Maria-Martins/Garret/internal/adapter"
)

// Hook is the state of one agent's hooks.
type Hook struct {
	Agent     string `json:"agent"`
	Installed bool   `json:"installed"`
	Telemetry bool   `json:"telemetry"`
	Detail    string `json:"detail"`
	Error     string `json:"error,omitempty"`
}

// Hooks reads each known agent's settings file. An empty settingsPath means the agent's
// own default file.
func Hooks(settingsPath string) []Hook {
	var out []Hook
	for _, n := range adapter.Names() {
		a, _ := adapter.Get(n)
		is, err := a.Status(adapter.InstallOpts{SettingsPath: settingsPath})
		h := Hook{Agent: n, Installed: is.Installed, Telemetry: is.Telemetry, Detail: is.Detail}
		if err != nil {
			h = Hook{Agent: n, Error: err.Error()}
		}
		out = append(out, h)
	}
	return out
}

// CoworkLine says how many Cowork sessions were recorded. Without any, it tells whether
// the app's session file exists at all.
func CoworkLine(n int, last string, files []string) string {
	switch {
	case n > 0:
		return fmt.Sprintf("cowork: %d sessions seen, last %s", n, last)
	case len(files) == 0:
		return "cowork: none (session file not found)"
	}
	return "cowork: no sessions seen"
}

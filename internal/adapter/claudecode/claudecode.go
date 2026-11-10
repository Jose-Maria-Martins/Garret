// Package claudecode is the Claude Code adapter.
package claudecode

import "github.com/Jose-Maria-Martins/Garret/internal/adapter"

// Name is the adapter name, also used in the hook URL.
const Name = "claude-code"

// Adapter implements adapter.Adapter for Claude Code.
type Adapter struct{}

func init() { adapter.Register(&Adapter{}) }

// Name returns the adapter name.
func (a *Adapter) Name() string { return Name }

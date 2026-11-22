//go:build !windows

package tray

import "context"

// Run does nothing on this OS: there is no tray icon yet.
func Run(ctx context.Context, opts Options) error { return nil }

// PostQuit reports that there is no tray window.
func PostQuit() bool { return false }

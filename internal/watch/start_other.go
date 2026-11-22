//go:build !windows

package watch

import "errors"

// startRoot is not implemented on this OS yet: the watcher opens nothing.
func startRoot(root string, out func(RawEvent)) (func(), error) {
	return nil, errors.New("file watching is not supported on this OS yet")
}

//go:build !windows

package background

import (
	"errors"
	"os"
)

var errUnsupported = errors.New("not supported on this OS yet")

// Start is not supported on this OS yet.
func Start(exe string, log *os.File) error { return errUnsupported }

// SystemProc cannot look at processes on this OS yet.
func SystemProc() Proc {
	return Proc{Image: func(int) (string, error) { return "", errUnsupported }, Kill: killPID}
}

// Package background holds what running the recorder without a window needs: the
// log file, the PID file and stopping a running recorder by its PID.
package background

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const (
	// LogFile and PIDFile are the names inside the data folder.
	LogFile = "garret.log"
	PIDFile = "garret.pid"
	// MaxLog is the size above which the log is emptied when a background recorder starts.
	MaxLog = 5 << 20
)

// OpenLog opens <dir>/garret.log for appending, emptying it first if it is larger than max.
func OpenLog(dir string, max int64) (*os.File, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	flags := os.O_CREATE | os.O_WRONLY | os.O_APPEND
	if fi, err := os.Stat(filepath.Join(dir, LogFile)); err == nil && fi.Size() > max {
		flags = os.O_CREATE | os.O_WRONLY | os.O_TRUNC
	}
	return os.OpenFile(filepath.Join(dir, LogFile), flags, 0o600)
}

// WritePID records the running process's PID in <dir>/garret.pid.
func WritePID(dir string) error {
	return os.WriteFile(filepath.Join(dir, PIDFile), []byte(strconv.Itoa(os.Getpid())), 0o600)
}

// RemovePID deletes the PID file if it still names this process, so a recorder that
// lost the race for the port cannot remove the file of the one that is running.
func RemovePID(dir string) {
	if pid, err := ReadPID(dir); err == nil && pid == os.Getpid() {
		os.Remove(filepath.Join(dir, PIDFile))
	}
}

// ReadPID returns the PID in <dir>/garret.pid.
func ReadPID(dir string) (int, error) {
	b, err := os.ReadFile(filepath.Join(dir, PIDFile))
	if err != nil {
		return 0, err
	}
	return strconv.Atoi(strings.TrimSpace(string(b)))
}

// Proc is how Stop looks at and ends a process. Tests replace it.
type Proc struct {
	Image func(pid int) (string, error) // full path of the process's program; an error if it is not running
	Kill  func(pid int) error
	// Quit asks the recorder to stop by itself, the way its tray menu does, and says
	// whether there was anyone to ask. Nil: no graceful stop, kill at once.
	Quit func() bool
	// Timeout is how long Stop waits for the process to go after Quit.
	Timeout time.Duration
}

// Stop ends the recorder named in <dir>/garret.pid, but only if that process is
// running a program called wantExe (compared by file name, ignoring case), so a
// recycled PID never gets another program killed. It first asks the recorder to quit
// (so it drains its queue) and waits up to p.Timeout; only if that is not possible or
// the process stays does it kill it. It returns what it did.
func Stop(dir, wantExe string, p Proc) (string, error) {
	pid, err := ReadPID(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return "no recorder to stop (no PID file)", nil
		}
		return "", fmt.Errorf("read PID file: %w", err)
	}
	pidPath := filepath.Join(dir, PIDFile)
	image, err := p.Image(pid)
	if err != nil {
		os.Remove(pidPath)
		return fmt.Sprintf("process %d is not running; removed the stale PID file", pid), nil
	}
	if !strings.EqualFold(filepath.Base(image), filepath.Base(wantExe)) {
		os.Remove(pidPath)
		return fmt.Sprintf("process %d is %s, not %s; left it alone and removed the stale PID file", pid, filepath.Base(image), filepath.Base(wantExe)), nil
	}
	if p.Quit != nil && p.Quit() {
		deadline := time.Now().Add(p.Timeout)
		for {
			_, imgErr := p.Image(pid)
			_, statErr := os.Stat(pidPath)
			if imgErr != nil || statErr != nil {
				os.Remove(pidPath)
				return fmt.Sprintf("stopped the recorder cleanly (process %d)", pid), nil
			}
			if time.Now().After(deadline) {
				break
			}
			time.Sleep(50 * time.Millisecond)
		}
	}
	if err := p.Kill(pid); err != nil {
		return "", fmt.Errorf("stop process %d: %w", pid, err)
	}
	os.Remove(pidPath)
	return fmt.Sprintf("stopped the recorder (process %d)", pid), nil
}

func killPID(pid int) error {
	p, err := os.FindProcess(pid)
	if err != nil {
		return err
	}
	return p.Kill()
}

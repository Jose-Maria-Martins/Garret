// Package autostart starts Garret with Windows: a value in the per-user Run key that
// runs a copy of garret.exe in the background. All registry and process work goes
// through the Sys interface so tests never touch the real registry.
package autostart

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/Jose-Maria-Martins/Garret/internal/wmi"
)

const (
	// RunKey is the per-user key Windows reads at sign-in.
	RunKey = `HKCU\Software\Microsoft\Windows\CurrentVersion\Run`
	// ValueName is the name of Garret's value in RunKey.
	ValueName = "Garret"
)

// Sys is everything autostart does to the machine.
type Sys interface {
	RegSet(command string) error                       // write the Run value
	RegDelete() error                                  // delete the Run value
	RegQuery() (command string, found bool, err error) // read the Run value
	CopyExe(src, dst string) error                     // copy the program, replacing dst
	StartBackground(exe string) error                  // run `exe serve --background`
}

// Options are the inputs of On, Off and Status.
type Options struct {
	Sys          Sys
	Exe          string      // the running program
	LocalAppData string      // %LOCALAPPDATA%
	TempDir      string      // os.TempDir()
	Running      func() bool // is a recorder answering on its port?
	Out          func(format string, args ...any)
}

func (o Options) printf(format string, args ...any) {
	if o.Out != nil {
		o.Out(format, args...)
	}
}

// CommandLine is the Run value for a program path.
func CommandLine(exe string) string { return `"` + exe + `" serve --background` }

// InstallPath is where `autostart on` keeps its copy of the program.
func InstallPath(localAppData string) string {
	return filepath.Join(localAppData, "Programs", "garret", "garret.exe")
}

// IsGoRun reports whether exe looks like a `go run` build, which is deleted when it
// ends: it is under the temp folder or in a go-build folder.
func IsGoRun(exe, tempDir string) bool {
	e := strings.ToLower(filepath.ToSlash(filepath.Clean(exe)))
	if tempDir != "" {
		t := strings.ToLower(filepath.ToSlash(filepath.Clean(tempDir))) + "/"
		if strings.HasPrefix(e, t) {
			return true
		}
	}
	return strings.Contains(e, "/go-build")
}

// On copies the running program to the install path, sets the Run value and starts
// the recorder now if none is running. It prints every change.
func On(o Options) error {
	if IsGoRun(o.Exe, o.TempDir) {
		return errors.New("this is a temporary `go run` build; build it first (go build -o garret.exe ./cmd/garret) and run garret.exe autostart on")
	}
	dst := InstallPath(o.LocalAppData)
	if !strings.EqualFold(filepath.Clean(o.Exe), filepath.Clean(dst)) {
		if err := o.Sys.CopyExe(o.Exe, dst); err != nil {
			return fmt.Errorf("copy program: %w", err)
		}
		o.printf("copied %s to %s", o.Exe, dst)
	}
	cmd := CommandLine(dst)
	if err := o.Sys.RegSet(cmd); err != nil {
		return fmt.Errorf("set Run value: %w", err)
	}
	o.printf(`set %s\%s = %s`, RunKey, ValueName, cmd)
	if o.Running() {
		o.printf("a recorder is already running; not starting another")
		return nil
	}
	if err := o.Sys.StartBackground(dst); err != nil {
		return fmt.Errorf("start recorder: %w", err)
	}
	o.printf("started %s serve --background", dst)
	return nil
}

// Off deletes the Run value. It leaves the copied program, the data and any running
// recorder alone.
func Off(o Options) error {
	_, found, err := o.Sys.RegQuery()
	if err != nil {
		return err
	}
	if !found {
		o.printf("autostart was already off (no %s value)", ValueName)
		return nil
	}
	if err := o.Sys.RegDelete(); err != nil {
		return fmt.Errorf("delete Run value: %w", err)
	}
	o.printf(`deleted %s\%s`, RunKey, ValueName)
	o.printf("left alone: the copy in %s, your data, and any running recorder (stop it with: garret stop)", filepath.Dir(InstallPath(o.LocalAppData)))
	return nil
}

// Status returns whether the Run value exists and its command.
func Status(o Options) (on bool, command string, err error) {
	command, on, err = o.Sys.RegQuery()
	return on, command, err
}

type runFunc func(name string, args ...string) ([]byte, error)

type execSys struct{ run runFunc }

// NewSys returns the Sys that uses WMI (through powershell.exe) and the file system.
// WMI is used because a packaged app such as the Claude desktop app runs its children
// in a container that redirects HKCU writes to a private hive, which Explorer never reads.
func NewSys() Sys {
	return &execSys{run: func(name string, args ...string) ([]byte, error) {
		cmd := exec.Command(name, args...)
		hideWindow(cmd)
		return cmd.CombinedOutput()
	}}
}

// runKeyPath is RunKey without the hive, as StdRegProv takes it.
const runKeyPath = `Software\Microsoft\Windows\CurrentVersion\Run`

func (s *execSys) powershell(script string) ([]byte, error) {
	return s.run("powershell.exe", wmi.Args(script)...)
}

func (s *execSys) RegSet(command string) error {
	out, err := s.powershell(wmi.SetString(wmi.HKCU, runKeyPath, ValueName, command))
	return regErr(out, err)
}

func (s *execSys) RegDelete() error {
	out, err := s.powershell(wmi.DeleteValue(wmi.HKCU, runKeyPath, ValueName))
	return regErr(out, err)
}

// RegQuery reads the value from the real hive (HKEY_USERS\<SID>), so it reports what
// Explorer will see at sign-in. A missing value is "not found", not an error.
func (s *execSys) RegQuery() (string, bool, error) {
	out, err := s.powershell(wmi.GetCurrentUserString(runKeyPath, ValueName))
	if err != nil {
		return "", false, regErr(out, err)
	}
	return parseQuery(string(out))
}

// parseQuery reads the output of wmi.GetCurrentUserString: "found" and the value on the
// next line, or "missing".
func parseQuery(out string) (string, bool, error) {
	lines := strings.Split(strings.TrimSpace(out), "\n")
	switch strings.TrimSpace(lines[0]) {
	case wmi.Missing:
		return "", false, nil
	case wmi.Found:
		if len(lines) > 1 {
			return strings.TrimSpace(lines[1]), true, nil
		}
	}
	return "", false, fmt.Errorf("unexpected answer from WMI: %q", strings.TrimSpace(out))
}

func regErr(out []byte, err error) error {
	if err != nil {
		return fmt.Errorf("%w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// CopyExe replaces dst with a copy of src. A running program cannot be overwritten
// on Windows but can be renamed, so the old copy moves aside to dst+".old" first.
func (s *execSys) CopyExe(src, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	if _, err := os.Stat(dst); err == nil {
		os.Remove(dst + ".old")
		if err := os.Rename(dst, dst+".old"); err != nil {
			return err
		}
	}
	b, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	return os.WriteFile(dst, b, 0o755)
}

// StartBackground runs `exe serve --background`, which starts the real recorder
// detached and returns at once.
func (s *execSys) StartBackground(exe string) error {
	out, err := s.run(exe, "serve", "--background")
	return regErr(out, err)
}

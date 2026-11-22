package autostart

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// fakeSys records what autostart would do to the machine.
type fakeSys struct {
	calls   []string
	value   string
	found   bool
	copyErr error
}

func (f *fakeSys) RegSet(c string) error {
	f.calls = append(f.calls, "set "+c)
	f.value, f.found = c, true
	return nil
}
func (f *fakeSys) RegDelete() error { f.calls = append(f.calls, "delete"); f.found = false; return nil }
func (f *fakeSys) RegQuery() (string, bool, error) {
	return f.value, f.found, nil
}
func (f *fakeSys) CopyExe(src, dst string) error {
	f.calls = append(f.calls, "copy "+src+" -> "+dst)
	return f.copyErr
}
func (f *fakeSys) StartBackground(exe string) error {
	f.calls = append(f.calls, "start "+exe)
	return nil
}

func opts(f *fakeSys, exe string, running bool) (Options, *[]string) {
	var out []string
	return Options{
		Sys: f, Exe: exe, LocalAppData: filepath.Join(string(filepath.Separator), "L"), TempDir: filepath.Join(string(filepath.Separator), "T"),
		Running: func() bool { return running },
		Out:     func(format string, args ...any) { out = append(out, fmt.Sprintf(format, args...)) },
	}, &out
}

func TestCommandLineAndInstallPath(t *testing.T) {
	if got := CommandLine(`C:\Users\A B\garret.exe`); got != `"C:\Users\A B\garret.exe" serve --background` {
		t.Errorf("command line = %s", got)
	}
	if got := InstallPath(filepath.Join("L")); got != filepath.Join("L", "Programs", "garret", "garret.exe") {
		t.Errorf("install path = %s", got)
	}
}

func TestIsGoRun(t *testing.T) {
	temp := filepath.Join(string(filepath.Separator), "T")
	for exe, want := range map[string]bool{
		filepath.Join(temp, "go-build123", "b001", "exe", "garret.exe"):                     true,
		filepath.Join(temp, "anything", "garret.exe"):                                       true,
		filepath.Join(string(filepath.Separator), "c", "cache", "go-build", "ab", "garret"): true,
		filepath.Join(string(filepath.Separator), "src", "garret", "garret.exe"):            false,
		filepath.Join(string(filepath.Separator), "Tools", "garret.exe"):                    false, // prefix of the temp name only
	} {
		if got := IsGoRun(exe, temp); got != want {
			t.Errorf("IsGoRun(%s) = %v, want %v", exe, got, want)
		}
	}
}

func TestOnRefusesGoRunBuild(t *testing.T) {
	f := &fakeSys{}
	o, _ := opts(f, filepath.Join(string(filepath.Separator), "T", "go-build1", "garret.exe"), false)
	err := On(o)
	if err == nil || !strings.Contains(err.Error(), "go build") {
		t.Fatalf("err = %v", err)
	}
	if len(f.calls) != 0 {
		t.Errorf("changed things anyway: %v", f.calls)
	}
}

func TestOnCopiesSetsValueAndStarts(t *testing.T) {
	f := &fakeSys{}
	exe := filepath.Join(string(filepath.Separator), "src", "garret.exe")
	o, out := opts(f, exe, false)
	if err := On(o); err != nil {
		t.Fatal(err)
	}
	dst := InstallPath(o.LocalAppData)
	want := []string{"copy " + exe + " -> " + dst, "set " + CommandLine(dst), "start " + dst}
	if strings.Join(f.calls, "|") != strings.Join(want, "|") {
		t.Errorf("calls = %v\nwant    %v", f.calls, want)
	}
	if len(*out) != 3 {
		t.Errorf("printed %d lines, want one per change: %v", len(*out), *out)
	}
}

func TestOnDoesNotStartSecondRecorderOrCopyOverItself(t *testing.T) {
	f := &fakeSys{}
	o, _ := opts(f, InstallPath(filepath.Join(string(filepath.Separator), "L")), true)
	if err := On(o); err != nil {
		t.Fatal(err)
	}
	if len(f.calls) != 1 || !strings.HasPrefix(f.calls[0], "set ") {
		t.Errorf("calls = %v, want only the registry write", f.calls)
	}
}

// The tray calls On from the installed copy while it is the recorder. Whatever the
// spelling of the path, it must only set the Run value.
func TestOnFromInstalledCopyOnlySetsRunValue(t *testing.T) {
	local := filepath.Join(string(filepath.Separator), "L")
	installed := InstallPath(local)
	for name, exe := range map[string]string{
		"exact":      installed,
		"other case": strings.ToUpper(installed),
		"unclean":    filepath.Join(filepath.Dir(installed), ".", "garret.exe"),
	} {
		f := &fakeSys{}
		o, _ := opts(f, exe, true)
		o.LocalAppData = local
		if err := On(o); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		want := "set " + CommandLine(installed)
		if len(f.calls) != 1 || f.calls[0] != want {
			t.Errorf("%s: calls = %v, want only %q", name, f.calls, want)
		}
	}
}

func TestOffAndStatus(t *testing.T) {
	f := &fakeSys{}
	o, out := opts(f, filepath.Join(string(filepath.Separator), "src", "garret.exe"), true)
	if on, _, _ := Status(o); on {
		t.Error("status on before anything was set")
	}
	if err := Off(o); err != nil || len(f.calls) != 0 {
		t.Fatalf("off when already off: %v %v", err, f.calls)
	}
	f.value, f.found = `"x" serve --background`, true
	if on, cmd, _ := Status(o); !on || cmd != f.value {
		t.Errorf("status = %v %q", on, cmd)
	}
	*out = nil
	if err := Off(o); err != nil {
		t.Fatal(err)
	}
	if strings.Join(f.calls, "|") != "delete" || f.found {
		t.Errorf("calls = %v", f.calls)
	}
	if !strings.Contains(strings.Join(*out, "\n"), "garret stop") {
		t.Errorf("off should say how to stop the recorder: %v", *out)
	}
}

func TestRegArgsAndParsing(t *testing.T) {
	var calls [][]string
	s := &execSys{run: func(name string, args ...string) ([]byte, error) {
		calls = append(calls, append([]string{name}, args...))
		return []byte("\r\nHKEY_CURRENT_USER\\x\r\n    Garret    REG_SZ    \"C:\\a b\\garret.exe\" serve --background\r\n\r\n"), nil
	}}
	cmd := CommandLine(`C:\a b\garret.exe`)
	s.RegSet(cmd)
	s.RegDelete()
	got, found, err := s.RegQuery()
	if err != nil || !found || got != cmd {
		t.Errorf("query = %q %v %v", got, found, err)
	}
	want := [][]string{
		{"reg.exe", "add", RunKey, "/v", "Garret", "/t", "REG_SZ", "/d", cmd, "/f"},
		{"reg.exe", "delete", RunKey, "/v", "Garret", "/f"},
		{"reg.exe", "query", RunKey, "/v", "Garret"},
	}
	for i := range want {
		if strings.Join(calls[i], "\x00") != strings.Join(want[i], "\x00") {
			t.Errorf("call %d = %q, want %q", i, calls[i], want[i])
		}
	}
}

func TestQueryMissingValueIsNotAnError(t *testing.T) {
	// reg.exe exits with 1 when the value is missing. Make a real ExitError.
	missing := &execSys{run: func(string, ...string) ([]byte, error) {
		self, _ := os.Executable()
		return nil, exec.Command(self, "-test.run=^$", "-test.bogusflag").Run()
	}}
	if _, found, err := missing.RegQuery(); found || err != nil {
		t.Errorf("missing: found=%v err=%v", found, err)
	}
	broken := &execSys{run: func(string, ...string) ([]byte, error) { return nil, errors.New("reg.exe not found") }}
	if _, _, err := broken.RegQuery(); err == nil {
		t.Error("a reg.exe that cannot run must be an error")
	}
}

func TestCopyExeMovesRunningCopyAside(t *testing.T) {
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "src.exe"), filepath.Join(dir, "Programs", "garret", "garret.exe")
	os.WriteFile(src, []byte("new"), 0o755)
	s := &execSys{}
	os.MkdirAll(filepath.Dir(dst), 0o755)
	os.WriteFile(dst, []byte("old"), 0o755)
	if err := s.CopyExe(src, dst); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(dst); string(b) != "new" {
		t.Errorf("dst = %q", b)
	}
	if b, _ := os.ReadFile(dst + ".old"); string(b) != "old" {
		t.Errorf("old copy = %q", b)
	}
}

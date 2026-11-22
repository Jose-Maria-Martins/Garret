package background

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOpenLogTruncatesOnlyWhenLarge(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, LogFile)
	os.WriteFile(path, []byte("0123456789"), 0o600)

	f, err := OpenLog(dir, 10) // exactly at the limit: kept, appended to
	if err != nil {
		t.Fatal(err)
	}
	f.WriteString("ab")
	f.Close()
	if b, _ := os.ReadFile(path); string(b) != "0123456789ab" {
		t.Fatalf("log = %q", b)
	}

	f, err = OpenLog(dir, 10) // now larger than the limit: emptied
	if err != nil {
		t.Fatal(err)
	}
	f.WriteString("new")
	f.Close()
	if b, _ := os.ReadFile(path); string(b) != "new" {
		t.Fatalf("log = %q", b)
	}
}

func TestPIDFileOnlyRemovedByItsOwner(t *testing.T) {
	dir := t.TempDir()
	if err := WritePID(dir); err != nil {
		t.Fatal(err)
	}
	if pid, err := ReadPID(dir); err != nil || pid != os.Getpid() {
		t.Fatalf("pid = %d, %v", pid, err)
	}
	// A recorder that lost the race for the port must not delete the winner's file.
	os.WriteFile(filepath.Join(dir, PIDFile), []byte("999999"), 0o600)
	RemovePID(dir)
	if _, err := os.Stat(filepath.Join(dir, PIDFile)); err != nil {
		t.Fatal("removed another process's PID file")
	}
	WritePID(dir)
	RemovePID(dir)
	if _, err := os.Stat(filepath.Join(dir, PIDFile)); err == nil {
		t.Fatal("own PID file left behind")
	}
}

type fakeProc struct {
	image  string
	imgErr error
	killed []int
}

func (f *fakeProc) proc() Proc {
	return Proc{
		Image: func(int) (string, error) { return f.image, f.imgErr },
		Kill:  func(pid int) error { f.killed = append(f.killed, pid); return nil },
	}
}

func TestStop(t *testing.T) {
	pidPath := func(d string) string { return filepath.Join(d, PIDFile) }
	put := func(d, pid string) { os.WriteFile(pidPath(d), []byte(pid+"\n"), 0o600) }

	t.Run("no pid file", func(t *testing.T) {
		msg, err := Stop(t.TempDir(), "garret.exe", (&fakeProc{}).proc())
		if err != nil || !strings.Contains(msg, "no recorder") {
			t.Errorf("%q %v", msg, err)
		}
	})
	t.Run("garret is killed and the file removed", func(t *testing.T) {
		d := t.TempDir()
		put(d, "4242")
		f := &fakeProc{image: `C:\Users\x\AppData\Local\Programs\garret\GARRET.EXE`}
		msg, err := Stop(d, "garret.exe", f.proc())
		if err != nil || len(f.killed) != 1 || f.killed[0] != 4242 || !strings.Contains(msg, "4242") {
			t.Errorf("%q %v killed=%v", msg, err, f.killed)
		}
		if _, err := os.Stat(pidPath(d)); err == nil {
			t.Error("PID file left")
		}
	})
	t.Run("another program with that pid is left alone", func(t *testing.T) {
		d := t.TempDir()
		put(d, "4242")
		f := &fakeProc{image: `C:\Windows\notepad.exe`}
		msg, err := Stop(d, "garret.exe", f.proc())
		if err != nil || len(f.killed) != 0 || !strings.Contains(msg, "notepad.exe") {
			t.Errorf("%q %v killed=%v", msg, err, f.killed)
		}
		if _, err := os.Stat(pidPath(d)); err == nil {
			t.Error("stale PID file left")
		}
	})
	t.Run("dead process", func(t *testing.T) {
		d := t.TempDir()
		put(d, "4242")
		f := &fakeProc{imgErr: errors.New("no such process")}
		msg, err := Stop(d, "garret.exe", f.proc())
		if err != nil || len(f.killed) != 0 || !strings.Contains(msg, "not running") {
			t.Errorf("%q %v killed=%v", msg, err, f.killed)
		}
	})
	t.Run("garbage in the file", func(t *testing.T) {
		d := t.TempDir()
		put(d, "abc")
		if _, err := Stop(d, "garret.exe", (&fakeProc{}).proc()); err == nil {
			t.Error("want an error for an unreadable PID file")
		}
	})
}

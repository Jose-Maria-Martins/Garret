//go:build windows

package watch

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestWindowsSeesCreatedAndModifiedFile watches a real temp folder through
// ReadDirectoryChanges.
func TestWindowsSeesCreatedAndModifiedFile(t *testing.T) {
	proj := t.TempDir()
	got := make(chan Change, 16)
	w := New(Options{Emit: func(c Change) { got <- c }, DataDir: t.TempDir(), Home: t.TempDir()})
	w.Start()
	defer w.Stop()
	w.Note("S", proj, time.Now(), false)

	file := filepath.Join(proj, "a.go")
	waitFor := func(op string) {
		t.Helper()
		deadline := time.After(5 * time.Second)
		for {
			select {
			case c := <-got:
				if samePath(c.Path, file) && c.SessionID == "S" {
					for _, o := range c.Ops {
						if o == op {
							return
						}
					}
				}
			case <-deadline:
				t.Fatalf("no %q change for %s within 5 seconds", op, file)
			}
		}
	}
	// The watcher opens the folder in its own goroutine; give it a moment first.
	time.Sleep(500 * time.Millisecond)
	if err := os.WriteFile(file, []byte("one"), 0o600); err != nil {
		t.Fatal(err)
	}
	waitFor("created")
	if err := os.WriteFile(file, []byte("two, longer"), 0o600); err != nil {
		t.Fatal(err)
	}
	waitFor("modified")
}

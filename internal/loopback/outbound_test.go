package loopback

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Only internal/loopback may open an outbound connection.
func TestNoOutboundConnectionsOutsideLoopback(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	banned := []string{"http.Client", "http.Get", "http.Post", "http.NewRequest", "http.DefaultClient", "net.Dial", "net.DialTimeout"}
	loop := filepath.Join(root, "internal", "loopback")
	checked := 0
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if path == loop {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		checked++
		for _, b := range banned {
			if strings.Contains(string(data), b) {
				t.Errorf("%s uses %s; only internal/loopback may", path, b)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if checked < 5 {
		t.Fatalf("only %d files checked; wrong root?", checked)
	}
}

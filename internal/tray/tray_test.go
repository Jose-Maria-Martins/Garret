package tray

import (
	"os"
	"testing"
	"time"
)

func TestTooltip(t *testing.T) {
	now := time.Date(2026, 11, 22, 12, 0, 0, 0, time.UTC)
	ago := func(d time.Duration) Status { return Status{LastEvent: now.Add(-d)} }
	for _, c := range []struct {
		s    Status
		want string
	}{
		{Status{}, "Garret: recording, no events yet"},
		{Status{Dropped: 3}, "Garret: recording, no events yet, 3 dropped"},
		{ago(0), "Garret: recording, last event just now"},
		{ago(59 * time.Second), "Garret: recording, last event just now"},
		{ago(-time.Minute), "Garret: recording, last event just now"},
		{ago(time.Minute), "Garret: recording, last event 1 min ago"},
		{ago(3*time.Minute + 20*time.Second), "Garret: recording, last event 3 min ago"},
		{ago(59 * time.Minute), "Garret: recording, last event 59 min ago"},
		{ago(time.Hour), "Garret: recording, last event 1 h ago"},
		{ago(23*time.Hour + 59*time.Minute), "Garret: recording, last event 23 h ago"},
		{ago(24 * time.Hour), "Garret: recording, last event 1 d ago"},
		{ago(50 * time.Hour), "Garret: recording, last event 2 d ago"},
		{Status{LastEvent: now.Add(-5 * time.Minute), Dropped: 12}, "Garret: recording, last event 5 min ago, 12 dropped"},
	} {
		if got := Tooltip(c.s, now); got != c.want {
			t.Errorf("Tooltip(%+v) = %q, want %q", c.s, got, c.want)
		}
		if len(Tooltip(c.s, now)) > 127 {
			t.Errorf("tooltip too long: %q", Tooltip(c.s, now))
		}
	}
}

func TestParseICOOfTheRealFile(t *testing.T) {
	b, err := os.ReadFile("garret.ico")
	if err != nil {
		t.Fatal(err)
	}
	imgs, err := parseICO(b)
	if err != nil {
		t.Fatal(err)
	}
	var sizes []int
	for _, im := range imgs {
		sizes = append(sizes, im.Size)
		if len(im.Data) < 40 {
			t.Errorf("%d px picture has only %d bytes", im.Size, len(im.Data))
		}
	}
	want := []int{16, 20, 24, 28, 32, 36, 40, 48}
	if len(sizes) != len(want) {
		t.Fatalf("sizes = %v, want %v", sizes, want)
	}
	for i := range want {
		if sizes[i] != want[i] {
			t.Fatalf("sizes = %v, want %v", sizes, want)
		}
	}
}

func TestParseICORejectsBadFiles(t *testing.T) {
	entry := func(w byte, size, off uint32) []byte {
		return []byte{w, w, 0, 0, 1, 0, 32, 0, byte(size), byte(size >> 8), byte(size >> 16), byte(size >> 24),
			byte(off), byte(off >> 8), byte(off >> 16), byte(off >> 24)}
	}
	hdr := []byte{0, 0, 1, 0, 1, 0}
	for name, b := range map[string][]byte{
		"empty":             nil,
		"not an icon":       []byte("GIF89a......"),
		"cursor":            {0, 0, 2, 0, 1, 0},
		"no entries":        {0, 0, 1, 0, 0, 0},
		"directory cut off": append(append([]byte{}, hdr...), 16, 16),
		"data past the end": append(append([]byte{}, hdr...), entry(16, 100, 22)...),
		"offset past end":   append(append([]byte{}, hdr...), entry(16, 1, 9999)...),
	} {
		if _, err := parseICO(b); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	ok := append(append(append([]byte{}, hdr...), entry(0, 2, 22)...), 'x', 'y')
	imgs, err := parseICO(ok)
	if err != nil || len(imgs) != 1 || imgs[0].Size != 256 || string(imgs[0].Data) != "xy" {
		t.Errorf("good file: %+v %v", imgs, err)
	}
}

func TestPickIcon(t *testing.T) {
	imgs := []iconImage{{Size: 16}, {Size: 20}, {Size: 24}, {Size: 32}, {Size: 40}, {Size: 48}}
	for want, size := range map[int]int{
		16: 16, 20: 20, 24: 24, 32: 32, // exact
		17: 20, 21: 24, 25: 32, 33: 40, 1: 16, // next larger
		49: 48, 256: 48, // nothing larger: the largest
	} {
		got, ok := pickIcon(imgs, want)
		if !ok || got.Size != size {
			t.Errorf("pickIcon(%d) = %d, want %d", want, got.Size, size)
		}
	}
	// Order in the file does not matter.
	rev := []iconImage{{Size: 48}, {Size: 24}, {Size: 16}}
	if got, _ := pickIcon(rev, 20); got.Size != 24 {
		t.Errorf("unordered: got %d, want 24", got.Size)
	}
	if _, ok := pickIcon(nil, 16); ok {
		t.Error("picked from nothing")
	}
}

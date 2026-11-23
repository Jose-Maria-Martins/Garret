package main

import (
	"testing"

	"github.com/Jose-Maria-Martins/Garret/internal/store"
)

func TestFormatDataLine(t *testing.T) {
	got := formatDataLine(store.DataInfo{
		DBBytes: 7 << 20, WALBytes: 4 << 20, SHMBytes: 32 << 10,
		FullSince: "2026-11-10T12:00:00.000Z", EventsSince: "2026-11-02T12:00:00.000Z",
	})
	want := "data: 11.0 MB on disk (database 7.0 MB, write-ahead log 4.0 MB, log index 32.0 KB), full payloads since 2026-11-10, events since 2026-11-02"
	if got != want {
		t.Errorf("got  %q\nwant %q", got, want)
	}

	empty := formatDataLine(store.DataInfo{DBBytes: 4096})
	if want := "data: 4.0 KB on disk (database 4.0 KB, write-ahead log 0 B, log index 0 B), nothing recorded yet"; empty != want {
		t.Errorf("got  %q\nwant %q", empty, want)
	}
}

func TestHumanBytes(t *testing.T) {
	for n, want := range map[int64]string{0: "0 B", 1023: "1023 B", 1024: "1.0 KB", 1536: "1.5 KB", 1 << 20: "1.0 MB", 5 << 30: "5.0 GB"} {
		if got := humanBytes(n); got != want {
			t.Errorf("humanBytes(%d) = %q, want %q", n, got, want)
		}
	}
}

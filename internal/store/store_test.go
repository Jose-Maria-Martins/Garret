package store_test

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/Jose-Maria-Martins/Garret/internal/adapter"
	_ "github.com/Jose-Maria-Martins/Garret/internal/adapter/claudecode"
	"github.com/Jose-Maria-Martins/Garret/internal/store"
)

func TestRebuildMatchesLiveIngestion(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	files, _ := filepath.Glob(filepath.Join("..", "..", "testdata", "claude-code", "*.json"))
	if len(files) == 0 {
		t.Fatal("no fixtures")
	}
	at := time.Date(2026, 11, 10, 9, 0, 0, 0, time.UTC)
	for i, f := range files {
		data, _ := os.ReadFile(f)
		ts := at.Add(time.Duration(i) * time.Second)
		id, err := st.InsertRaw("claude-code", ts, data)
		if err != nil {
			t.Fatal(err)
		}
		evs, err := adapter.Derive("claude-code", ts, data) // what the live writer does
		if err != nil {
			t.Fatal(err)
		}
		if err := st.InsertEvents(id, evs); err != nil {
			t.Fatal(err)
		}
	}
	live, err := st.AllEvents()
	if err != nil || len(live) != len(files) {
		t.Fatalf("live events: %d, %v", len(live), err)
	}

	raws, evs, err := st.Rebuild()
	if err != nil || raws != len(files) || evs != len(files) {
		t.Fatalf("rebuild: %d raw, %d events, %v", raws, evs, err)
	}
	rebuilt, _ := st.AllEvents()
	if !reflect.DeepEqual(live, rebuilt) {
		t.Errorf("rebuilt events differ from live events")
	}
}

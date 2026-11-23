package store_test

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Jose-Maria-Martins/Garret/internal/adapter"
	"github.com/Jose-Maria-Martins/Garret/internal/store"
	"github.com/Jose-Maria-Martins/Garret/internal/telemetry"
)

var pruneNow = time.Date(2026, 11, 23, 12, 0, 0, 0, time.UTC)

func ago(days int) time.Time { return pruneNow.AddDate(0, 0, -days) }

// text is a JSON string value of n letters: n+2 bytes once quoted.
func text(n int) string { return strings.Repeat("a", n) }

func hook(t *testing.T, tool string, input, response any) string {
	t.Helper()
	m := map[string]any{"session_id": "s1", "hook_event_name": "PostToolUse", "tool_name": tool, "tool_input": input}
	if response != nil {
		m["tool_response"] = response
	}
	b, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// replLen is the length of {"len":N,"sha256":"<64 hex>"} for an N with the given digits.
func replLen(digits int) int { return len(`{"len":`) + digits + len(`,"sha256":"`) + 64 + len(`"}`) }

func raw(t *testing.T, st *store.Store, agent string, at time.Time, payload string) int64 {
	t.Helper()
	id, err := st.InsertRaw(agent, at, []byte(payload))
	if err != nil {
		t.Fatal(err)
	}
	return id
}

// rawRowBytes is the estimate for one raw row: payload, the 24 byte time, the agent and one number.
func rawRowBytes(agent, payload string) int64 { return int64(len(payload) + 24 + len(agent) + 8) }

// pruneFixture fills a store with rows at known ages for now = pruneNow, full 30 and keep 365 days.
func pruneFixture(t *testing.T, dir string) {
	t.Helper()
	st, err := store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	full, keep := ago(30), ago(365)

	// Full tier: untouched.
	raw(t, st, "claude-code", ago(10), hook(t, "Read", map[string]any{"file_path": "/a"}, text(5000)))
	// Exactly on the full cutoff: not older, so still full.
	raw(t, st, "claude-code", full, hook(t, "Read", map[string]any{"file_path": "/a"}, text(5000)))

	// Slim tier. A string of n letters is n+2 bytes quoted; the replacement is 87 or 88 bytes.
	raw(t, st, "claude-code", ago(40), hook(t, "Read", map[string]any{"file_path": "/a"}, text(1000))) // 1002-88 = 914
	raw(t, st, "claude-code", ago(40), hook(t, "Write", map[string]any{"file_path": "/a", "content": text(2000)}, text(300)))
	// 2002-88 = 1914 for the content, 302-87 = 215 for the response.
	raw(t, st, "claude-code", ago(40), hook(t, "Edit", map[string]any{"file_path": "/a", "old_string": text(500), "new_string": text(600)}, map[string]any{"filePath": "x"}))
	// 502-87 = 415 and 602-87 = 515; the 16 byte response stays.
	raw(t, st, "claude-code", ago(40), hook(t, "MultiEdit", map[string]any{"file_path": "/a", "edits": []map[string]any{
		{"old_string": text(100), "new_string": text(100)},
		{"old_string": text(200), "new_string": text(50)},
	}}, nil)) // 102-87 = 15 twice, 202-87 = 115, and 52 bytes is smaller than its replacement: 0
	raw(t, st, "claude-code", ago(40), hook(t, "Bash", map[string]any{"command": "ls", "content": text(900)}, nil)) // no tool_response; content is only slimmed for Write
	raw(t, st, "claude-code", ago(40), hook(t, "Bash", map[string]any{"command": "ls"}, "ok"))                      // smaller than its replacement: 0
	// Exactly on the keep cutoff: not older, so slimmed and not deleted.
	raw(t, st, "claude-code", keep, hook(t, "Bash", map[string]any{"command": "ls"}, nil))

	// Never slimmed, whatever their size.
	raw(t, st, "fs", ago(40), `{"root":"/p","path":"/p/x","ops":["modified"],"pad":"`+text(3000)+`"}`)
	raw(t, st, "cowork", ago(40), `{"session_id":"c1","folders":["/p"],"pad":"`+text(3000)+`"}`)
	raw(t, st, "inventory", ago(40), `{"session_id":"i1","cwd":"/p","pad":"`+text(3000)+`"}`)
	// An old inventory that a link points to is kept, and so is the link.
	pinned := raw(t, st, "inventory", ago(400), `{"session_id":"i0","cwd":"/p","pad":"`+text(3000)+`"}`)
	raw(t, st, "inventory", ago(40), fmt.Sprintf(`{"session_id":"i2","cwd":"/p","same_as":%d}`, pinned))

	// Older than the keep cutoff, deleted: the sizes are in wantOld.
	for _, r := range oldRaw(t) {
		raw(t, st, r.agent, ago(400), r.payload)
	}

	// Events.
	ev := func(at time.Time) adapter.Event {
		return adapter.Event{TS: at, Agent: "claude-code", SessionID: "s1", Cwd: "/p", Phase: "after", Kind: "shell", ToolName: "Bash", Target: "ls"}
	}
	for _, at := range []time.Time{ago(10), ago(40), ago(400), ago(400), ago(500)} {
		if err := st.InsertEvents(1, []adapter.Event{ev(at)}); err != nil {
			t.Fatal(err)
		}
	}

	// Telemetry and model requests.
	api := func(id string) *telemetry.APIRequest { return &telemetry.APIRequest{Model: "opus", RequestID: id} }
	rec := func(at time.Time, a *telemetry.APIRequest) telemetry.Record {
		return telemetry.Record{TS: at, Name: "tool_result", SessionID: "s1", Service: "claude-code", Attrs: map[string]any{"k": "v"}, API: a}
	}
	for _, c := range []struct {
		at time.Time
		a  *telemetry.APIRequest
	}{
		{ago(10), api("r0")}, {ago(40), api("r1")}, {ago(40), nil},
		{ago(400), api("r2")}, {ago(500), api("r3")}, {ago(500), nil}, {ago(600), api("r4")},
	} {
		if err := st.InsertTelemetry(c.at, []telemetry.Record{rec(c.at, c.a)}); err != nil {
			t.Fatal(err)
		}
	}
}

type rawRow struct{ agent, payload string }

func oldRaw(t *testing.T) []rawRow {
	t.Helper()
	return []rawRow{
		{"claude-code", hook(t, "Read", map[string]any{"file_path": "/a"}, text(700))},
		{"fs", `{"root":"/p","path":"/p/old","ops":["created"]}`},
		{"inventory", `{"session_id":"i9","cwd":"/q"}`},
	}
}

func TestPrunePlan(t *testing.T) {
	dir := t.TempDir()
	pruneFixture(t, dir)
	st, err := store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	p, err := st.PrunePlan(pruneNow, 30, 365)
	if err != nil {
		t.Fatal(err)
	}
	check := func(name string, got store.Tier, rows, bytes int64) {
		t.Helper()
		if got.Rows != rows || got.Bytes != bytes {
			t.Errorf("%s: %d rows, %d bytes; want %d rows, %d bytes", name, got.Rows, got.Bytes, rows, bytes)
		}
	}

	// Seven claude-code rows between the cutoffs (six at 40 days, one on the keep cutoff).
	check("slim", p.Slim, 7, 914+1914+215+415+515+15+15+115)

	var oldRawBytes int64
	for _, r := range oldRaw(t) {
		oldRawBytes += rawRowBytes(r.agent, r.payload)
	}
	// The pinned inventory (400 days old) is left out.
	check("raw", p.Raw, 3, oldRawBytes)

	// Each event: 24 time + 11 agent + 2 session + 2 cwd + 5 phase + 5 kind + 4 tool + 2 target + 48 for six numbers.
	check("events", p.Events, 3, 3*(24+11+2+2+5+5+4+2+48))
	// Telemetry row: 24 + 24 + 11 name + 2 session + 11 service + 9 attrs + 8.
	check("telemetry", p.Telemetry, 2, 2*(24+24+11+2+11+9+8))
	check("old telemetry", p.OldTelemetry, 4, 4*(24+24+11+2+11+9+8))
	// Model request: 24 + 2 session + 11 service + 4 model + 2 request id + 64 for eight numbers.
	check("api requests", p.APIRequests, 3, 3*(24+2+11+4+2+64))
	if p.Days != 3 {
		t.Errorf("days = %d, want 3", p.Days)
	}

	want := p.Slim.Bytes + p.Telemetry.Bytes + p.Raw.Bytes + p.Events.Bytes + p.OldTelemetry.Bytes + p.APIRequests.Bytes
	if p.Freed != want {
		t.Errorf("freed = %d, want %d", p.Freed, want)
	}
	if p.DBBefore <= 0 || p.DBAfter != max(p.DBBefore-p.Freed, 0) {
		t.Errorf("size before %d, after %d, freed %d", p.DBBefore, p.DBAfter, p.Freed)
	}
	if !p.FullCutoff.Equal(ago(30)) || !p.KeepCutoff.Equal(ago(365)) {
		t.Errorf("cutoffs %v and %v", p.FullCutoff, p.KeepCutoff)
	}

	// Longer windows move rows out of the tiers.
	p, err = st.PrunePlan(pruneNow, 450, 700)
	if err != nil {
		t.Fatal(err)
	}
	if p.Slim.Rows != 0 || p.Raw.Rows != 0 || p.Events.Rows != 0 || p.APIRequests.Rows != 0 || p.Days != 0 {
		t.Errorf("plan for 450 and 700 days: %+v", p)
	}
}

func dirState(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		b, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		out[e.Name()] = fmt.Sprintf("%d %x", len(b), sha256.Sum256(b))
	}
	return out
}

// The dry run, and the status data line, read the database without changing a byte.
func TestPrunePlanLeavesDatabaseUntouched(t *testing.T) {
	dir := t.TempDir()
	pruneFixture(t, dir)
	before := dirState(t, dir)
	if len(before["garret.db"]) == 0 {
		t.Fatal("no database file")
	}

	st, err := store.OpenReadOnly(dir)
	if err != nil {
		t.Fatal(err)
	}
	p, err := st.PrunePlan(pruneNow, 30, 365)
	if err != nil || p.Freed == 0 {
		t.Fatalf("plan: %+v, %v", p, err)
	}
	if _, err := st.DataInfo(); err != nil {
		t.Fatal(err)
	}
	st.Close()

	after := dirState(t, dir)
	if len(after) != len(before) {
		t.Errorf("files before %v, after %v", before, after)
	}
	for name, sum := range before {
		if after[name] != sum {
			t.Errorf("%s changed", name)
		}
	}
}

func TestOpenReadOnlyRefusesWrites(t *testing.T) {
	dir := t.TempDir()
	pruneFixture(t, dir)
	st, err := store.OpenReadOnly(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if _, err := st.InsertRaw("claude-code", pruneNow, []byte(`{}`)); err == nil {
		t.Error("insert into a read-only store worked")
	}
	if _, err := store.OpenReadOnly(t.TempDir()); err == nil {
		t.Error("opened a folder with no database")
	}
}

func TestDataInfo(t *testing.T) {
	dir := t.TempDir()
	pruneFixture(t, dir)
	st, err := store.OpenReadOnly(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	d, err := st.DataInfo()
	if err != nil {
		t.Fatal(err)
	}
	fi, _ := os.Stat(filepath.Join(dir, "garret.db"))
	if d.DBBytes != fi.Size() || d.DBBytes == 0 {
		t.Errorf("database bytes %d, file %d", d.DBBytes, fi.Size())
	}
	// The oldest raw row is the 400 day one, the oldest event the 500 day one.
	if d.FullSince != store.FormatTime(ago(400)) || d.EventsSince != store.FormatTime(ago(500)) {
		t.Errorf("since %q and %q", d.FullSince, d.EventsSince)
	}
}

// While a read-write store is open (the recorder running), a read-only one sees its rows.
func TestOpenReadOnlyWhileRecording(t *testing.T) {
	dir := t.TempDir()
	rw, err := store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer rw.Close()
	raw(t, rw, "claude-code", ago(40), hook(t, "Read", map[string]any{"file_path": "/a"}, text(1000)))

	ro, err := store.OpenReadOnly(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer ro.Close()
	p, err := ro.PrunePlan(pruneNow, 30, 365)
	if err != nil || p.Slim.Rows != 1 || p.Slim.Bytes != 914 {
		t.Fatalf("plan: %+v, %v", p, err)
	}
}

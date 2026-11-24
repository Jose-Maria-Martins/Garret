package store_test

import (
	"testing"
	"time"

	"github.com/Jose-Maria-Martins/Garret/internal/adapter"
	"github.com/Jose-Maria-Martins/Garret/internal/store"
)

func TestPayloadCountsBetween(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	ts := time.Date(2026, 11, 24, 10, 0, 0, 0, time.Local)
	add := func(phase, kind, tool, payload string) {
		t.Helper()
		id, err := st.InsertRaw("claude-code", ts, []byte(payload))
		if err != nil {
			t.Fatal(err)
		}
		e := adapter.Event{TS: ts, Agent: "claude-code", SessionID: "s", Phase: phase, Kind: kind, ToolName: tool}
		if err := st.InsertEvents(id, []adapter.Event{e}); err != nil {
			t.Fatal(err)
		}
	}
	// Write: 3 lines with a final newline. Edit: 2 lines. MultiEdit: 1 + 2 lines.
	add("after", "file_write", "Write", `{"tool_input":{"file_path":"a.go","content":"a\nb\nc\n"}}`)
	add("after", "file_write", "Edit", `{"tool_input":{"file_path":"a.go","old_string":"x\ny\nz","new_string":"p\nq"}}`)
	add("after", "file_write", "MultiEdit", `{"tool_input":{"edits":[{"new_string":"one"},{"new_string":"a\nb"}]}}`)
	add("before", "file_write", "Write", `{"tool_input":{"content":"ignored\nbefore\nrow\n"}}`) // not finished
	add("failed", "file_write", "Write", `{"tool_input":{"content":"never\nwritten\n"}}`)       // failed: nothing written
	// Screenshots: by tool name, by action, and inside a batch.
	add("after", "mcp_call", "mcp__x__screenshot", `{"tool_input":{}}`)
	add("after", "mcp_call", "mcp__x__computer", `{"tool_input":{"action":"screenshot"}}`)
	add("after", "mcp_call", "mcp__x__computer", `{"tool_input":{"action":"left_click"}}`)
	add("after", "mcp_call", "mcp__x__browser_batch", `{"tool_input":{"actions":[{"name":"computer","input":{"action":"screenshot"}},{"name":"computer","input":{"action":"type"}},{"name":"computer","input":{"action":"screenshot"}}]}}`)
	add("after", "other", "Skill", `{"tool_input":{"skill":"tdd"}}`)
	add("after", "other", "Skill", `{"tool_input":{"skill":"tdd"}}`)
	add("after", "other", "Skill", `{"tool_input":{"skill":"pr"}}`)
	add("after", "other", "Skill", `not json`)

	got, err := st.PayloadCountsBetween(ts.Add(-time.Hour), ts.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if got.Lines != 3+2+3 {
		t.Errorf("lines = %d, want 8", got.Lines)
	}
	if got.Screenshots != 4 {
		t.Errorf("screenshots = %d, want 4", got.Screenshots)
	}
	if got.Skills["tdd"] != 2 || got.Skills["pr"] != 1 || len(got.Skills) != 2 {
		t.Errorf("skills = %v", got.Skills)
	}
	out, err := st.PayloadCountsBetween(ts.Add(time.Hour), ts.Add(2*time.Hour))
	if err != nil || out.Lines != 0 || out.Screenshots != 0 || len(out.Skills) != 0 {
		t.Errorf("outside the range: %+v %v", out, err)
	}
}

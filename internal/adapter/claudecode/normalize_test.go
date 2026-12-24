package claudecode

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Jose-Maria-Martins/Garret/internal/adapter"
)

type want struct {
	kind, phase, target, domain string
	ok                          string // "", "true" or "false"
	tool                        string
}

var expected = map[string]want{
	"session_start":         {kind: "session_start", phase: "none", target: "startup"},
	"session_end":           {kind: "session_end", phase: "none", target: "other"},
	"user_prompt_submit":    {kind: "prompt", phase: "none", target: "Write a function to calculate the factorial of a number"},
	"pre_webfetch":          {kind: "web_fetch", phase: "before", target: "docs.example.com/guide/start", domain: "docs.example.com", tool: "WebFetch"},
	"post_webfetch":         {kind: "web_fetch", phase: "after", target: "docs.example.com/guide/start", domain: "docs.example.com", ok: "true", tool: "WebFetch"},
	"pre_websearch":         {kind: "web_search", phase: "before", target: "golang sqlite wal mode", tool: "WebSearch"},
	"post_read":             {kind: "file_read", phase: "after", target: "/home/user/project/main.go", ok: "true", tool: "Read"},
	"pre_glob":              {kind: "file_read", phase: "before", target: "**/*.go in /home/user/project", tool: "Glob"},
	"pre_grep":              {kind: "file_read", phase: "before", target: "TODO", tool: "Grep"},
	"pre_write":             {kind: "file_write", phase: "before", target: "/home/user/project/out.txt", tool: "Write"},
	"post_edit":             {kind: "file_write", phase: "after", target: "/home/user/project/main.go", ok: "true", tool: "Edit"},
	"pre_notebookedit":      {kind: "file_write", phase: "before", target: "/home/user/project/n.ipynb", tool: "NotebookEdit"},
	"pre_bash":              {kind: "shell", phase: "before", target: "npm test", tool: "Bash"},
	"pre_bash_curl":         {kind: "shell", phase: "before", target: `curl -sL "https://Docs.Example.com/guide/start" -o guide.html`, domain: "docs.example.com", tool: "Bash"},
	"post_bash":             {kind: "shell", phase: "after", target: "npm test", ok: "true", tool: "Bash"},
	"pre_powershell":        {kind: "shell", phase: "before", target: "Get-ChildItem", tool: "PowerShell"},
	"failure_bash":          {kind: "shell", phase: "failed", target: "npm run build", ok: "false", tool: "Bash"},
	"pre_agent":             {kind: "subagent", phase: "before", target: "Explore: Find usages", tool: "Agent"},
	"pre_mcp":               {kind: "mcp_call", phase: "before", target: "memory/create_entities", tool: "mcp__memory__create_entities"},
	"post_mcp":              {kind: "mcp_call", phase: "after", target: "memory/create_entities", ok: "true", tool: "mcp__memory__create_entities"},
	"pre_other_tool":        {kind: "other", phase: "before", target: "TodoWrite", tool: "TodoWrite"},
	"subagent_start":        {kind: "subagent", phase: "before", target: "Explore"},
	"subagent_stop":         {kind: "subagent", phase: "after", target: "Explore"},
	"subagent_stop_untyped": {kind: "other", phase: "after", target: "background agent"},
	"unknown_event":         {kind: "other", phase: "none", target: "Notification"},
	"minimal_empty":         {kind: "other", phase: "none", target: ""},
}

func TestNormalizeFixtures(t *testing.T) {
	files, err := filepath.Glob(filepath.Join("..", "..", "..", "testdata", "claude-code", "*.json"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no fixtures found: %v", err)
	}
	a := &Adapter{}
	seen := map[string]bool{}
	for _, f := range files {
		name := strings.TrimSuffix(filepath.Base(f), ".json")
		seen[name] = true
		t.Run(name, func(t *testing.T) {
			w, ok := expected[name]
			if !ok {
				t.Fatalf("fixture %s has no expected row", name)
			}
			data, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			evs, err := a.Normalize(data)
			if err != nil || len(evs) != 1 {
				t.Fatalf("Normalize: %v, %d events", err, len(evs))
			}
			e := evs[0]
			ok2 := ""
			if e.OK != nil {
				ok2 = map[bool]string{true: "true", false: "false"}[*e.OK]
			}
			if e.Kind != w.kind || e.Phase != w.phase || e.Target != w.target || e.Domain != w.domain || ok2 != w.ok || e.ToolName != w.tool {
				t.Errorf("got kind=%q phase=%q target=%q domain=%q ok=%q tool=%q\nwant kind=%q phase=%q target=%q domain=%q ok=%q tool=%q",
					e.Kind, e.Phase, e.Target, e.Domain, ok2, e.ToolName, w.kind, w.phase, w.target, w.domain, w.ok, w.tool)
			}
		})
	}
	for name := range expected {
		if !seen[name] {
			t.Errorf("expected row %q has no fixture", name)
		}
	}
}

func TestNormalizePromptSender(t *testing.T) {
	const reminder = `<system-reminder id="7">be brief</system-reminder>`
	for _, c := range []struct{ prompt, kind, target string }{
		{"fix it", "prompt", "fix it"},
		{reminder + "\n fix it \n<system-reminder>\nmore\n</system-reminder>", "prompt", "fix it"},
		{reminder + strings.Repeat("a", 300), "prompt", strings.Repeat("a", 200)},
		{"<pasted_content file=x>text</pasted_content>", "prompt", "<pasted_content file=x>text</pasted_content>"},
		{`<agent-message from="a">hi</agent-message>`, "app_message", "agent-message"},
		{reminder + "\n<task-notification>done</task-notification>", "app_message", "task-notification"},
		{"<side-sessions-event>x", "app_message", "side-sessions-event"},
		{"<cross-session-message>x", "app_message", "cross-session-message"},
		{"<scheduled-task name=x>", "app_message", "scheduled-task"},
		{reminder + "\n" + reminder, "app_message", "system-reminder"},
	} {
		raw, _ := json.Marshal(map[string]string{"hook_event_name": "UserPromptSubmit", "prompt": c.prompt})
		evs, err := (&Adapter{}).Normalize(raw)
		if err != nil || len(evs) != 1 || evs[0].Kind != c.kind || evs[0].Target != c.target {
			t.Errorf("%q = %+v, %v; want %s %q", c.prompt, evs, err, c.kind, c.target)
		}
	}
}

func TestNormalizeSizesSessionAndDuration(t *testing.T) {
	data, _ := os.ReadFile(filepath.Join("..", "..", "..", "testdata", "claude-code", "post_webfetch.json"))
	evs, _ := (&Adapter{}).Normalize(data)
	e := evs[0]
	if e.SessionID != "abc123" || e.Cwd != "/home/user/project" {
		t.Errorf("session/cwd = %q %q", e.SessionID, e.Cwd)
	}
	if e.BytesIn == nil || e.BytesOut == nil || e.DurationMS == nil || *e.DurationMS != 312 {
		t.Errorf("sizes/duration not set: %+v", e)
	}
	pre, _ := os.ReadFile(filepath.Join("..", "..", "..", "testdata", "claude-code", "pre_webfetch.json"))
	evs, _ = (&Adapter{}).Normalize(pre)
	if evs[0].BytesOut != nil || evs[0].DurationMS != nil || evs[0].OK != nil {
		t.Errorf("pre event must have no out size, duration or ok: %+v", evs[0])
	}
}

func TestPromptTargetCapped(t *testing.T) {
	long := strings.Repeat("é", 500)
	evs, err := (&Adapter{}).Normalize([]byte(`{"hook_event_name":"UserPromptSubmit","prompt":"` + long + `"}`))
	if err != nil {
		t.Fatal(err)
	}
	if n := len([]rune(evs[0].Target)); n != 200 {
		t.Errorf("target has %d characters, want 200", n)
	}
	if *evs[0].BytesIn != int64(len(long)) {
		t.Errorf("bytes_in = %d", *evs[0].BytesIn)
	}
}

func TestInvalidJSONIsAnError(t *testing.T) {
	if _, err := (&Adapter{}).Normalize([]byte("not json")); err == nil {
		t.Error("expected an error")
	}
}

func TestHostInCommand(t *testing.T) {
	for _, c := range []struct{ cmd, want string }{
		{`curl https://fredrika.dev/x`, "fredrika.dev"},
		{`wget http://example.org:8080/a`, "example.org"},
		{`Invoke-WebRequest -Uri 'https://api.github.com/repos'`, "api.github.com"},
		{`git clone https://github.com/a/b.git`, "github.com"},
		{`git clone git@github.com:a/b.git`, "github.com"},
		{`pip install git+https://gitlab.com/x/y`, "gitlab.com"},
		{`curl https://a.example.com/x; echo done`, "a.example.com"},
		{`echo $(curl https://a.example.com/x)`, "a.example.com"},
		{`curl HTTPS://X.COM/p`, "x.com"},
		{`curl https://user:pw@Host.io:9/p`, "host.io"},
		{`curl https://one.com/a https://two.com/b`, "one.com"},
		{`npm test`, ""},
		{`echo https://`, ""},
		{`curl http://localhost:3000/health`, "localhost"},
	} {
		if got := hostInCommand(c.cmd); got != c.want {
			t.Errorf("hostInCommand(%q) = %q, want %q", c.cmd, got, c.want)
		}
	}
}

func TestNormalizeIDsModeAndSkill(t *testing.T) {
	one := func(raw string) adapter.Event {
		evs, err := (&Adapter{}).Normalize([]byte(raw))
		if err != nil || len(evs) != 1 {
			t.Fatal(evs, err)
		}
		return evs[0]
	}
	e := one(`{"hook_event_name":"PostToolUse","tool_name":"mcp__db__query","tool_use_id":"t1","prompt_id":"p1","permission_mode":"auto","agent_id":"a1","agent_type":"Explore","mcp_server":{"name":"db","source":"user"}}`)
	if e.ToolUseID != "t1" || e.PromptID != "p1" || e.Mode != "auto" || e.AgentID != "a1" || e.AgentType != "Explore" || e.MCPName != "db" || e.MCPSource != "user" {
		t.Errorf("ids = %+v", e)
	}
	if e = one(`{"hook_event_name":"PreToolUse","tool_name":"Skill","tool_input":{"skill":"a:b"}}`); e.Kind != "skill" || e.Target != "a:b" {
		t.Errorf("skill = %+v", e)
	}
	if e = one(`{"hook_event_name":"PreToolUse","tool_name":"Read","tool_input":{"file_path":"/x","offset":40}}`); !e.Partial {
		t.Error("a read with an offset is partial")
	}
	if e = one(`{"hook_event_name":"PreToolUse","tool_name":"Read","tool_input":{"file_path":"/x","limit":40}}`); e.Partial {
		t.Error("a read with no offset is not partial")
	}
	if e = one(`{"hook_event_name":"PostToolUse","tool_name":"Agent","tool_input":{},"tool_response":{"agentId":"a9"}}`); e.SpawnedID != "a9" {
		t.Errorf("spawned = %q", e.SpawnedID)
	}
}

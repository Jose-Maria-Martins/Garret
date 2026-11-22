package inventory

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Jose-Maria-Martins/Garret/internal/adapter"
)

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

// fakeHome builds a home folder and a project, with secret-looking values in every
// field Garret must not store.
func fakeHome(t *testing.T) (home, proj string) {
	home, proj = t.TempDir(), t.TempDir()
	cwdKey := strings.ReplaceAll(proj, `\`, "/") // Claude Code writes forward slashes
	write(t, filepath.Join(home, ".claude.json"), `{
  "oauthAccount": {"emailAddress": "secret-person@example.com", "accountUuid": "SECRET-UUID"},
  "userID": "SECRET-USERID",
  "mcpServers": {
    "memory": {"type": "stdio", "command": "C:\\Program Files\\nodejs\\npx.cmd", "args": ["-y", "SECRET-ARG"], "env": {"API_KEY": "SECRET-ENV"}},
    "docs": {"type": "http", "url": "https://mcp.example.com:8443/v1?token=SECRET-QUERY", "headers": {"Authorization": "Bearer SECRET-HEADER"}}
  },
  "projects": {
    "`+cwdKey+`": {"mcpServers": {"local": {"command": "/usr/bin/uvx", "args": ["SECRET-ARG2"], "env": {"T": "SECRET-ENV2"}}}, "history": ["SECRET-HISTORY"]},
    "/some/other/project": {"mcpServers": {"nope": {"command": "x"}}}
  }
}`)
	write(t, filepath.Join(proj, ".mcp.json"), `{"mcpServers": {"events": {"type": "sse", "url": "http://localhost:9000/sse", "headers": {"X": "SECRET-H2"}}}}`)
	write(t, filepath.Join(home, ".claude", "settings.json"), `{
  "apiKeyHelper": "echo SECRET-HELPER",
  "env": {"ANTHROPIC_API_KEY": "SECRET-ENV3"},
  "enabledPlugins": {"a@market": true, "off@market": false},
  "hooks": {"PreToolUse": [{"hooks": [{"type": "command", "command": "run SECRET-HOOKCMD"}]}]}
}`)
	write(t, filepath.Join(proj, ".claude", "settings.json"), `{"enabledPlugins": {"b@market": true}, "hooks": {"SessionEnd": []}}`)
	write(t, filepath.Join(home, ".claude", "skills", "tdd", "SKILL.md"), "x")
	write(t, filepath.Join(home, ".claude", "skills", "not-a-skill", "README.md"), "x")
	write(t, filepath.Join(proj, ".claude", "skills", "release", "SKILL.md"), "x")
	// A credentials file exists; Collect must never open it (nothing to assert on a read
	// except that its content never shows up).
	write(t, filepath.Join(home, ".claude", ".credentials.json"), `{"claudeAiOauth": {"accessToken": "SECRET-TOKEN"}}`)
	return home, proj
}

func TestCollectReadsNamesOnly(t *testing.T) {
	home, proj := fakeHome(t)
	inv := Collect(home, proj)
	inv.SessionID = "S"

	want := map[string]MCP{
		"memory": {Name: "memory", Type: "stdio", Command: "npx.cmd", Scope: "user"},
		"docs":   {Name: "docs", Type: "http", Host: "mcp.example.com:8443", Scope: "user"},
		"local":  {Name: "local", Type: "stdio", Command: "uvx", Scope: "project"},
		"events": {Name: "events", Type: "sse", Host: "localhost:9000", Scope: "project"},
	}
	if len(inv.MCP) != len(want) {
		t.Fatalf("mcp = %+v", inv.MCP)
	}
	for _, m := range inv.MCP {
		if want[m.Name] != m {
			t.Errorf("mcp %s = %+v, want %+v", m.Name, m, want[m.Name])
		}
	}
	if len(inv.Skills) != 2 || inv.Skills[0] != (Skill{"release", "project"}) || inv.Skills[1] != (Skill{"tdd", "user"}) {
		t.Errorf("skills = %+v", inv.Skills)
	}
	if strings.Join(inv.Plugins, ",") != "a@market,b@market" {
		t.Errorf("plugins = %v", inv.Plugins)
	}
	if strings.Join(inv.HookEvents, ",") != "PreToolUse,SessionEnd" {
		t.Errorf("hook events = %v", inv.HookEvents)
	}

	body, _ := json.Marshal(inv)
	for _, secret := range []string{"SECRET", "secret-person", "oauthAccount", "emailAddress", "Bearer", "args", "env", "headers", "token=", "accessToken", "history"} {
		if strings.Contains(string(body), secret) {
			t.Errorf("stored payload contains %q: %s", secret, body)
		}
	}
}

func TestCollectMissingFilesAreFine(t *testing.T) {
	inv := Collect(t.TempDir(), "")
	if len(inv.MCP)+len(inv.Skills)+len(inv.Plugins)+len(inv.HookEvents) != 0 {
		t.Errorf("inventory of nothing = %+v", inv)
	}
	home := t.TempDir()
	write(t, filepath.Join(home, ".claude.json"), "{not json")
	if inv := Collect(home, "/p"); len(inv.MCP) != 0 {
		t.Errorf("invalid json gave %+v", inv)
	}
}

func TestSameIgnoresSessionID(t *testing.T) {
	home, proj := fakeHome(t)
	a, b := Collect(home, proj), Collect(home, proj)
	a.SessionID, b.SessionID = "one", "two"
	if !Same(a, b) {
		t.Error("identical inventories compared different")
	}
	b.Plugins = append(b.Plugins, "c@market")
	if Same(a, b) {
		t.Error("different inventories compared the same")
	}
}

func TestDerive(t *testing.T) {
	home, proj := fakeHome(t)
	inv := Collect(home, proj)
	inv.SessionID = "S"
	body, _ := json.Marshal(inv)
	evs, err := adapter.Derive(Agent, time.Now(), body)
	if err != nil || len(evs) != 1 {
		t.Fatalf("derive: %v %v", evs, err)
	}
	e := evs[0]
	if e.Kind != "inventory" || e.Target != "4 MCP, 2 skills, 2 plugins" || e.SessionID != "S" || e.Cwd != proj || e.Agent != "inventory" {
		t.Errorf("event = %+v", e)
	}
	link, _ := json.Marshal(Link{SessionID: "T", Cwd: proj, SameAs: 7})
	evs, _ = adapter.Derive(Agent, time.Now(), link)
	if evs[0].Kind != "inventory" || evs[0].SessionID != "T" || !strings.Contains(evs[0].Target, "7") {
		t.Errorf("link event = %+v", evs[0])
	}
}

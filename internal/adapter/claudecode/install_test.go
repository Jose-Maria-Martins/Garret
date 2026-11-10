package claudecode

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/Jose-Maria-Martins/Garret/internal/adapter"
)

const existing = `{
  "model": "opus",
  "permissions": {"allow": ["Bash(ls)"], "deny": []},
  "hooks": {
    "PreToolUse": [
      {"matcher": "Bash", "hooks": [{"type": "command", "command": "echo a & b"}]}
    ],
    "Stop": [
      {"hooks": [{"type": "command", "command": "echo done"}]}
    ]
  },
  "env": {"B": "2", "A": "1"}
}`

func normalize(t *testing.T, data []byte) any {
	t.Helper()
	var v any
	if err := json.Unmarshal(data, &v); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, data)
	}
	return v
}

func keysInOrder(t *testing.T, data []byte) []string {
	t.Helper()
	o, err := parseOrdered(data)
	if err != nil {
		t.Fatal(err)
	}
	return o.keys
}

func TestInstallUninstallRoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "settings.json")
	if err := os.WriteFile(path, []byte(existing), 0o600); err != nil {
		t.Fatal(err)
	}
	a := &Adapter{}
	opts := adapter.InstallOpts{SettingsPath: path}

	if err := a.Install(opts); err != nil {
		t.Fatal(err)
	}
	after1, _ := os.ReadFile(path)

	// Backup exists and is the original.
	backups, _ := filepath.Glob(path + ".garret-backup-*")
	if len(backups) != 1 {
		t.Fatalf("backups = %v", backups)
	}
	if b, _ := os.ReadFile(backups[0]); string(b) != existing {
		t.Error("backup differs from the original")
	}

	// Other content untouched, same key order.
	if got := keysInOrder(t, after1); !reflect.DeepEqual(got, []string{"model", "permissions", "hooks", "env"}) {
		t.Errorf("top-level order = %v", got)
	}
	root, _ := parseOrdered(after1)
	if string(root.vals["env"]) != `{"B": "2", "A": "1"}` && !strings.Contains(string(after1), `"B": "2"`) {
		t.Error("env changed")
	}
	hooks, _ := parseOrdered(root.vals["hooks"])
	wantOrder := append([]string{"PreToolUse", "Stop"}, "SessionStart", "SessionEnd", "UserPromptSubmit", "PostToolUse", "PostToolUseFailure", "SubagentStart", "SubagentStop")
	if !reflect.DeepEqual(hooks.keys, wantOrder) {
		t.Errorf("hook events order = %v, want %v", hooks.keys, wantOrder)
	}
	pre, _ := groupsOf(hooks, "PreToolUse")
	if len(pre) != 2 || !strings.Contains(string(pre[0]), `"matcher": "Bash"`) && !strings.Contains(string(pre[0]), `"matcher":"Bash"`) {
		t.Errorf("PreToolUse groups = %s", pre)
	}
	if !strings.Contains(string(pre[0]), "echo a & b") {
		t.Errorf("existing command was altered: %s", pre[0])
	}
	if !groupHasOurs(pre[1]) {
		t.Error("our group should be last")
	}
	ss, _ := groupsOf(hooks, "SessionStart")
	if !strings.Contains(string(ss[0]), `"async": true`) || !strings.Contains(string(ss[0]), "--data-binary @-") {
		t.Errorf("SessionStart group = %s", ss[0])
	}

	// Second install: nothing changes, no new backup.
	if err := a.Install(opts); err != nil {
		t.Fatal(err)
	}
	after2, _ := os.ReadFile(path)
	if string(after1) != string(after2) {
		t.Error("second install changed the file")
	}
	if b, _ := filepath.Glob(path + ".garret-backup-*"); len(b) != 1 {
		t.Errorf("second install made a backup: %v", b)
	}

	st, err := a.Status(opts)
	if err != nil || !st.Installed {
		t.Errorf("status = %+v, %v", st, err)
	}

	// Uninstall: same JSON content as the original.
	if err := a.Uninstall(opts); err != nil {
		t.Fatal(err)
	}
	final, _ := os.ReadFile(path)
	if !reflect.DeepEqual(normalize(t, final), normalize(t, []byte(existing))) {
		t.Errorf("after uninstall:\n%s", final)
	}
	if got := keysInOrder(t, final); !reflect.DeepEqual(got, []string{"model", "permissions", "hooks", "env"}) {
		t.Errorf("order after uninstall = %v", got)
	}
	st, _ = a.Status(opts)
	if st.Installed || len(st.Events) != 0 {
		t.Errorf("status after uninstall = %+v", st)
	}
}

func TestInstallCreatesMissingFileAndUninstallLeavesEmptyObject(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "settings.json")
	a := &Adapter{}
	opts := adapter.InstallOpts{SettingsPath: path}
	if err := a.Install(opts); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(path)
	root, _ := parseOrdered(data)
	if !reflect.DeepEqual(root.keys, []string{"hooks"}) {
		t.Errorf("keys = %v", root.keys)
	}
	if err := a.Uninstall(opts); err != nil {
		t.Fatal(err)
	}
	data, _ = os.ReadFile(path)
	if !reflect.DeepEqual(normalize(t, data), map[string]any{}) {
		t.Errorf("after uninstall: %s", data)
	}
}

func TestInvalidJSONChangesNothing(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	bad := `{"hooks": {`
	os.WriteFile(path, []byte(bad), 0o600)
	a := &Adapter{}
	if err := a.Install(adapter.InstallOpts{SettingsPath: path}); err == nil {
		t.Error("expected an error")
	}
	if err := a.Uninstall(adapter.InstallOpts{SettingsPath: path}); err == nil {
		t.Error("expected an error")
	}
	if b, _ := os.ReadFile(path); string(b) != bad {
		t.Error("file was changed")
	}
	if m, _ := filepath.Glob(path + ".garret-*"); len(m) != 0 {
		t.Errorf("stray files: %v", m)
	}
}

func TestUninstallKeepsOtherHooksInSharedGroup(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	shared := `{"hooks":{"PostToolUse":[{"matcher":"X","hooks":[{"type":"command","command":"keep"},{"type":"http","url":"http://127.0.0.1:47600/hooks/claude-code"}]}]}}`
	os.WriteFile(path, []byte(shared), 0o600)
	a := &Adapter{}
	if err := a.Uninstall(adapter.InstallOpts{SettingsPath: path}); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(path)
	want := `{"hooks":{"PostToolUse":[{"matcher":"X","hooks":[{"type":"command","command":"keep"}]}]}}`
	if !reflect.DeepEqual(normalize(t, data), normalize(t, []byte(want))) {
		t.Errorf("got %s", data)
	}
}

func TestSessionStartCommandPerOS(t *testing.T) {
	if !strings.HasPrefix(sessionStartCommand("windows"), "curl.exe ") || !strings.HasPrefix(sessionStartCommand("linux"), "curl ") {
		t.Error("curl name wrong")
	}
}

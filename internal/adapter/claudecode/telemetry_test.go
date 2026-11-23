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

func envOfFile(t *testing.T, path string) map[string]any {
	t.Helper()
	data, _ := os.ReadFile(path)
	var v struct {
		Env map[string]any `json:"env"`
	}
	if err := json.Unmarshal(data, &v); err != nil {
		t.Fatal(err)
	}
	return v.Env
}

func TestInstallTelemetryAddsKeysAndKeepsTheRest(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	os.WriteFile(path, []byte(existing), 0o600)
	a := &Adapter{}
	var out []string
	opts := adapter.InstallOpts{SettingsPath: path, Telemetry: true, Out: func(f string, args ...any) { out = append(out, f) }}
	if err := a.Install(opts); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(path)

	want := map[string]any{"B": "2", "A": "1"}
	for _, kv := range telemetryEnv {
		want[kv[0]] = kv[1]
	}
	if got := envOfFile(t, path); !reflect.DeepEqual(got, want) {
		t.Errorf("env = %v", got)
	}
	if want["OTEL_EXPORTER_OTLP_LOGS_ENDPOINT"] != "http://127.0.0.1:47600/v1/logs" {
		t.Errorf("endpoint = %v", want["OTEL_EXPORTER_OTLP_LOGS_ENDPOINT"])
	}
	root, _ := parseOrdered(data)
	if !reflect.DeepEqual(root.keys, []string{"model", "permissions", "hooks", "env"}) {
		t.Errorf("top-level order = %v", root.keys)
	}
	env, _ := parseOrdered(root.vals["env"])
	if env.keys[0] != "B" || env.keys[1] != "A" {
		t.Errorf("existing env keys reordered: %v", env.keys)
	}
	if !strings.Contains(string(data), `"model": "opus"`) || !strings.Contains(string(data), "echo a & b") {
		t.Errorf("other settings lost:\n%s", data)
	}
	if b, _ := filepath.Glob(path + ".garret-backup-*"); len(b) != 1 {
		t.Fatalf("backups = %v", b)
	} else if orig, _ := os.ReadFile(b[0]); string(orig) != existing {
		t.Error("backup differs from the original")
	}
	if st, _ := a.Status(opts); !st.Telemetry {
		t.Error("status says telemetry is off")
	}
	if !strings.Contains(strings.Join(out, "\n"), "new Claude Code session picks it up") {
		t.Errorf("no restart hint in %v", out)
	}

	// Installing again changes nothing.
	if err := a.Install(opts); err != nil {
		t.Fatal(err)
	}
	if again, _ := os.ReadFile(path); string(again) != string(data) {
		t.Error("second install changed the file")
	}

	// Uninstall removes exactly Garret's keys and keeps the user's.
	if err := a.Uninstall(adapter.InstallOpts{SettingsPath: path}); err != nil {
		t.Fatal(err)
	}
	if got := envOfFile(t, path); !reflect.DeepEqual(got, map[string]any{"B": "2", "A": "1"}) {
		t.Errorf("env after uninstall = %v", got)
	}
	final, _ := os.ReadFile(path)
	if !reflect.DeepEqual(normalize(t, final), normalize(t, []byte(existing))) {
		t.Errorf("after uninstall:\n%s", final)
	}
	if st, _ := a.Status(opts); st.Telemetry {
		t.Error("status says telemetry is on after uninstall")
	}
}

func TestInstallWithoutTelemetryFlagLeavesEnvAlone(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	os.WriteFile(path, []byte(existing), 0o600)
	if err := (&Adapter{}).Install(adapter.InstallOpts{SettingsPath: path}); err != nil {
		t.Fatal(err)
	}
	if got := envOfFile(t, path); !reflect.DeepEqual(got, map[string]any{"B": "2", "A": "1"}) {
		t.Errorf("env = %v", got)
	}
}

func TestInstallTelemetryConflictIsNotOverwritten(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	mine := `{"env":{"OTEL_LOGS_EXPORTER":"console","KEEP":"1"}}`
	os.WriteFile(path, []byte(mine), 0o600)
	var out []string
	opts := adapter.InstallOpts{SettingsPath: path, Telemetry: true, Out: func(f string, args ...any) { out = append(out, f+" "+strings.Join(argStrings(args), " ")) }}
	if err := (&Adapter{}).Install(opts); err != nil {
		t.Fatal(err)
	}
	got := envOfFile(t, path)
	if got["OTEL_LOGS_EXPORTER"] != "console" || got["KEEP"] != "1" {
		t.Errorf("a user's value was changed: %v", got)
	}
	if _, ok := got["CLAUDE_CODE_ENABLE_TELEMETRY"]; ok {
		t.Errorf("telemetry was partly turned on: %v", got)
	}
	joined := strings.Join(out, "\n")
	if !strings.Contains(joined, "OTEL_LOGS_EXPORTER") || !strings.Contains(joined, "left off") {
		t.Errorf("conflict not reported: %v", out)
	}
	// The hooks are still installed.
	if st, _ := (&Adapter{}).Status(opts); !st.Installed || st.Telemetry {
		t.Errorf("status = %+v", st)
	}

	// Uninstall leaves the user's own value.
	if err := (&Adapter{}).Uninstall(adapter.InstallOpts{SettingsPath: path}); err != nil {
		t.Fatal(err)
	}
	if got := envOfFile(t, path); !reflect.DeepEqual(got, map[string]any{"OTEL_LOGS_EXPORTER": "console", "KEEP": "1"}) {
		t.Errorf("env after uninstall = %v", got)
	}
}

func TestUninstallKeepsKeysWithOtherValuesAndDropsEmptyEnv(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	os.WriteFile(path, []byte(`{"env":{"CLAUDE_CODE_ENABLE_TELEMETRY":"1","OTEL_LOGS_EXPORTER":"console"}}`), 0o600)
	a := &Adapter{}
	if err := a.Uninstall(adapter.InstallOpts{SettingsPath: path}); err != nil {
		t.Fatal(err)
	}
	if got := envOfFile(t, path); !reflect.DeepEqual(got, map[string]any{"OTEL_LOGS_EXPORTER": "console"}) {
		t.Errorf("env = %v", got)
	}

	// Only Garret's keys: the env object goes too.
	path = filepath.Join(t.TempDir(), "settings.json")
	if err := a.Install(adapter.InstallOpts{SettingsPath: path, Telemetry: true}); err != nil {
		t.Fatal(err)
	}
	if err := a.Uninstall(adapter.InstallOpts{SettingsPath: path}); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(path)
	if !reflect.DeepEqual(normalize(t, data), map[string]any{}) {
		t.Errorf("after uninstall: %s", data)
	}
}

func argStrings(args []any) []string {
	var s []string
	for _, a := range args {
		if x, ok := a.(string); ok {
			s = append(s, x)
		}
	}
	return s
}

package claudecode

import (
	"encoding/json"
	"fmt"

	"github.com/Jose-Maria-Martins/Garret/internal/adapter"
	"github.com/Jose-Maria-Martins/Garret/internal/app"
)

// telemetryEnv is the "env" block that makes Claude Code send its usage events (model,
// tokens, cost) to the recorder. Only events are exported; metrics stay off.
var telemetryEnv = [][2]string{
	{"CLAUDE_CODE_ENABLE_TELEMETRY", "1"},
	{"OTEL_LOGS_EXPORTER", "otlp"},
	{"OTEL_EXPORTER_OTLP_LOGS_PROTOCOL", "http/json"},
	{"OTEL_EXPORTER_OTLP_LOGS_ENDPOINT", app.LogsURL},
	{"OTEL_METRICS_EXPORTER", "none"},
	{"OTEL_METRICS_INCLUDE_ACCOUNT_UUID", "false"},
}

func envOf(root *ordered) (*ordered, error) {
	raw, ok := root.vals["env"]
	if !ok {
		return newOrdered(), nil
	}
	e, err := parseOrdered(raw)
	if err != nil {
		return nil, fmt.Errorf(`"env" is not an object: %v; nothing was changed`, err)
	}
	return e, nil
}

// isString reports whether raw is the JSON string want.
func isString(raw json.RawMessage, want string) bool {
	var s string
	return json.Unmarshal(raw, &s) == nil && s == want
}

// telemetryOn reports whether every Garret telemetry key is set to Garret's value.
func telemetryOn(root *ordered) bool {
	env, err := envOf(root)
	if err != nil {
		return false
	}
	for _, kv := range telemetryEnv {
		if raw, ok := env.vals[kv[0]]; !ok || !isString(raw, kv[1]) {
			return false
		}
	}
	return true
}

// addTelemetry adds the telemetry keys to "env". A key that already holds another
// value is never overwritten: the user may have a collector of their own. Then
// nothing is added and the conflicting keys are named.
func addTelemetry(root *ordered, opts adapter.InstallOpts) (bool, error) {
	env, err := envOf(root)
	if err != nil {
		return false, err
	}
	conflict := false
	for _, kv := range telemetryEnv {
		if raw, ok := env.vals[kv[0]]; ok && !isString(raw, kv[1]) {
			opts.Printf("Telemetry: env.%s is already set to another value, not changed", kv[0])
			conflict = true
		}
	}
	if conflict {
		opts.Printf("Telemetry: left off, no telemetry keys were added")
		return false, nil
	}
	added := 0
	for _, kv := range telemetryEnv {
		if _, ok := env.vals[kv[0]]; !ok {
			env.set(kv[0], mustJSON(kv[1]))
			added++
		}
	}
	if added == 0 {
		opts.Printf("Telemetry: already on. A new Claude Code session picks it up")
		return false, nil
	}
	root.set("env", env.bytes())
	opts.Printf("Telemetry: added %d env keys sending usage events to %s. A new Claude Code session picks it up", added, app.LogsURL)
	return true, nil
}

// removeTelemetry removes the keys whose value is exactly what Garret sets and leaves
// every other key alone. An "env" that ends up empty is removed.
func removeTelemetry(root *ordered, opts adapter.InstallOpts) (bool, error) {
	env, err := envOf(root)
	if err != nil {
		return false, err
	}
	removed := 0
	for _, kv := range telemetryEnv {
		if raw, ok := env.vals[kv[0]]; ok && isString(raw, kv[1]) {
			env.del(kv[0])
			removed++
		}
	}
	if removed == 0 {
		return false, nil
	}
	if len(env.keys) == 0 {
		root.del("env")
	} else {
		root.set("env", env.bytes())
	}
	opts.Printf("Telemetry: removed %d env keys", removed)
	return true, nil
}

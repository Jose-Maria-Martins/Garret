package telemetry

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// fixture is one OTLP JSON export (testdata/otlp/logs.json): an api_request with string
// intValue and doubleValue numbers and the short event name, a user_prompt named only
// by its body, and a second api_request with plain JSON numbers and only the long name
// in the body.
func fixture(t *testing.T) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "testdata", "otlp", "logs.json"))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestParseFixture(t *testing.T) {
	at := time.Date(2026, 11, 23, 12, 0, 0, 0, time.UTC)
	recs, err := Parse(fixture(t), at)
	if err != nil {
		t.Fatal(err)
	}
	if len(recs) != 3 {
		t.Fatalf("%d records, want 3", len(recs))
	}

	r := recs[0]
	if r.Name != "api_request" || r.SessionID != "sess-1" || r.Service != "claude-code" {
		t.Errorf("record 0 = %+v", r)
	}
	if want := time.Date(2026, 11, 23, 10, 0, 0, 0, time.UTC); !r.TS.Equal(want) {
		t.Errorf("ts = %v, want event.timestamp %v", r.TS, want)
	}
	want := APIRequest{Model: "claude-opus-4-7", CostUSD: 0.0123, InputTokens: 1500, OutputTokens: 200, CacheReadTokens: 3000,
		CacheCreationTokens: 40, DurationMS: 2500, QuerySource: "repl_main_thread", RequestID: "req_1"}
	if r.API == nil || *r.API != want {
		t.Errorf("api = %+v, want %+v", r.API, want)
	}

	p := recs[1] // named by its body only, long form normalised to the short one
	if p.Name != "user_prompt" || p.API != nil {
		t.Errorf("record 1 = %+v", p)
	}
	if !p.TS.Equal(time.Unix(0, 1795428001000000000)) {
		t.Errorf("ts from timeUnixNano = %v", p.TS)
	}

	a := recs[2]
	if a.Name != "api_request" || a.API == nil || a.API.CostUSD != 0.0025 || a.API.InputTokens != 10 || a.API.OutputTokens != 7 {
		t.Errorf("record 2 = %+v %+v", a, a.API)
	}
}

func TestParseDropsIdentityAndContent(t *testing.T) {
	recs, err := Parse(fixture(t), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range recs {
		for _, k := range []string{"user.email", "user.account_uuid", "organization.id", "prompt"} {
			if _, ok := r.Attrs[k]; ok {
				t.Errorf("%s kept in %s", k, r.Name)
			}
		}
		res, _ := r.Attrs["resource"].(map[string]any)
		if res["service.name"] != "claude-code" || res["os.type"] != "windows" {
			t.Errorf("resource = %v", res)
		}
		for _, k := range []string{"host.name", "user.email"} {
			if _, ok := res[k]; ok {
				t.Errorf("resource %s kept", k)
			}
		}
	}
	if recs[1].Attrs["prompt_length"] != int64(16) {
		t.Errorf("prompt_length = %v", recs[1].Attrs["prompt_length"])
	}
}

func TestParseFallsBackToReceiveTime(t *testing.T) {
	at := time.Date(2026, 11, 23, 12, 0, 0, 0, time.UTC)
	recs, err := Parse([]byte(`{"resourceLogs":[{"scopeLogs":[{"logRecords":[{"body":{"stringValue":"claude_code.tool_result"}}]}]}]}`), at)
	if err != nil || len(recs) != 1 || !recs[0].TS.Equal(at) || recs[0].Name != "tool_result" {
		t.Errorf("recs = %+v, err = %v", recs, err)
	}
	if _, err := Parse([]byte(strings.Repeat("x", 10)), at); err == nil {
		t.Error("expected an error for invalid JSON")
	}
}

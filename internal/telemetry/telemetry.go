// Package telemetry reads the OpenTelemetry log records that Claude Code exports and
// keeps only what Garret stores: event names, model, token counts and cost. Identity
// (email, account and organisation ids, host names) and content (prompts, responses,
// tool input) are dropped here, before anything reaches the database.
package telemetry

import (
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

// APIName is the short event name of a model request.
const APIName = "api_request"

// dropped lists the attribute keys that are never stored, in records or resources.
var dropped = map[string]bool{
	// identity
	"user.email":        true,
	"user.account_uuid": true,
	"user.account_id":   true,
	"user.id":           true,
	"organization.id":   true,
	"host.name":         true,
	"host.id":           true,
	// content
	"prompt":          true,
	"prompt_text":     true,
	"response":        true,
	"body":            true,
	"tool_parameters": true,
	"tool_input":      true,
}

// APIRequest is what an api_request event adds.
type APIRequest struct {
	Model               string
	CostUSD             float64
	InputTokens         int64
	OutputTokens        int64
	CacheReadTokens     int64
	CacheCreationTokens int64
	DurationMS          int64
	QuerySource         string
	Speed               string
	Effort              string
	AgentName           string
	AgentID             string // the subagent run, "" for the main loop
	PromptID            string
	RequestID           string
}

// Record is one sanitised log record.
type Record struct {
	TS        time.Time
	Name      string // short form, for example "api_request"
	SessionID string
	Service   string
	// Attrs holds the kept record attributes, and the kept resource attributes under "resource".
	Attrs map[string]any
	API   *APIRequest // set for api_request events
}

type kv struct {
	Key   string `json:"key"`
	Value value  `json:"value"`
}

type value struct {
	String *string         `json:"stringValue"`
	Int    json.RawMessage `json:"intValue"`
	Double json.RawMessage `json:"doubleValue"`
	Bool   *bool           `json:"boolValue"`
	Array  *struct {
		Values []value `json:"values"`
	} `json:"arrayValue"`
	Kvlist *struct {
		Values []kv `json:"values"`
	} `json:"kvlistValue"`
}

type payload struct {
	ResourceLogs []struct {
		Resource struct {
			Attributes []kv `json:"attributes"`
		} `json:"resource"`
		ScopeLogs []struct {
			LogRecords []struct {
				TimeUnixNano json.RawMessage `json:"timeUnixNano"`
				Body         value           `json:"body"`
				Attributes   []kv            `json:"attributes"`
			} `json:"logRecords"`
		} `json:"scopeLogs"`
	} `json:"resourceLogs"`
}

// number reads a JSON number that may be quoted (OTLP JSON sends int64 as a string).
func number(raw json.RawMessage) (float64, bool) {
	s := strings.Trim(strings.TrimSpace(string(raw)), `"`)
	if s == "" || s == "null" {
		return 0, false
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
		return 0, false
	}
	return f, true
}

// any converts an OTLP value to a plain Go value. Nested key/value lists are filtered
// with the same drop list.
func (v value) any() any {
	switch {
	case v.String != nil:
		return *v.String
	case len(v.Int) > 0:
		s := strings.Trim(strings.TrimSpace(string(v.Int)), `"`)
		if n, err := strconv.ParseInt(s, 10, 64); err == nil {
			return n
		}
		if f, ok := number(v.Int); ok {
			return f
		}
	case len(v.Double) > 0:
		if f, ok := number(v.Double); ok {
			return f
		}
	case v.Bool != nil:
		return *v.Bool
	case v.Array != nil:
		out := make([]any, 0, len(v.Array.Values))
		for _, e := range v.Array.Values {
			out = append(out, e.any())
		}
		return out
	case v.Kvlist != nil:
		return attrs(v.Kvlist.Values)
	}
	return nil
}

func attrs(list []kv) map[string]any {
	m := map[string]any{}
	for _, a := range list {
		if dropped[a.Key] {
			continue
		}
		if x := a.Value.any(); x != nil {
			m[a.Key] = x
		}
	}
	return m
}

func str(m map[string]any, k string) string {
	switch x := m[k].(type) {
	case nil:
		return ""
	case string:
		return x
	default:
		return fmt.Sprint(x)
	}
}

func float(m map[string]any, k string) (float64, bool) {
	switch x := m[k].(type) {
	case int64:
		return float64(x), true
	case float64:
		return x, true
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(x), 64)
		return f, err == nil && !math.IsNaN(f) && !math.IsInf(f, 0)
	}
	return 0, false
}

func integer(m map[string]any, k string) int64 {
	f, _ := float(m, k)
	return int64(f)
}

// Parse reads an OTLP JSON logs body. at is used when a record carries no time.
func Parse(body []byte, at time.Time) ([]Record, error) {
	var p payload
	if err := json.Unmarshal(body, &p); err != nil {
		return nil, err
	}
	var out []Record
	for _, rl := range p.ResourceLogs {
		res := attrs(rl.Resource.Attributes)
		for _, sl := range rl.ScopeLogs {
			for _, lr := range sl.LogRecords {
				a := attrs(lr.Attributes)
				name := str(a, "event.name")
				if name == "" {
					if b, ok := lr.Body.any().(string); ok && len(b) <= 100 {
						name = b
					}
				}
				name = strings.TrimPrefix(name, "claude_code.")

				ts := at
				if t, err := time.Parse(time.RFC3339Nano, str(a, "event.timestamp")); err == nil {
					ts = t
				} else if ns, ok := number(lr.TimeUnixNano); ok && ns > 0 {
					ts = time.Unix(0, int64(ns))
				}

				rec := Record{TS: ts.UTC(), Name: name, SessionID: str(a, "session.id"), Service: str(res, "service.name"), Attrs: a}
				if len(res) > 0 {
					a["resource"] = res
				}
				if name == APIName {
					cost, ok := float(a, "cost_usd")
					if !ok {
						if micros, ok := float(a, "cost_usd_micros"); ok {
							cost = micros / 1e6
						}
					}
					rec.API = &APIRequest{
						Model:               str(a, "model"),
						CostUSD:             cost,
						InputTokens:         integer(a, "input_tokens"),
						OutputTokens:        integer(a, "output_tokens"),
						CacheReadTokens:     integer(a, "cache_read_tokens"),
						CacheCreationTokens: integer(a, "cache_creation_tokens"),
						DurationMS:          integer(a, "duration_ms"),
						QuerySource:         str(a, "query_source"),
						Speed:               str(a, "speed"),
						Effort:              str(a, "effort"),
						AgentName:           str(a, "agent.name"),
						AgentID:             str(a, "agent_id"),
						PromptID:            str(a, "prompt.id"),
						RequestID:           str(a, "request_id"),
					}
				}
				out = append(out, rec)
			}
		}
	}
	return out, nil
}

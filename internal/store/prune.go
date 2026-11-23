package store

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// OpenReadOnly opens an existing database without ever writing to it: no schema, no
// journal mode change, no checkpoint. It is safe to use while the recorder runs.
func OpenReadOnly(dir string) (*Store, error) {
	path := filepath.Join(dir, "garret.db")
	if _, err := os.Stat(path); err != nil {
		return nil, err
	}
	p := filepath.ToSlash(path)
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	// With no write-ahead log the recorder is not running. Opening read-only would still
	// create empty -wal and -shm files, so open the file as immutable instead.
	mode := "mode=ro"
	if _, err := os.Stat(path + "-wal"); err != nil {
		mode = "immutable=1"
	}
	u := url.URL{Scheme: "file", Path: p, RawQuery: mode + "&_pragma=busy_timeout(5000)&_pragma=query_only(1)"}
	db, err := sql.Open("sqlite", u.String())
	if err != nil {
		return nil, err
	}
	return &Store{db: db, path: path}, nil
}

// DataInfo is how much disk the database uses and how far back it reaches.
type DataInfo struct {
	DBBytes  int64 `json:"db_bytes"`
	WALBytes int64 `json:"wal_bytes"` // the write-ahead log, garret.db-wal
	SHMBytes int64 `json:"shm_bytes"` // the shared-memory index of the log, garret.db-shm
	// FullSince is the time of the oldest raw row, and EventsSince of the oldest event (or "").
	// Every raw row is still a full payload, because nothing slims them yet.
	FullSince   string `json:"full_since"`
	EventsSince string `json:"events_since"`
}

// DataInfo reads file sizes and the oldest dates. It writes nothing.
func (s *Store) DataInfo() (DataInfo, error) {
	var d DataInfo
	d.DBBytes = fileSize(s.path)
	d.WALBytes = fileSize(s.path + "-wal")
	d.SHMBytes = fileSize(s.path + "-shm")
	var raw, ev sql.NullString
	if err := s.db.QueryRow(`SELECT MIN(received_at) FROM events_raw`).Scan(&raw); err != nil {
		return d, err
	}
	if err := s.db.QueryRow(`SELECT MIN(ts) FROM events`).Scan(&ev); err != nil {
		return d, err
	}
	d.FullSince, d.EventsSince = raw.String, ev.String
	return d, nil
}

func fileSize(path string) int64 {
	fi, err := os.Stat(path)
	if err != nil {
		return 0
	}
	return fi.Size()
}

// Tier is a number of rows and the bytes of their content.
type Tier struct {
	Rows  int64 `json:"rows"`
	Bytes int64 `json:"bytes"`
}

// PrunePlan is what pruning would do as of one moment. Bytes are content bytes (text
// lengths, 8 for every number), not pages, so they are an estimate of the space freed.
type PrunePlan struct {
	FullCutoff time.Time `json:"full_cutoff"` // rows received before this are no longer full
	KeepCutoff time.Time `json:"keep_cutoff"` // rows before this are rolled up and deleted

	// Slim: claude-code raw rows between the two cutoffs. Bytes are what replacing their
	// bulky fields would remove.
	Slim Tier `json:"slim"`
	// Telemetry: telemetry rows between the two cutoffs.
	Telemetry Tier `json:"telemetry"`
	// Older than the keep cutoff: deleted after a daily row is kept for each day.
	Raw          Tier `json:"raw"`
	Events       Tier `json:"events"`
	OldTelemetry Tier `json:"old_telemetry"`
	APIRequests  Tier `json:"api_requests"`
	Days         int  `json:"days"` // days that would get a daily row

	Freed    int64 `json:"freed"`     // estimated bytes freed inside the file
	DBBefore int64 `json:"db_before"` // database size in use now, in bytes
	DBAfter  int64 `json:"db_after"`  // estimate after a vacuum
}

// Rows of these agents are small and carry no content, so they are never slimmed.
const unslimmed = `'fs','inventory','cowork'`

// blen is the SQL for the summed byte length of text columns.
func blen(cols ...string) string {
	parts := make([]string, len(cols))
	for i, c := range cols {
		parts[i] = "length(CAST(" + c + " AS BLOB))"
	}
	return strings.Join(parts, "+")
}

// Each is an SQL expression for the content bytes of one row.
var (
	rawBytes = blen("payload", "received_at", "agent") + "+8"
	// id, raw_id, ok, bytes_in, bytes_out and duration_ms are the 6 numbers.
	eventBytes = blen("ts", "agent", "session_id", "cwd", "phase", "kind", "tool_name", "target", "domain") + "+48"
	// id is the one number.
	telemetryBytes = blen("received_at", "ts", "name", "session_id", "service", "attrs") + "+8"
	// id, telemetry_id, cost_usd, 4 token counts and duration_ms are the 8 numbers.
	apiBytes = blen("ts", "session_id", "service", "model", "query_source", "speed", "effort", "agent_name", "prompt_id", "request_id") + "+64"
)

// pinned selects the raw ids that an inventory same_as link points to. Those rows are
// never slimmed or deleted.
const pinned = `SELECT json_extract(payload,'$.same_as') FROM events_raw WHERE agent='inventory' AND json_extract(payload,'$.same_as') IS NOT NULL`

// PrunePlan works out what pruning would do at now. Full payloads stay for fullDays and
// events and usage for keepDays. It only reads.
func (s *Store) PrunePlan(now time.Time, fullDays, keepDays int) (PrunePlan, error) {
	var p PrunePlan
	p.FullCutoff = now.AddDate(0, 0, -fullDays)
	p.KeepCutoff = now.AddDate(0, 0, -keepDays)
	full, keep := FormatTime(p.FullCutoff), FormatTime(p.KeepCutoff)

	one := func(t *Tier, query string, args ...any) error {
		return s.db.QueryRow(query, args...).Scan(&t.Rows, &t.Bytes)
	}
	if err := one(&p.Telemetry, `SELECT COUNT(*), COALESCE(SUM(`+telemetryBytes+`),0) FROM telemetry WHERE received_at < ? AND received_at >= ?`, full, keep); err != nil {
		return p, err
	}
	if err := one(&p.Raw, `SELECT COUNT(*), COALESCE(SUM(`+rawBytes+`),0) FROM events_raw WHERE received_at < ? AND id NOT IN (`+pinned+`)`, keep); err != nil {
		return p, err
	}
	if err := one(&p.Events, `SELECT COUNT(*), COALESCE(SUM(`+eventBytes+`),0) FROM events WHERE ts < ?`, keep); err != nil {
		return p, err
	}
	if err := one(&p.OldTelemetry, `SELECT COUNT(*), COALESCE(SUM(`+telemetryBytes+`),0) FROM telemetry WHERE received_at < ?`, keep); err != nil {
		return p, err
	}
	if err := one(&p.APIRequests, `SELECT COUNT(*), COALESCE(SUM(`+apiBytes+`),0) FROM api_requests WHERE ts < ?`, keep); err != nil {
		return p, err
	}
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM (SELECT substr(ts,1,10) FROM events WHERE ts < ?1 UNION SELECT substr(ts,1,10) FROM api_requests WHERE ts < ?1)`, keep).Scan(&p.Days); err != nil {
		return p, err
	}

	rows, err := s.db.Query(`SELECT payload FROM events_raw WHERE agent NOT IN (`+unslimmed+`) AND received_at < ? AND received_at >= ?`, full, keep)
	if err != nil {
		return p, err
	}
	for rows.Next() {
		var payload string
		if err := rows.Scan(&payload); err != nil {
			rows.Close()
			return p, err
		}
		p.Slim.Rows++
		p.Slim.Bytes += slimSavings(payload)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return p, err
	}

	p.Freed = p.Slim.Bytes + p.Telemetry.Bytes + p.Raw.Bytes + p.Events.Bytes + p.OldTelemetry.Bytes + p.APIRequests.Bytes
	var pages, size, free int64
	if err := s.db.QueryRow(`PRAGMA page_count`).Scan(&pages); err != nil {
		return p, err
	}
	if err := s.db.QueryRow(`PRAGMA page_size`).Scan(&size); err != nil {
		return p, err
	}
	if err := s.db.QueryRow(`PRAGMA freelist_count`).Scan(&free); err != nil {
		return p, err
	}
	p.DBBefore = pages * size
	p.DBAfter = max(p.DBBefore-free*size-p.Freed, 0)
	return p, nil
}

// slimSavings is how many bytes one claude-code payload would lose if its bulky fields
// were replaced by {"len":N,"sha256":"..."}: tool_response, the content of a Write, the
// old_string and new_string of an Edit and of each MultiEdit edit. A field whose
// replacement would not be smaller stays as it is.
func slimSavings(payload string) int64 {
	var p struct {
		ToolName     string          `json:"tool_name"`
		ToolInput    json.RawMessage `json:"tool_input"`
		ToolResponse json.RawMessage `json:"tool_response"`
	}
	if json.Unmarshal([]byte(payload), &p) != nil {
		return 0
	}
	n := saving(p.ToolResponse)
	var in map[string]json.RawMessage
	if json.Unmarshal(p.ToolInput, &in) != nil {
		return n
	}
	switch p.ToolName {
	case "Write":
		n += saving(in["content"])
	case "Edit":
		n += saving(in["old_string"]) + saving(in["new_string"])
	case "MultiEdit":
		var edits []map[string]json.RawMessage
		if json.Unmarshal(in["edits"], &edits) == nil {
			for _, e := range edits {
				n += saving(e["old_string"]) + saving(e["new_string"])
			}
		}
	}
	return n
}

// saving is the bytes gained by replacing one raw JSON value with its len and sha256.
func saving(raw json.RawMessage) int64 {
	if len(raw) == 0 {
		return 0
	}
	repl := fmt.Sprintf(`{"len":%d,"sha256":"%064d"}`, len(raw), 0)
	return max(int64(len(raw)-len(repl)), 0)
}

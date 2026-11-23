// Package loopback is the only package allowed to open an outbound connection.
// It talks to the local recorder at the fixed address in app.Addr and nothing else.
package loopback

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/Jose-Maria-Martins/Garret/internal/app"
)

// Status is the recorder's reply to /api/status.
type Status struct {
	Running   bool   `json:"running"`
	Raw       int64  `json:"raw_events"`
	Events    int64  `json:"events"`
	LastEvent string `json:"last_event"`
	Dropped   int64  `json:"dropped"`

	LastTelemetry string `json:"last_telemetry"`

	CoworkSessions int    `json:"cowork_sessions"`
	LastCowork     string `json:"last_cowork"`
}

// GetStatus asks the local recorder for its status. An error means it is not reachable.
func GetStatus(ctx context.Context) (Status, error) {
	var st Status
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+app.Addr+"/api/status", nil)
	if err != nil {
		return st, err
	}
	resp, err := (&http.Client{}).Do(req)
	if err != nil {
		return st, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return st, fmt.Errorf("recorder answered %s", resp.Status)
	}
	err = json.NewDecoder(resp.Body).Decode(&st)
	return st, err
}

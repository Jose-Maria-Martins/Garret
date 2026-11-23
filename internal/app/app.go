// Package app holds the program name, the port and the data folder.
package app

import (
	"os"
	"path/filepath"
	"runtime"
	"strconv"
)

const (
	// Name is the program name.
	Name = "garret"
	// Port is the fixed loopback port of the recorder.
	Port = 47600
)

// Addr is the listen and hook address.
var Addr = "127.0.0.1:" + strconv.Itoa(Port)

// HookURLPrefix identifies hook entries that belong to Garret.
var HookURLPrefix = "http://" + Addr + "/hooks/"

// LogsURL is where Claude Code sends its OpenTelemetry log events.
var LogsURL = "http://" + Addr + "/v1/logs"

// DataDir returns the data folder. GARRET_DATA_DIR overrides it.
func DataDir() (string, error) {
	if d := os.Getenv("GARRET_DATA_DIR"); d != "" {
		return d, nil
	}
	switch runtime.GOOS {
	case "windows":
		if d := os.Getenv("LOCALAPPDATA"); d != "" {
			return filepath.Join(d, Name), nil
		}
	case "darwin":
		h, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		return filepath.Join(h, "Library", "Application Support", Name), nil
	default:
		if d := os.Getenv("XDG_DATA_HOME"); d != "" {
			return filepath.Join(d, Name), nil
		}
		h, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		return filepath.Join(h, ".local", "share", Name), nil
	}
	h, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(h, "AppData", "Local", Name), nil
}

// DBPath returns the database file path inside the data folder.
func DBPath() (string, error) {
	d, err := DataDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(d, Name+".db"), nil
}

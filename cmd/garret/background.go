package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"

	"github.com/Jose-Maria-Martins/Garret/internal/app"
	"github.com/Jose-Maria-Martins/Garret/internal/autostart"
	"github.com/Jose-Maria-Martins/Garret/internal/background"
	"github.com/Jose-Maria-Martins/Garret/internal/loopback"
)

var errWindowsOnly = errors.New("not supported yet on this OS (Windows only)")

// serveBackground starts `garret serve` detached with its output in the log file,
// then returns. If the port is taken the new recorder logs that and exits.
func serveBackground(dir string) error {
	if runtime.GOOS != "windows" {
		return errWindowsOnly
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	log, err := background.OpenLog(dir, background.MaxLog)
	if err != nil {
		return err
	}
	defer log.Close()
	return background.Start(exe, log)
}

func cmdStop() error {
	if runtime.GOOS != "windows" {
		return errWindowsOnly
	}
	dir, err := app.DataDir()
	if err != nil {
		return err
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	msg, err := background.Stop(dir, filepath.Base(exe), background.SystemProc())
	if err != nil {
		return err
	}
	fmt.Println(msg)
	return nil
}

func autostartOptions() (autostart.Options, error) {
	exe, err := os.Executable()
	if err != nil {
		return autostart.Options{}, err
	}
	return autostart.Options{
		Sys:          autostart.NewSys(),
		Exe:          exe,
		LocalAppData: os.Getenv("LOCALAPPDATA"),
		TempDir:      os.TempDir(),
		Running: func() bool {
			_, err := loopback.GetStatus(context.Background())
			return err == nil
		},
		Out: func(f string, a ...any) { fmt.Printf(f+"\n", a...) },
	}, nil
}

func cmdAutostart(args []string) error {
	if runtime.GOOS != "windows" {
		return errWindowsOnly
	}
	if len(args) != 1 {
		return errors.New("usage: garret autostart on|off|status")
	}
	o, err := autostartOptions()
	if err != nil {
		return err
	}
	if o.LocalAppData == "" {
		return errors.New("LOCALAPPDATA is not set")
	}
	switch args[0] {
	case "on":
		return autostart.On(o)
	case "off":
		return autostart.Off(o)
	case "status":
		fmt.Println(autostartLine())
		return nil
	}
	return errors.New("usage: garret autostart on|off|status")
}

// autostartLine says whether Garret starts with Windows.
func autostartLine() string {
	if runtime.GOOS != "windows" {
		return "autostart: not supported yet on this OS"
	}
	o, err := autostartOptions()
	if err != nil {
		return fmt.Sprintf("autostart: error: %v", err)
	}
	on, cmd, err := autostart.Status(o)
	switch {
	case err != nil:
		return fmt.Sprintf("autostart: error: %v", err)
	case on:
		return "autostart: on (" + cmd + ")"
	}
	return "autostart: off"
}

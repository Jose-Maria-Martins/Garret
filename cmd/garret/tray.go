package main

import (
	"context"
	"errors"
	"log"
	"time"

	"github.com/Jose-Maria-Martins/Garret/internal/app"
	"github.com/Jose-Maria-Martins/Garret/internal/autostart"
	"github.com/Jose-Maria-Martins/Garret/internal/server"
	"github.com/Jose-Maria-Martins/Garret/internal/store"
	"github.com/Jose-Maria-Martins/Garret/internal/tray"
)

// startTray shows the tray icon on its own goroutine. quit ends the recorder like
// Ctrl+C. The returned function removes the icon and waits briefly for that, so no
// ghost icon is left behind when the recorder exits. A tray that fails only logs.
func startTray(st *store.Store, srv *server.Server, quit context.CancelFunc) (stop func()) {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		if err := tray.Run(ctx, trayOptions(st, srv, quit)); err != nil {
			log.Printf("tray: %v", err)
		}
	}()
	return func() {
		cancel()
		select {
		case <-done:
		case <-time.After(2 * time.Second):
		}
	}
}

func trayOptions(st *store.Store, srv *server.Server, quit context.CancelFunc) tray.Options {
	// The recorder is this process, so autostart never needs to ask the port, and the
	// tray makes no HTTP call.
	asOpts := func() (autostart.Options, error) {
		o, err := autostartOptions()
		if err != nil {
			return o, err
		}
		if o.LocalAppData == "" {
			return o, errors.New("LOCALAPPDATA is not set")
		}
		o.Running = func() bool { return true }
		o.Out = func(f string, a ...any) { log.Printf("autostart: "+f, a...) }
		return o, nil
	}
	return tray.Options{
		URL: "http://" + app.Addr + "/",
		Status: func() (tray.Status, error) {
			t, err := st.Totals()
			if err != nil {
				return tray.Status{}, err
			}
			s := tray.Status{Dropped: srv.Dropped()}
			if t.LastEvent != "" {
				if at, err := time.Parse(store.TimeFormat, t.LastEvent); err == nil {
					s.LastEvent = at
				}
			}
			return s, nil
		},
		Quit: quit,
		Autostart: func() (bool, error) {
			o, err := asOpts()
			if err != nil {
				return false, err
			}
			on, _, err := autostart.Status(o)
			return on, err
		},
		SetAutostart: func(on bool) error {
			o, err := asOpts()
			if err != nil {
				return err
			}
			if on {
				return autostart.On(o)
			}
			return autostart.Off(o)
		},
		Logf: log.Printf,
	}
}

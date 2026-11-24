// Command garret records what AI coding agents do on this machine. Watch only.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"time"

	"github.com/Jose-Maria-Martins/Garret/internal/adapter"
	_ "github.com/Jose-Maria-Martins/Garret/internal/adapter/claudecode"
	"github.com/Jose-Maria-Martins/Garret/internal/app"
	"github.com/Jose-Maria-Martins/Garret/internal/cowork"
	"github.com/Jose-Maria-Martins/Garret/internal/loopback"
	"github.com/Jose-Maria-Martins/Garret/internal/rewind"
	"github.com/Jose-Maria-Martins/Garret/internal/server"
	"github.com/Jose-Maria-Martins/Garret/internal/sources"
	"github.com/Jose-Maria-Martins/Garret/internal/store"
	"github.com/Jose-Maria-Martins/Garret/internal/summary"
)

const usage = `usage: garret <command>

  serve [--background]           run the recorder on 127.0.0.1:47600 (--background: Windows only, no window)
  stop                           stop a running recorder, cleanly if it can (Windows only)
  autostart on|off|status        start the recorder with Windows (Windows only)
  install <agent> [--settings F] [--telemetry]
                                 add the agent's hooks (agents: claude-code); --telemetry also
                                 sends its usage (model, tokens, cost) to the recorder
  uninstall <agent> [--settings F]
  status [--settings F]          recorder state, hooks, event counts
  today [--date YYYY-MM-DD]      text summary of a day
  rebuild                        derive the events table again from the raw events
  rewind [--week YYYY-Www]       Agents Wrapped: text summary of an ISO week (default this week)
  prune --dry-run [--full-days N] [--keep-days N]
                                 show what pruning old data would free (changes nothing)
`

func main() {
	if len(os.Args) < 2 {
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "serve":
		err = cmdServe(os.Args[2:])
	case "stop":
		err = cmdStop()
	case "autostart":
		err = cmdAutostart(os.Args[2:])
	case "install":
		err = cmdInstall(os.Args[2:], true)
	case "uninstall":
		err = cmdInstall(os.Args[2:], false)
	case "status":
		err = cmdStatus(os.Args[2:])
	case "today":
		err = cmdToday(os.Args[2:])
	case "rewind":
		err = cmdRewind(os.Args[2:])
	case "rebuild":
		err = cmdRebuild()
	case "prune":
		err = cmdPrune(os.Args[2:])
	case "help", "-h", "--help":
		fmt.Print(usage)
	default:
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s: %v\n", app.Name, err)
		os.Exit(1)
	}
}

func openStore() (*store.Store, error) {
	dir, err := app.DataDir()
	if err != nil {
		return nil, err
	}
	return store.Open(dir)
}

// parseMixed parses flags that may come before or after one positional argument.
func parseMixed(fs *flag.FlagSet, args []string) (string, error) {
	if err := fs.Parse(args); err != nil {
		return "", err
	}
	if fs.NArg() == 0 {
		return "", nil
	}
	pos := fs.Arg(0)
	if err := fs.Parse(fs.Args()[1:]); err != nil {
		return "", err
	}
	if fs.NArg() > 0 {
		return "", fmt.Errorf("unexpected argument %q", fs.Arg(0))
	}
	return pos, nil
}

func cmdServe(args []string) error {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	bg := fs.Bool("background", false, "start the recorder detached, with no window, and return (Windows only)")
	withTray := fs.Bool("tray", false, "show a tray icon (Windows; used by serve --background)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	dir, err := app.DataDir()
	if err != nil {
		return err
	}
	if *bg {
		return serveBackground(dir)
	}
	st, err := openStore()
	if err != nil {
		return err
	}
	defer st.Close()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	ctx, quit := context.WithCancel(ctx)
	defer quit()
	srv := server.New(st, app.Port)
	srv.DataDir = dir
	if *withTray {
		// Only once the port is ours, so a second recorder that loses the race never
		// flashes an icon.
		var stopTray func()
		srv.OnListening = func() { stopTray = startTray(st, srv, quit) }
		defer func() {
			if stopTray != nil {
				stopTray()
			}
		}()
	}
	return srv.Run(ctx)
}

func cmdInstall(args []string, install bool) error {
	fs := flag.NewFlagSet("install", flag.ContinueOnError)
	settings := fs.String("settings", "", "settings file (default ~/.claude/settings.json)")
	telemetry := fs.Bool("telemetry", false, "install: also send the agent's usage (model, tokens, cost) to the recorder")
	name, err := parseMixed(fs, args)
	if err != nil {
		return err
	}
	if name == "" {
		return fmt.Errorf("name an agent: %v", adapter.Names())
	}
	a, ok := adapter.Get(name)
	if !ok {
		return fmt.Errorf("unknown agent %q (known: %v)", name, adapter.Names())
	}
	exe, _ := os.Executable()
	opts := adapter.InstallOpts{
		SettingsPath: *settings,
		BinaryPath:   exe,
		Telemetry:    *telemetry,
		Out:          func(f string, a ...any) { fmt.Printf(f+"\n", a...) },
	}
	if install {
		return a.Install(opts)
	}
	return a.Uninstall(opts)
}

func cmdStatus(args []string) error {
	fs := flag.NewFlagSet("status", flag.ContinueOnError)
	settings := fs.String("settings", "", "settings file (default ~/.claude/settings.json)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	ls, lerr := loopback.GetStatus(context.Background())
	if lerr == nil {
		fmt.Printf("recorder: running on %s\n", app.Addr)
	} else {
		fmt.Printf("recorder: not running\n")
	}
	fmt.Println(autostartLine())
	for _, h := range sources.Hooks(*settings) {
		switch {
		case h.Error != "":
			fmt.Printf("hooks %s: error: %s\n", h.Agent, h.Error)
		case h.Installed:
			fmt.Printf("hooks %s: installed (%s)\n", h.Agent, h.Detail)
		default:
			fmt.Printf("hooks %s: not installed (%s)\n", h.Agent, h.Detail)
		}
		if h.Error == "" {
			fmt.Printf("usage telemetry %s: %s\n", h.Agent, onOff(h.Telemetry))
		}
	}
	if lerr == nil {
		fmt.Println(sources.CoworkLine(ls.CoworkSessions, ls.LastCowork, cowork.Find(cowork.Patterns)))
		fmt.Printf("events: %d raw, %d normalised\nlast event: %s\nlast telemetry: %s\ndropped: %d\n", ls.Raw, ls.Events, orNone(ls.LastEvent), orNever(ls.LastTelemetry), ls.Dropped)
		fmt.Println(dataLine())
		return nil
	}
	st, err := openStore()
	if err != nil {
		return err
	}
	defer st.Close()
	t, err := st.Totals()
	if err != nil {
		return err
	}
	fmt.Println(sources.CoworkLine(t.CoworkSessions, t.LastCowork, cowork.Find(cowork.Patterns)))
	fmt.Printf("events: %d raw, %d normalised\nlast event: %s\nlast telemetry: %s\ndropped: unknown (recorder not running)\n", t.Raw, t.Events, orNone(t.LastEvent), orNever(t.LastTelemetry))
	fmt.Println(dataLine())
	return nil
}

func orNone(s string) string {
	if s == "" {
		return "none"
	}
	return s
}

func orNever(s string) string {
	if s == "" {
		return "never"
	}
	return s
}

func onOff(on bool) string {
	if on {
		return "on"
	}
	return "off"
}

func cmdToday(args []string) error {
	fs := flag.NewFlagSet("today", flag.ContinueOnError)
	date := fs.String("date", "", "day to summarise, YYYY-MM-DD (default today, local time)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	day := time.Now()
	if *date != "" {
		d, err := time.ParseInLocation("2006-01-02", *date, time.Local)
		if err != nil {
			return fmt.Errorf("--date must be YYYY-MM-DD")
		}
		day = d
	}
	st, err := openStore()
	if err != nil {
		return err
	}
	defer st.Close()
	sum, err := summary.Day(st, day)
	if err != nil {
		return err
	}
	summary.WriteText(os.Stdout, sum)
	return nil
}

func cmdRebuild() error {
	st, err := openStore()
	if err != nil {
		return err
	}
	defer st.Close()
	raws, evs, err := st.Rebuild()
	if err != nil {
		return err
	}
	fmt.Printf("rebuilt events: %d raw events read, %d events written\n", raws, evs)
	return nil
}

func cmdRewind(args []string) error {
	fs := flag.NewFlagSet("rewind", flag.ContinueOnError)
	week := fs.String("week", "", "ISO week to summarise, YYYY-Www (default the current week)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	dir, err := app.DataDir()
	if err != nil {
		return err
	}
	st, err := store.OpenReadOnly(dir)
	if err != nil {
		return err
	}
	defer st.Close()
	w, err := rewind.Week(st, *week, time.Now())
	if err != nil {
		return err
	}
	rewind.WriteText(os.Stdout, w)
	return nil
}

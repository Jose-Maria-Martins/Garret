package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/Jose-Maria-Martins/Garret/internal/app"
	"github.com/Jose-Maria-Martins/Garret/internal/store"
)

// dataLine is the `data:` line of `garret status`. It reads the database read-only, so it
// is the same whether or not the recorder runs.
func dataLine() string {
	dir, err := app.DataDir()
	if err != nil {
		return "data: unknown (" + err.Error() + ")"
	}
	st, err := store.OpenReadOnly(dir)
	if err != nil {
		return "data: unknown (" + err.Error() + ")"
	}
	defer st.Close()
	info, err := st.DataInfo()
	if err != nil {
		return "data: unknown (" + err.Error() + ")"
	}
	return formatDataLine(info)
}

func formatDataLine(d store.DataInfo) string {
	total := d.DBBytes + d.WALBytes + d.SHMBytes
	line := fmt.Sprintf("data: %s on disk (database %s, write-ahead log %s, log index %s)",
		humanBytes(total), humanBytes(d.DBBytes), humanBytes(d.WALBytes), humanBytes(d.SHMBytes))
	if d.FullSince == "" && d.EventsSince == "" {
		return line + ", nothing recorded yet"
	}
	return fmt.Sprintf("%s, full payloads since %s, events since %s", line, localDate(d.FullSince), localDate(d.EventsSince))
}

// localDate shows a stored time as a date in local time, or "none".
func localDate(ts string) string {
	t, err := time.Parse(store.TimeFormat, ts)
	if err != nil {
		return "none"
	}
	return t.Local().Format("2006-01-02")
}

func humanBytes(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	f, suffix := float64(n), ""
	for _, s := range []string{"KB", "MB", "GB", "TB"} {
		f /= unit
		suffix = s
		if f < unit {
			break
		}
	}
	return fmt.Sprintf("%.1f %s", f, suffix)
}

func cmdPrune(args []string) error {
	fs := flag.NewFlagSet("prune", flag.ContinueOnError)
	dry := fs.Bool("dry-run", false, "show what pruning would do, without changing anything")
	fullDays := fs.Int("full-days", 30, "days to keep full payloads")
	keepDays := fs.Int("keep-days", 365, "days to keep events and usage")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() > 0 {
		return fmt.Errorf("unexpected argument %q", fs.Arg(0))
	}
	if !*dry {
		fmt.Fprintf(os.Stderr, "%s: only prune --dry-run exists for now; nothing was changed\n", app.Name)
		os.Exit(2)
	}
	if *fullDays < 0 || *keepDays <= *fullDays {
		return fmt.Errorf("--keep-days must be larger than --full-days, and --full-days not negative")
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
	now := time.Now()
	plan, err := st.PrunePlan(now, *fullDays, *keepDays)
	if err != nil {
		return err
	}
	writePrunePlan(os.Stdout, now, *fullDays, *keepDays, plan)
	return nil
}

func writePrunePlan(w io.Writer, now time.Time, fullDays, keepDays int, p store.PrunePlan) {
	day := func(t time.Time) string { return t.Local().Format("2006-01-02") }
	fmt.Fprintf(w, "Garret prune, dry run: nothing is changed (%s, local time)\n\n", now.Local().Format("2006-01-02 15:04"))
	fmt.Fprintf(w, "Full payloads are kept %d days (since %s). Events and usage are kept %d days (since %s).\n\n", fullDays, day(p.FullCutoff), keepDays, day(p.KeepCutoff))
	fmt.Fprintf(w, "%-44s %8s %10s\n", "Step", "Rows", "Frees")
	row := func(name string, t store.Tier) { fmt.Fprintf(w, "%-44s %8d %10s\n", name, t.Rows, humanBytes(t.Bytes)) }
	row(fmt.Sprintf("Slim raw payloads (%d to %d days)", fullDays, keepDays), p.Slim)
	row(fmt.Sprintf("Delete telemetry (%d to %d days)", fullDays, keepDays), p.Telemetry)
	row(fmt.Sprintf("Delete raw payloads (over %d days)", keepDays), p.Raw)
	row(fmt.Sprintf("Delete events (over %d days)", keepDays), p.Events)
	row(fmt.Sprintf("Delete telemetry (over %d days)", keepDays), p.OldTelemetry)
	row(fmt.Sprintf("Delete model requests (over %d days)", keepDays), p.APIRequests)
	fmt.Fprintf(w, "%-44s %8s %10s\n\n", "Total", "", humanBytes(p.Freed))
	fmt.Fprintf(w, "Days that would get a daily summary row: %d\n", p.Days)
	fmt.Fprintf(w, "Database now %s, about %s after a prune.\n", humanBytes(p.DBBefore), humanBytes(p.DBAfter))
	fmt.Fprintln(w, "The file only shrinks after a vacuum, which the real prune will do.")
}

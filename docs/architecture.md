# Architecture

```
Claude Code --HTTP hook-------------------> garret serve (127.0.0.1:47600) --> SQLite
Claude Code --command hook (SessionStart)--> curl (async) ------------POST--^
                                                      |
                                    dashboard page + `garret today`
```

Garret is watch only. It records what an agent does and never blocks, changes or delays it.

## Why replies are immediate

Claude Code waits for a synchronous hook to answer. So the HTTP handler does as little as possible: it reads the body (at most 1 MB; a larger body is stored as a truncated copy inside a wrapper that says so), puts `(agent, received_at, body)` on a buffered channel of 1024 entries and replies `200` with `{}`. It never waits for the database. One writer goroutine takes entries off the channel, inserts the raw row, runs the adapter's `Normalize` and inserts the derived rows. If the channel is full the event is dropped and counted (`dropped` in `garret status`), and the reply is still `{}`. If the recorder is not running, a POST to a closed loopback port fails in about 2 ms and Claude Code carries on (a failed or timed-out HTTP hook is non-blocking unless `onFailure` is `block`, which Garret never sets).

## Packages

| Path | Job |
| --- | --- |
| `cmd/garret` | command dispatch with the standard library `flag` |
| `internal/app` | program name, port, data folder per OS |
| `internal/store` | SQLite schema, raw insert, derived insert, queries, rebuild |
| `internal/adapter` | `Event`, the `Adapter` interface, registry, `Derive` |
| `internal/adapter/claudecode` | normalise, install, uninstall, status |
| `internal/server` | HTTP handlers, writer goroutine, embedded dashboard files |
| `internal/loopback` | the only code allowed to open an outbound connection (used by `garret status`) |
| `internal/summary` | the day summary shared by `garret today` and `/api/day` |

A test walks the Go files and fails if any file outside `internal/loopback` uses `http.Client`, `http.Get`, `http.Post`, `http.NewRequest`, `http.DefaultClient`, `net.Dial` or `net.DialTimeout`.

## Recorder rules

- Listens on `127.0.0.1:47600` only. Refuses any request whose remote address is not loopback, and any request whose `Host` header is not `127.0.0.1:47600` or `localhost:47600` (stops a web page reaching the dashboard through DNS rebinding). Non-GET requests under `/api/` get 405. A request with an `Origin` header other than the recorder's own address gets 403, so a web page open in the browser cannot post forged events.
- Default log output contains no payload content.
- On Ctrl+C: stop accepting, drain the channel, close the database.

## Data

Data folder: `%LOCALAPPDATA%\garret\` on Windows, `~/Library/Application Support/garret/` on macOS, `$XDG_DATA_HOME/garret/` (fallback `~/.local/share/garret/`) on Linux. `GARRET_DATA_DIR` overrides it. The folder is created with mode 0700 and the database with 0600. On Windows these Unix modes are advisory only; Garret relies on the default per-user ACL of the profile folder and does not set ACLs itself. SQLite runs in WAL mode.

- `events_raw`: `id`, `received_at` (UTC, RFC 3339 with milliseconds), `agent`, `payload` (JSON text exactly as received).
- `events` (rebuildable with `garret rebuild`): `id`, `raw_id`, `ts`, `agent`, `session_id`, `cwd`, `phase`, `kind`, `tool_name`, `target`, `domain`, `ok`, `bytes_in`, `bytes_out`, `duration_ms`. Indexes on `ts` and `session_id`.

The `events` table has no `tool_use_id` column (the data model in the plan does not list one). The day summary therefore pairs a `before` row with its `after` or `failed` row by session, kind, tool name and target, in time order. Two identical calls running at the same time are still paired correctly in count, but not necessarily row for row.

## Dashboard and summary

`GET /` serves the embedded page (plain HTML, CSS, JS; no build step). `GET /api/day?date=YYYY-MM-DD` returns the summary (default today, local time zone), `GET /api/raw/{id}` one raw payload, `GET /api/status` the counts used by `garret status`.

Headline counts: sessions are distinct session ids; sites are distinct domains fetched; files written are distinct file paths; commands are shell calls; MCP calls are MCP tool calls. A tool call is counted once, not once per phase.

# Garret: build plan for milestones 1 to 3

This is the brief for the implementer. It replaces the earlier copy of `phase-0-plan.md` that lived in this file. `phase-0-plan.md` stays as the original Phase 0 brief and `roadmap.md` as the long view. Where this file and `phase-0-plan.md` disagree, this file wins, because it was checked against the Claude Code hooks reference on 10 Nov 2026.

## Goal

A program on my own Windows PC that records what my AI coding agents do (sites fetched and searched, files read and written, commands run, MCP tools called) and shows it on a local page. Watch only. It never blocks, changes or delays the agent.

This run builds milestones 1 to 3 for Claude Code only: receive and store, normalise, see it. Codex, OpenCode and start-at-login are not in this run.

## Fixed decisions

- Go 1.27, module path `github.com/Jose-Maria-Martins/Garret`. Windows 11 x64 first; must also compile for macOS and Linux.
- Program name `garret`, held in one constant (`internal/app`), together with the port `47600`.
- SQLite through `modernc.org/sqlite` (pure Go, no cgo). No other third-party module without a reason written in `docs/dependencies.md`. Exact versions.
- Local only. No outbound network calls. Never read or store any agent credential.
- Fail open. If the recorder is stopped or broken, Claude Code carries on unchanged.
- No frontend build step, no npm. Dashboard is plain HTML, CSS and JS embedded with `embed`.

## Smart App Control (found 10 Nov 2026)

Smart App Control is enforcing on my PC. It blocks unsigned executables built here: a `go build -o hello.exe` result and Go's own `vet.exe` were both refused ("An Application Control policy has blocked this file"). `go run` and `go test` did work. Consequences for this run:

- Never run a binary produced by `go build -o`. Start the program with `go run ./cmd/garret <command>`.
- `go build ./...` is still used as a compile check (it runs nothing). `go vet` is skipped; use `gofmt -l .` instead.
- No hook may point at `garret.exe`. The `SessionStart` hook uses `curl`, which ships signed with Windows.
- Do not try to get around a block (no renaming, copying, signing or policy changes). If `go run` or `go test` gets blocked, stop and report.

## What the hooks reference says (verified 10 Nov 2026)

Source: https://code.claude.com/docs/en/hooks

- Config lives in `~/.claude/settings.json`: `hooks` → event name → array of matcher groups → `hooks` array. A group with no `matcher` matches everything.
- HTTP hook: `{ "type": "http", "url": "...", "timeout": <seconds> }`. The event JSON is the POST body. Non-2xx, connection failure and timeout are all non-blocking unless `onFailure` is `"block"`. We never set `onFailure`.
- Claude Code waits for a synchronous hook's reply. So the reply must be immediate.
- **`SessionStart` does not accept HTTP hooks**, only `command` and `mcp_tool`. This is the one change from the old plan. `async: true` exists for command hooks only.
- Common fields: `session_id`, `prompt_id`, `transcript_path`, `cwd`, `permission_mode`, `hook_event_name`; subagent context adds `agent_id`, `agent_type`.
- `PreToolUse`: `tool_name`, `tool_input`, `tool_use_id`; MCP tools add `mcp_server` (`name`, `source`).
- `PostToolUse`: same plus `tool_response` and optional `duration_ms`.
- `PostToolUseFailure`: `tool_name`, `tool_input`, `tool_use_id`, `error` (string), optional `is_interrupt`, `duration_ms`.
- `UserPromptSubmit`: `prompt`. `SessionStart`: `source`, optional `model`. `SessionEnd`: `reason`. `SubagentStart`: `agent_id`, `agent_type`. `SubagentStop`: those plus `agent_transcript_path`, `last_assistant_message`.
- `tool_input` by tool: Bash and PowerShell `command`; Write `file_path`, `content`; Edit `file_path`, `old_string`, `new_string`; Read `file_path`; Glob `pattern`, `path`; Grep `pattern`, `path`; WebFetch `url`; WebSearch `query`; Agent `prompt`, `description`, `subagent_type`. MCP tools are named `mcp__<server>__<tool>`.

Measured on this machine: a POST to a closed port on `127.0.0.1` fails in about 2 ms, a POST to a live local server returns in 2 to 5 ms. So HTTP hooks cost nothing noticeable whether the recorder is up or down.

## Architecture

```
Claude Code --HTTP hook-------------------> garret serve (127.0.0.1:47600) --> SQLite
Claude Code --command hook (SessionStart)--> curl (async) ------------POST--^
                                                      |
                                    dashboard page + `garret today`
```

Layout:

```
cmd/garret/main.go            command dispatch (standard library `flag`, no CLI framework)
internal/app/                 name, port, data folder per OS
internal/store/               SQLite: schema, raw insert, derived insert, queries
internal/adapter/             Event type, Adapter interface, registry
internal/adapter/claudecode/  normalise + install/uninstall/status
internal/server/              HTTP handlers, writer goroutine, embedded web files
internal/loopback/            the only code allowed to open an outbound connection
internal/summary/             the "day" summary shared by `today` and the dashboard API
internal/server/web/          index.html, app.js, style.css
testdata/claude-code/         one JSON payload per event kind
docs/
```

### Recorder (`garret serve`)

- Listens on `127.0.0.1:47600` only. Rejects any request whose remote address is not loopback, and any request whose `Host` header is not `127.0.0.1:47600` or `localhost:47600` (stops a web page from reaching the dashboard through DNS rebinding). Non-GET requests to `/api/` are refused.
- `POST /hooks/{agent}`: read the body (cap 1 MB; if larger, store a truncated copy inside a wrapper `{"truncated":true,"original_bytes":N,"head":"..."}`), push `(agent, received_at, body)` onto a buffered channel (size 1024), reply `200` with body `{}`. If the channel is full, drop the event, count the drop, and still reply `{}`. Never wait on the database in the handler.
- One writer goroutine takes from the channel, inserts into `events_raw`, runs the adapter's `Normalize`, inserts into `events`. A normalise error is logged without the payload and the raw row is kept.
- On Ctrl+C: stop accepting, drain the channel, close the database.
- Default log level prints no payload content.
- Data folder: `%LOCALAPPDATA%\garret\` on Windows, `~/Library/Application Support/garret/` on macOS, `$XDG_DATA_HOME/garret/` (fallback `~/.local/share/garret/`) on Linux. Folder mode `0700`, file `0600`. The environment variable `GARRET_DATA_DIR` overrides the folder (used by tests). WAL mode.

### Data model

`events_raw`: `id` integer primary key, `received_at` (UTC, RFC 3339 with milliseconds), `agent`, `payload` (JSON text exactly as received).

`events` (rebuildable): `id`, `raw_id`, `ts`, `agent`, `session_id`, `cwd`, `phase` (`before` | `after` | `failed` | `none`), `kind` (`session_start` | `session_end` | `prompt` | `web_fetch` | `web_search` | `file_read` | `file_write` | `shell` | `mcp_call` | `subagent` | `other`), `tool_name`, `target`, `domain`, `ok` (nullable), `bytes_in`, `bytes_out` (nullable), `duration_ms` (nullable). Index on `ts` and on `session_id`.

### Adapter interface

```go
type Adapter interface {
    Name() string
    Normalize(raw []byte) ([]Event, error)
    Install(opts InstallOpts) error
    Uninstall(opts InstallOpts) error
    Status(opts InstallOpts) (InstallStatus, error)
}
```

`InstallOpts` carries the settings file path (default `~/.claude/settings.json`, overridable with `--settings`) and the path of the running binary.

### Claude Code normalisation

| Payload | kind | target | notes |
| --- | --- | --- | --- |
| `SessionStart` | `session_start` | `source` | phase `none` |
| `SessionEnd` | `session_end` | `reason` | phase `none` |
| `UserPromptSubmit` | `prompt` | first 200 characters of `prompt` | `bytes_in` = prompt length |
| `SubagentStart` / `SubagentStop` | `subagent` | `agent_type` | phase `before` / `after` |
| tool `WebFetch` | `web_fetch` | host + path of `url` | `domain` = host |
| tool `WebSearch` | `web_search` | `query` | |
| tool `Read`, `Glob`, `Grep` | `file_read` | `file_path`, or `pattern` (with `path` when set) | |
| tool `Write`, `Edit`, `NotebookEdit` | `file_write` | `file_path` (`notebook_path` for NotebookEdit) | |
| tool `Bash`, `PowerShell` | `shell` | `command` | |
| tool `Agent` | `subagent` | `subagent_type`: `description` | |
| tool `mcp__<server>__<tool>` | `mcp_call` | `<server>/<tool>` | split on the first `__` after the prefix |
| anything else | `other` | tool name, or the event name | |

Phase: `PreToolUse` → `before`; `PostToolUse` → `after`, `ok` true; `PostToolUseFailure` → `failed`, `ok` false. `bytes_in` = length of the raw `tool_input` JSON, `bytes_out` = length of the raw `tool_response` JSON. `ts` is the receive time. Unknown fields are ignored, missing fields never cause a panic.

### Install (`garret install claude-code`)

Writes one group per event into the settings file, with no `matcher`:

- `SessionEnd`, `UserPromptSubmit`, `PreToolUse`, `PostToolUse`, `PostToolUseFailure`, `SubagentStart`, `SubagentStop`:
  `{ "hooks": [ { "type": "http", "url": "http://127.0.0.1:47600/hooks/claude-code", "timeout": 2 } ] }`
- `SessionStart`:
  `{ "hooks": [ { "type": "command", "command": "curl.exe -s -m 1 -X POST -H \"Content-Type: application/json\" --data-binary @- http://127.0.0.1:47600/hooks/claude-code", "async": true } ] }`
  Write `curl.exe` on Windows and `curl` on macOS and Linux. The `{}` reply goes to stdout, which is a valid empty hook result.

Rules:

- Copy the settings file to `settings.json.garret-backup-<timestamp>` before any change. If the file does not exist, create it with only our hooks.
- Keep every existing key, hook and group, in the same order. Parse into an order-preserving structure (for example `json.RawMessage` values with a recorded key order), not into a plain map that reorders keys. Append our group at the end of each event's array.
- An entry is ours when its `url` starts with `http://127.0.0.1:47600/hooks/` or its `command` contains `http://127.0.0.1:47600/hooks/`. Running install twice changes nothing the second time.
- Print each event name and what was added. `uninstall` removes only our entries, removes a group or event array it has emptied, and prints what it removed.
- If the settings file is not valid JSON, stop with an error and change nothing.

### Outbound connections

There is no `garret hook` command in this run (it comes back with Codex in milestone 4). `internal/loopback` is used by `garret status` only. It is the only package that may open an outbound connection, and its address is the constant `127.0.0.1:47600`. A test walks the non-test Go files and fails if any file outside `internal/loopback` uses `http.Client`, `http.Get`, `http.Post`, `http.NewRequest`, `http.DefaultClient`, `net.Dial` or `net.DialTimeout`.

### Other commands

- `garret status`: recorder running or not (GET `/api/status` through `internal/loopback`), hooks installed or not for each adapter, event count, time of last event, dropped-event count.
- `garret today [--date YYYY-MM-DD]`: text summary. Sessions, top domains with counts, files written, commands run, MCP tools called. Reads the database directly, so it works with the recorder stopped.
- `garret rebuild`: empty `events` and derive it again from `events_raw`.

### Dashboard

`GET /` serves one page. `GET /api/day?date=YYYY-MM-DD` (default today, local time zone) returns counts, sessions with their events, domains, files written and MCP tools. `GET /api/raw/{id}` returns one raw payload. `GET /api/status` returns counts for `garret status`.

The page shows, newest first: headline counts (sessions, sites, files written, commands, MCP calls); a timeline grouped by session with time, kind and target, where clicking a row shows the raw JSON; three lists (domains with count, files written, MCP servers and tools); a date picker. To keep the timeline readable, show one row per tool call: hide the `before` row when an `after` or `failed` row exists for the same call. Every value from the database goes into the page with `textContent`, never `innerHTML`. Plain and readable, system fonts, works in light and dark. No charts.

## Milestones and checks

Work in order. After each milestone run `go build ./...`, `gofmt -l .` (must print nothing) and `go test ./...`; all must pass before the next one.

1. **Receive and store.** `serve`, `events_raw`, `install`, `uninstall`, `status`.
   - Test: POST a payload to a test server, the row is in `events_raw` byte for byte.
   - Test: oversized body is truncated and marked.
   - Test: wrong `Host` header is refused.
   - Test: install into a temp settings file that already has other hooks and unrelated keys: the others are untouched and in the same order, a backup exists, a second install is a no-op, uninstall brings the file back to the same JSON content.
   - Test: the outbound-connection rule above.
   - Manual: start `go run ./cmd/garret serve` with `GARRET_DATA_DIR` set to a temp folder, POST a fixture with `curl`, confirm the reply is `{}` and the row exists; measure the reply time over 100 requests and write the median into the journal.
2. **Normalise.** `events`, the Claude Code adapter, `rebuild`.
   - Table-driven test: every fixture in `testdata/claude-code/` gives the expected `kind`, `phase`, `target`, `domain`, `ok`.
   - Fixtures are built from the examples in the hooks reference and say so in `testdata/claude-code/README.md`. They get replaced by real captures once the hooks are installed on my machine.
   - Test: `rebuild` gives the same `events` rows as live ingestion.
3. **See it.** `today` and the dashboard.
   - Test: the day summary over a seeded database gives the expected counts and lists.
   - Manual: with seeded data, open `http://127.0.0.1:47600/`, check counts, timeline, raw JSON on click, date picker.

## Limits for the implementer

- Do not run `garret install` or `garret uninstall` against the real `~/.claude/settings.json`. Use `--settings` with a temp file. I will run the real install myself.
- Do not write to the real data folder during tests. Use `GARRET_DATA_DIR`.
- Do not commit, push, or create a licence file.
- Do not write `README.md`. It is written separately.
- If something in this plan cannot work as written, stop and report it.

## Docs to write with the code

- `docs/architecture.md`: the diagram and the paragraph on why replies are immediate.
- `docs/agents/claude-code.md`: how its hooks work, the exact config we write, events received, what we cannot see (anything a script or child process does on its own, model traffic), the `SessionStart` exception.
- `docs/compatibility.md`: one table, agents down the side, event kinds and operating systems across. Only Claude Code on Windows is marked tested; macOS and Linux are marked "builds, not tested".
- `docs/dependencies.md`: each third-party module, its exact version and one line on why.
- `docs/journal/2026-11-10.md`: what was built, what surprised us, what is next. Facts only, including measured numbers.

## Not in this run

Codex and OpenCode (milestone 4), start at login and a release binary (milestone 5), detection, rules, OS sensors, and comparing the agents' activity with my own activity on the PC (see `roadmap.md`).

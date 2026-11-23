# Architecture

```
Claude Code --HTTP hook-------------------> garret serve (127.0.0.1:47600) --> SQLite
Claude Code --command hook (SessionStart)--> curl (async) ------------POST--^
Claude Code --OTLP/JSON usage events (opt-in)--POST /v1/logs-------------^
file watcher + session inventory (inside serve) --internal queue--^
                                                      |
                                    dashboard page + `garret today`
```

Garret is watch only. It records what an agent does and never blocks, changes or delays it.

## Why replies are immediate

Claude Code waits for a synchronous hook to answer. So the HTTP handler does as little as possible: it reads the body (at most 1 MB; a larger body is stored as a truncated copy inside a wrapper that says so), puts `(agent, received_at, body)` on a buffered channel of 1024 entries and replies `200` with `{}`. It never waits for the database. One writer goroutine takes entries off the channel, inserts the raw row, runs the adapter's `Normalize` and inserts the derived rows. If the channel is full the event is dropped and counted (`dropped` in `garret status`), and the reply is still `{}`. If the recorder is not running, a POST to a closed loopback port fails in about 2 ms and Claude Code carries on (a failed or timed-out HTTP hook is non-blocking unless `onFailure` is `block`, which Garret never sets).

## Usage telemetry receiver

`POST /v1/logs` receives Claude Code's OpenTelemetry events (`garret install claude-code --telemetry` sets the env keys that make it send them). It sits behind the same guard as the hooks and follows the same pattern as `handleHook`: it reads the body, puts it on the same queue and replies `200` with `{}` before anything is parsed or stored. The queue item has a `telemetry` flag that tells the writer to take the telemetry path instead of the hook path.

- Only `Content-Type: application/json` is accepted. Anything else (protobuf, for example) gets `415`; refusals are counted and the first one is logged, so a misconfigured exporter does not fill the log.
- The body is read up to 4 MiB. A larger body is discarded and counted in `dropped`. A body that is not valid OTLP JSON is counted and the first one logged, without its content.
- The writer calls `telemetry.Parse`. It accepts `intValue`, `doubleValue` and `stringValue` numbers, takes the event name from the `event.name` attribute or else the log body, and strips a `claude_code.` prefix. It drops these keys from record and resource attributes: `user.email`, `user.account_uuid`, `user.account_id`, `user.id`, `organization.id`, `host.name`, `host.id`, `prompt`, `prompt_text`, `response`, `body`, `tool_parameters`, `tool_input`. The raw body is never stored (it holds the email), so telemetry has no row in `events_raw` and `garret rebuild` does not touch it.
- `Store.InsertTelemetry` writes one `telemetry` row per record and, for `api_request` events, one `api_requests` row. An `api_request` with a `request_id` that is already stored is skipped whole, because exporters retry.

## Packages

| Path | Job |
| --- | --- |
| `cmd/garret` | command dispatch with the standard library `flag` |
| `internal/app` | program name, port, data folder per OS |
| `internal/store` | SQLite schema, raw insert, derived insert, telemetry insert, queries, rebuild |
| `internal/telemetry` | reads an OTLP JSON logs body, drops identity and content, returns sanitised records |
| `internal/adapter` | `Event`, the `Adapter` interface, registry, `Derive` |
| `internal/adapter/claudecode` | normalise, install, uninstall, status |
| `internal/server` | HTTP handlers, writer goroutine, embedded dashboard files |
| `internal/loopback` | the only code allowed to open an outbound connection (used by `garret status`) |
| `internal/summary` | the day summary shared by `garret today` and `/api/day` |
| `internal/watch` | file watcher: session roots, ignore list, merging, Windows `ReadDirectoryChanges` |
| `internal/inventory` | what is installed at session start (MCP servers, skills, plugins, hook events) |
| `internal/cowork` | Cowork sessions: polls the desktop app's session file, writes rows, hands the folders to the file watcher |
| `internal/background` | log file, PID file, `garret stop`, detached start |
| `internal/autostart` | the Run-key value and the copy of the exe, behind an interface for tests |
| `internal/wmi` | PowerShell scripts for WMI registry and process calls |
| `internal/tray` | the Windows tray icon: window, menu, tooltip, icon loading from the embedded `.ico` |

A test walks the Go files and fails if any file outside `internal/loopback` uses `http.Client`, `http.Get`, `http.Post`, `http.NewRequest`, `http.DefaultClient`, `net.Dial` or `net.DialTimeout`.

## Recorder rules

- Listens on `127.0.0.1:47600` only. Refuses any request whose remote address is not loopback, and any request whose `Host` header is not `127.0.0.1:47600` or `localhost:47600` (stops a web page reaching the dashboard through DNS rebinding). Non-GET requests under `/api/` get 405. A request with an `Origin` header other than the recorder's own address gets 403, so a web page open in the browser cannot post forged events.
- Default log output contains no payload content.
- On Ctrl+C: stop accepting, drain the channel, close the database.

## Data

Data folder: `%LOCALAPPDATA%\garret\` on Windows, `~/Library/Application Support/garret/` on macOS, `$XDG_DATA_HOME/garret/` (fallback `~/.local/share/garret/`) on Linux. `GARRET_DATA_DIR` overrides it. The folder is created with mode 0700 and the database with 0600. On Windows these Unix modes are advisory only; Garret relies on the default per-user ACL of the profile folder and does not set ACLs itself. SQLite runs in WAL mode.

- `events_raw`: `id`, `received_at` (UTC, RFC 3339 with milliseconds), `agent` (an adapter name, or `fs`, `inventory` or `cowork`), `payload` (JSON text exactly as received, or as Garret wrote it for `fs`, `inventory` and `cowork`).
- `events` (rebuildable with `garret rebuild`): `id`, `raw_id`, `ts`, `agent`, `session_id`, `cwd`, `phase`, `kind`, `tool_name`, `target`, `domain`, `ok`, `bytes_in`, `bytes_out`, `duration_ms`. Indexes on `ts` and `session_id`.

The `events` table has no `tool_use_id` column (the data model in the plan does not list one). The day summary therefore pairs a `before` row with its `after` or `failed` row by session, kind, tool name and target, in time order. Two identical calls running at the same time are still paired correctly in count, but not necessarily row for row.

### Telemetry tables

- `telemetry`: `id`, `received_at`, `ts` (`event.timestamp`, else `timeUnixNano`, else `received_at`), `name` (short form, for example `api_request`), `session_id`, `service` (`claude-code`, or `claude-code-desktop`), `attrs` (JSON object of the kept record attributes, plus the kept resource attributes under `resource`). Index on `received_at`.
- `api_requests`: `id`, `telemetry_id`, `ts`, `session_id`, `service`, `model`, `cost_usd`, `input_tokens` (Claude Code leaves cache tokens out of it), `output_tokens`, `cache_read_tokens`, `cache_creation_tokens`, `duration_ms`, `query_source`, `speed`, `effort`, `agent_name`, `prompt_id`, `request_id`. Indexes on `ts` and `session_id`, and a unique index on `request_id` where it is not empty. If `cost_usd` is missing, `cost_usd_micros` divided by a million is used.

Both are created with `CREATE ... IF NOT EXISTS`, so an existing database gains them when it is opened. `Totals.LastTelemetry` (in `/api/status` and `garret status`) is the newest `telemetry.received_at`.

## Storage and pruning

Nothing is deleted today. The database grows with use (about 7 MB after 16 hours of heavy use, most of it the tool output kept inside `events_raw`). Two read-only tools show where it stands:

- `garret status` ends with a `data:` line: size on disk, split into the database file, the write-ahead log (`garret.db-wal`, not `garret.log`) and its small index (`garret.db-shm`), then the date of the oldest raw row ("full payloads since", every raw row is still a full payload) and of the oldest event.
- `garret prune --dry-run [--full-days N] [--keep-days N]` (defaults 30 and 365) prints what pruning would do as of now: how many raw rows and how many bytes slimming would remove, which telemetry would go, what is older than the keep window (raw rows, events, telemetry, model requests, and the days that would get a summary row), the total freed, and the database size before and after. `garret prune` without `--dry-run` changes nothing and exits with code 2.

Both open the database read-only (`store.OpenReadOnly`), so they are safe while the recorder runs. When there is no write-ahead log the file is opened as immutable, so that no empty `-wal` or `-shm` file is created. The calculation is `Store.PrunePlan(now, fullDays, keepDays)`, a pure read. Sizes are content bytes (text lengths plus 8 per number), an estimate: the file itself only shrinks after a vacuum.

The tiers it reports are a plan, not behaviour yet: full payloads for a time, then raw rows slimmed (tool output and big inputs of Write and Edit replaced by their length and a hash) with telemetry removed, then one summary row per day in place of old rows. Rows of `fs`, `cowork` and `inventory` are never slimmed, and an inventory row that a `same_as` link points to is never slimmed or deleted. The dry run already follows those rules.

## Dashboard and summary

`GET /` serves the embedded page (plain HTML, CSS, JS; no build step). `GET /api/day?date=YYYY-MM-DD` returns the summary (default today, local time zone), `GET /api/raw/{id}` one raw payload, `GET /api/status` the counts used by `garret status`.

`/api/day` also returns `usage` for the day (cost, requests, the four token counts and `models`, ranked by cost) and a `usage` object on each session that has any. A session is matched by `session.id` equal to the hook `session_id`. The page shows the day cost beside the counts, the token and model line under them, and a "Usage" line in each session.

Each session in `/api/day` also carries `title` (the last `session_title` Claude Code sent with `SessionStart` or `UserPromptSubmit`), `surface` (`code-tab`, `cli`, or empty when no telemetry says), `model` (the model sent with `SessionStart`, else the costliest main-loop model in telemetry) and `subagents`, a list that is never null. A subagent run starts at an `Agent` call. If a typed `SubagentStart` of the same type follows within 10 seconds it is a background run and ends at the matching `SubagentStop`; otherwise it ends when the `Agent` call returns. A run whose end has not arrived is `running`. Usage rows are split by `agent_name` so a subagent's model can be found, which does not change any total.

The page has eight views switched by the URL hash: `#now` (default, today only), `#sessions`, `#session/<id>`, `#models`, `#agents`, `#timeline` (the day view with a date picker, one lane per session, drag to zoom), `#sites`, `#files` and `#data`. The nav order is Now, Sessions, Models, Agents, Timeline, Sites, Files, Data. Sessions, Models, Agents, Sites and Files share a range control (Today, 7 days, 30 days, All; default 7 days) kept in `localStorage` as `garret.range`. Presentation mode, kept in `localStorage`, shortens paths to their last segment and hides titles, prompts, commands, subagent descriptions and search queries so the page can be screenshotted.

The range endpoints are read-only and take `from` and `to` as `YYYY-MM-DD` local days, both inclusive, defaulting to today. A bad date, `from` after `to`, or a span over 400 days gets 400. They are built in `internal/summary` (`Range`, with `Day` as the one-day case) and registered in `internal/server/api.go`:

- `GET /api/sessions` lists the sessions that touch the range, each with its whole-session figures.
- `GET /api/session/{id}` returns one session in detail (prompts with their events, files, sites, commands, subagents); 404 when unknown.
- `GET /api/models` returns cost per day and per model, the main loop and subagent split, and the per-model table.
- `GET /api/agents` returns the surfaces, subagent types and MCP servers used.
- `GET /api/sites` returns the domains fetched, with search counts and what is new this week.
- `GET /api/files` returns the files read, written or changed, and the programs commands ran.
- `GET /api/data` returns the sources (hooks, telemetry, watcher, Cowork, last event), database size and pruning preview, counts and the inventory. The inventory exposes only MCP server name, type and scope, skills, plugins and hook events, never commands, hosts, arguments, headers or environment.

`GET /api/live` is a server-sent event stream for the Now view. The writer goroutine publishes each derived event as `event: row` (the `store.Row` as JSON) after the insert, and `event: usage` after telemetry stored model requests. The hub fans out with a non-blocking send to a buffer of 64 per stream, so a slow or stalled browser drops messages and never delays the writer or a hook reply; the page refetches `/api/day` at most every 2 seconds and every 15 seconds as a fallback. At most 16 streams are open at once (the 17th gets 503). The handler clears the read and write deadlines that the 10 second server timeouts would otherwise apply, sends a `: ping` comment every 20 seconds, and `Shutdown` closes every stream so stopping Garret never waits for an open tab. Every response carries a `Content-Security-Policy` that allows only the recorder's own scripts and styles, `X-Content-Type-Options: nosniff` and `Referrer-Policy: no-referrer`. The recorder registers `.js` and `.css` content types itself, because the Windows registry can map `.js` to `text/plain`.

Headline counts: sessions are distinct session ids; sites are distinct domains fetched; files written are distinct file paths; commands are shell calls; MCP calls are MCP tool calls. A tool call is counted once, not once per phase.

## Internal sources: `fs` and `inventory`

Besides agent hooks, two sources are written by Garret itself. They go into `events_raw` with `agent` set to `fs` or `inventory`, through the same single writer, and are derived into `events` by `adapter.Derive` like any other row, so `garret rebuild` handles them. They are not in the adapter registry, so `POST /hooks/fs` and `POST /hooks/inventory` answer 404 and a web page cannot forge them. Internal code adds to the queue with `Server.enqueue` (non-blocking, drop and count when full); nothing posts to the recorder over HTTP.

Nothing in `handleHook` changed. The new work happens in the writer goroutine (after a claude-code row is stored) or in goroutines of its own.

## File watcher (`internal/watch`)

Goal: record files changed by commands and scripts the agent runs (`sed`, a Python script, `git checkout`, a code generator), which hooks do not see.

- Roots come from sessions. After the writer stores a claude-code event with a `cwd`, it calls `Watcher.Note(session, cwd, time, ended)`, a non-blocking send on a buffered channel (full means dropped). `SessionEnd` ends the session. A session also counts as ended after 30 minutes with no event. A folder is watched while at least one session in it is active; when the last one ends the handle is closed. A folder inside another watched folder is covered by it and gets no handle of its own.
- Refused roots, logged once: a drive root, the home folder or any folder above it, Garret's data folder, anything inside it, and any folder that contains it (the database writes would feed the watcher forever).
- On Windows one handle per root is opened with `CreateFile` (`FILE_FLAG_BACKUP_SEMANTICS`) and read in its own goroutine with `ReadDirectoryChanges` over the whole tree (file name, directory name, last write and size filters, 64 KB buffer). Stopping calls `CancelIoEx` and then closes the handle. Other systems use a stub that opens nothing.
- Paths with a segment named `.git`, `node_modules`, `.venv`, `venv`, `__pycache__`, `.next`, `target`, `dist`, `build`, `.cache`, `.idea`, `.vs`, `.gradle`, `bin` or `obj` (below the root) are ignored. The list is one variable, `ignoredDirs`.
- Changes to one path within 1 second are merged into one change with the set of operations (`created`, `modified`, `removed`, `renamed`; a rename carries the old path). A folder that only shows as `modified` (its timestamp changed because something inside it did) is dropped.
- If the OS reports that it lost changes (a zero-byte read or `ERROR_NOTIFY_ENUM_DIR`), one marker `{"overflow":true}` is emitted for that root.
- Each change is a raw row `{"root","path","ops","old_path","session_id","overflow"}` with agent `fs`. With several sessions active in a root the most recently active one is named, except that any other session beats a Cowork session (a Cowork session's activity is refreshed by every change in its folder, so it would always look the most recent). Derived: kind `file_change`, phase `none`, target the path (`old -> new` for a rename), `cwd` the root. An overflow marker is derived as kind `file_overflow`.

The summary list "Files changed by commands" holds `file_change` rows that have no claude-code `file_write` of the same path within 5 seconds (either side), counted per target. Path comparison ignores case on Windows. Matched changes are also left out of the session timeline, since the agent's own write is already there. The count is `files_changed`.

## Inventory (`internal/inventory`)

When the writer stores a claude-code `SessionStart` it reads what the agent has installed (names only; see `docs/agents/claude-code.md` for exactly what is and is not read) and stores a raw row with agent `inventory`. If the result equals the latest full inventory for the same `cwd` (ignoring the session id), a small row `{"session_id","cwd","same_as":<raw id>}` is stored instead, so each session still links to an inventory. Derived: one event of kind `inventory`, target like `3 MCP, 5 skills, 2 plugins`. `/api/day` includes the inventory of each session (`inventory`, following a `same_as` link) and the page shows it as "Installed". The reading runs in the writer goroutine; a missing or unreadable file is skipped. `events_raw` has an extra index on `(agent, id)` for the lookup of the latest inventory.

## Cowork (`internal/cowork`)

Since 6 Oct 2026 Cowork (the agent tab of the Claude desktop app) runs in Anthropic's cloud on Pro and Max, so no hook ever fires for it. The one local trace is a file the desktop app keeps, `remote-session-spaces.json`. It lists each Cowork session and the folders on this computer it is connected to:

```json
{ "entries": [ { "sessionId": "session_014f...", "folders": ["C:\\Users\\Host\\Desktop\\Garret"] } ] }
```

It has no timestamps. Its modified time changes when the app writes it, which happens for a new session or a change of folders. Cloud Cowork reads and writes the connected folders through the desktop app on this computer, so the file watcher sees its writes (reads are not visible).

- **Finding the file.** Two glob patterns, kept in the variable `cowork.Patterns` so tests can point it at a temp folder: `%LOCALAPPDATA%\Claude-Data\claude_*\local-agent-mode-sessions\*\*\remote-session-spaces.json` (the package suffix and both uuids vary) and, for older installs, `%APPDATA%\Claude\local-agent-mode-sessions\*\*\remote-session-spaces.json`. Garret reads that one file name and nothing else in those folders.
- **Polling.** A goroutine started by `Server.startServices` checks every 30 seconds. It stats each file and parses it only when the modified time or size changed. A file that cannot be read, or holds bad JSON, is logged once (path and error, never content) and skipped until it works again. A missing or empty file is not an error. A panic in a scan is caught, so the recorder carries on.
- **Rows.** For each session id not recorded before, one raw row with agent `cowork`: `{"session_id","folders":[...],"first_seen","file_mtime","at_startup"}`. `first_seen` is when Garret first saw the session and `file_mtime` is when the app last wrote the file (both RFC 3339). The row is stored through the same queue and writer as everything else, filed at `file_mtime` when the file was written after the previous scan (so the change happened between two scans), and at the scan time otherwise. `at_startup` is true for anything found on the first scan of a run: those sessions may be old, and their real start is unknown.
- **No duplicates across restarts.** At start the poller loads the `cowork` payloads already in `events_raw` (`Store.PayloadsByAgent`), so each session keeps its latest folder list and its first `first_seen`, and nothing is written twice.
- **Folder changes.** If a known session now lists different folders, a new row with the new list is written (same session id, original `first_seen`). Every row derives its own event; the summary takes the newest folder list of the day for the session.
- **Derived event.** Kind `cowork_session`, phase `none`, session id the Cowork session id, `cwd` the first folder, target all folders joined with `; `. Like `fs` and `inventory` it is an internal source: not in the adapter registry, so `POST /hooks/cowork` answers 404.
- **Hand-off to the file watcher.** When a session is new, or its folders changed, and Garret was already running, the poller calls `Watcher.NoteCowork(session, folder, now)` for each folder. The watcher then applies its usual rules: refused roots, nesting and ignored directories. Sessions found `at_startup` are not handed over, because there is no way to tell whether they are running. A Cowork folder is tracked per folder under the session id, so a session with two folders watches both. File changes inside it carry the Cowork session id, so the `file_change` events link to the `cowork_session` event.
- **Keeping the folder watched.** Cowork sends no events that could keep a session active, so a file change under a Cowork folder (not in an ignored directory) counts as activity of that session. The folder stays watched while files keep changing, and the normal 30-minute idle end applies after the last change. Sessions of Claude Code are never touched by this.
- **Output.** `garret status` prints `cowork: N sessions seen, last <time>`, `cowork: no sessions seen` (the file exists, nothing recorded) or `cowork: none (session file not found)`. `Totals` has `cowork_sessions` and `last_cowork` for it. `garret today` and `/api/day` (`cowork`) list the sessions seen that day with their folders and the number of file changes recorded under each; the block and the page section are left out when there are none.

Limitations:

- A resumed old session is not detected: the app writes nothing new for it, so it looks like any session that was already there.
- A session that ends is not noticed either. A folder stays watched until 30 minutes after the last change in it. When a session's folder list shrinks, the dropped folder is also watched until it has been quiet for 30 minutes.
- Edits the user makes in a connected folder while it is watched are attributed to Cowork, as with Claude Code.
- Reads are not seen. Prompts, tool calls and token use are not available locally. Cost and tokens in the summary cover Claude Code only.
- A session that starts and writes its files between two scans is still recorded, but a first write that comes before Garret has opened the folder is missed (at most 30 seconds).
- A row dropped because the queue was full is not retried.

## Running in the background (`internal/background`, `internal/autostart`)

- `garret serve --background` (Windows): starts a copy of itself as `serve --tray` with no window and no console (`HideWindow`, `DETACHED_PROCESS | CREATE_NEW_PROCESS_GROUP`), output to `<data dir>\garret.log` (emptied at start if over 5 MB), and returns at once. If the port is taken the new process logs that and exits.
- `garret serve` writes its PID to `<data dir>\garret.pid` once it is listening and removes it on a clean exit, only if the file still holds its own PID. `garret stop` reads it and checks that the process is a program with the same file name as the running `garret`. It then looks for the tray window and, if there is one, asks it to quit (see the tray section) and waits up to 8 seconds for the process to go or the PID file to disappear. Only if there is no tray window, or the process is still there after 8 seconds, does it kill the process and remove the file. A file left by a dead process, or naming some other program, is removed and nothing is signalled or killed. A kill does not drain the queue, so events still queued (at most a few seconds' worth) are lost; the clean path loses none.
- `garret autostart on` copies the running exe to `%LOCALAPPDATA%\Programs\garret\garret.exe` (an old copy is renamed to `garret.exe.old` first, because a running exe cannot be overwritten), writes the value `Garret` under `HKCU\Software\Microsoft\Windows\CurrentVersion\Run` through WMI, and starts the recorder once if none answers. It refuses to run from a `go run` build (under the temp folder or a `go-build` folder). `autostart off` deletes the value and leaves the copy, the data and any running recorder; `autostart status` and `garret status` show the value, read from `HKEY_USERS\<SID>`. Registry and process calls go through the `autostart.Sys` interface, so tests never touch the registry.
- Why WMI and not `reg.exe` or `os/exec`: packaged apps such as the Claude desktop app (MSIX) virtualise HKCU and keep the processes they start inside the package container. A Run value written by `reg.exe` from there lands in a private hive that Explorer never reads, and `autostart status` read the same private hive, so it said "on" while nothing started at boot. `internal/wmi` builds PowerShell scripts for WMI (`StdRegProv` for the registry, `Win32_Process.Create` for starting a process), which run in the WMI service outside the container and so touch the real hive and start a process outside the package. `background.Start` uses `Win32_Process.Create` only when `GetCurrentPackageFullName` says the caller is packaged. It starts `serve --background` that way, and that process, no longer packaged, starts the recorder by the normal route with its output in `garret.log`. Values are passed as PowerShell single-quoted strings with single quotes doubled.
- The dashboard header shows a dot, green while `/api/status` answers (checked every 10 seconds) and grey otherwise, and "last event N min ago".

## Tray icon (`internal/tray`)

- Only the background recorder shows it: `serve --background` starts `serve --tray`. A plain `garret serve` in a console has no icon. `--tray` starts the icon once the port is taken, so a second recorder that loses the race never flashes one.
- It runs on its own goroutine, locked to one OS thread, with a hidden top-level window of class `GarretTray` (not a message-only window, so it receives the `TaskbarCreated` broadcast and re-adds the icon when Explorer restarts). The icon is added with `Shell_NotifyIconW` and uses `NOTIFYICON_VERSION_4`. It is built from `garret.ico`, embedded in the binary: the file's directory is parsed in Go and the picture closest to the small-icon size of the display (exact, else the next larger) goes to `CreateIconFromResourceEx`. If that fails the stock application icon is used.
- It makes no network calls. Every 30 seconds it reads `Store.Totals().LastEvent` (the source of "last event N min ago" on the page) and `Server.Dropped()` in process and updates the tooltip, for example `Garret: recording, last event 3 min ago`, with `, N dropped` added when events were dropped. If reading fails it logs and keeps the old text.
- A click or right click opens the menu: Open Garret (opens the page with `ShellExecuteW`; a double click does too), Start with Windows (checked from the Run value, read when the menu opens; it calls `autostart.On` or `Off`, and because the recorder is this process `On` never starts a second one, and from the installed copy it only sets the Run value), and Quit Garret.
- Quit Garret, and the `WM_CLOSE` that `garret stop` posts, call the same function as Ctrl+C: they cancel the serve context, so `Run` shuts the HTTP server down and drains the queue before the process exits. The icon is removed first (`NIM_DELETE`), and the process waits up to 2 seconds for that so no ghost icon stays behind.
- The tray is fail-open. A failed icon load, `Shell_NotifyIcon` call or panic in the window procedure is logged and the recorder keeps recording.
- `powershell.exe` (autostart) runs with `CREATE_NO_WINDOW`, because the recorder has no console and a console child would otherwise flash a window when the menu opens.

## Exe icon and version block (`cmd/winres`)

- `garret.exe` carries an icon and a version block (publisher "José Maria Martins", product "Garret"), so Explorer and Task Manager show the logo and a Publisher. They live in `cmd/garret/rsrc_windows_amd64.syso`, a COFF object that the Go linker links on its own. The file name limits it to windows/amd64, and it is committed, so a plain `go build ./cmd/garret` needs no extra tool.
- `go run ./cmd/winres` writes it, from stdlib only. The icon is every frame of `internal/tray/garret.ico` plus the 256 px PNG `assets/logo/garret-256.png`. The version is the `version` constant in `cmd/winres/main.go`.
- After a logo change, run `python -I assets/logo/make.py` and then `go run ./cmd/winres`, and commit the `.syso`. After a version bump, edit the constant and run `go run ./cmd/winres`. `go test ./cmd/winres` fails when the committed `.syso` no longer matches.

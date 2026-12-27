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
| `internal/store` | SQLite schema, raw insert, derived insert, telemetry insert, queries, rebuild, migration |
| `internal/telemetry` | reads an OTLP JSON logs body, drops identity and content, returns sanitised records |
| `internal/adapter` | `Event`, the `Adapter` interface, registry, `Derive` |
| `internal/adapter/claudecode` | normalise, install, uninstall, status |
| `internal/server` | HTTP handlers, writer goroutine, embedded dashboard files |
| `internal/loopback` | the only code allowed to open an outbound connection (used by `garret status`) |
| `internal/summary` | the day summary for `garret today`; `garret rewind` and `/api/data` use it too |
| `internal/record` | builds the reply of `/api/app`: chats, subagent runs, messages, steps, model requests, tools, changed files |
| `internal/look` | the rules behind Worth a look and the shell command reader they use; plain functions of the steps |
| `internal/toolbox` | reads skill folders and agent files, finds the warning signs, reads Claude's notes file |
| `internal/watch` | file watcher: session roots, ignore list, merging, Windows `ReadDirectoryChanges` |
| `internal/inventory` | what is installed at session start (MCP servers, skills, plugins, hook events) |
| `internal/cowork` | Cowork sessions: polls the desktop app's session file, writes rows, hands the folders to the file watcher |
| `internal/background` | log file, PID file, `garret stop`, detached start |
| `internal/autostart` | the Run-key value and the copy of the exe, behind an interface for tests |
| `internal/wmi` | PowerShell scripts for WMI registry and process calls |
| `internal/tray` | the Windows tray icon: window, menu, tooltip, icon loading from the embedded `.ico` |

A test walks the Go files and fails if any file outside `internal/loopback` uses `http.Client`, `http.Get`, `http.Post`, `http.NewRequest`, `http.DefaultClient`, `net.Dial` or `net.DialTimeout`.

## Recorder rules

- Listens on `127.0.0.1:47600` only. Refuses any request whose remote address is not loopback, and any request whose `Host` header is not `127.0.0.1:47600` or `localhost:47600` (stops a web page reaching the dashboard through DNS rebinding). Non-GET requests under `/api/` get 405; the one write from the page, `POST /looks/{id}`, is outside `/api/`. A request with an `Origin` header other than the recorder's own address gets 403, so a web page open in the browser cannot post forged events.
- Default log output contains no payload content.
- On Ctrl+C: stop accepting, drain the channel, close the database.

## Data

Data folder: `%LOCALAPPDATA%\garret\` on Windows, `~/Library/Application Support/garret/` on macOS, `$XDG_DATA_HOME/garret/` (fallback `~/.local/share/garret/`) on Linux. `GARRET_DATA_DIR` overrides it. The folder is created with mode 0700 and the database with 0600. On Windows these Unix modes are advisory only; Garret relies on the default per-user ACL of the profile folder and does not set ACLs itself. SQLite runs in WAL mode.

- `events_raw`: `id`, `received_at` (UTC, RFC 3339 with milliseconds), `agent` (an adapter name, or `fs`, `inventory` or `cowork`), `payload` (JSON text exactly as received, or as Garret wrote it for `fs`, `inventory` and `cowork`).
- `events` (rebuildable with `garret rebuild`): `id`, `raw_id`, `ts`, `agent`, `session_id`, `cwd`, `phase`, `kind`, `tool_name`, `target`, `domain`, `ok`, `bytes_in`, `bytes_out`, `duration_ms`, `tool_use_id`, `prompt_id`, `mode` (permission mode), `agent_id` and `agent_type` (the subagent that acted), `spawned_id` (the subagent an `Agent` call started), `mcp_name`, `mcp_source`, `partial` (1 for a `Read` that started at an offset). Indexes on `ts` and `session_id`.
- `looks`: `id` (a find's id), `at`. The finds the user marked as fine. It is not derived from anything. A find's id is `<rule>:<step key>`; the red signs of a skill or agent are marked as `sign:<fingerprint>`.
- `toolbox`: one row per skill or agent, keyed by `kind`, `scope` (`user`, `project` or `synced`), `place` (the project folder, lower case) and `path`. It keeps `project`, `name`, `descr` (the header's description, 300 characters at most), `only_you`, `model`, `effort`, `tools`, `files`, `scripts`, `newest`, `fingerprint` (SHA-256 of the paths and contents), `stamp` (of sizes and dates, to skip unchanged items), `partly`, `removed`, `signs` (kind, level, file and line), `first`, `changed` and `checked`. The text of a skill or agent is not stored. Removed items stay, marked.

`/api/app` pairs the rows of one tool call by `tool_use_id`. The day summary still pairs a `before` row with its `after` or `failed` row by session, kind, tool name and target, in time order, so two identical calls running at the same time are counted correctly but not necessarily matched row for row.

### Migration

`Open` adds missing columns and tables, which is cheap and safe to repeat. A new database gets `PRAGMA user_version = 2` at once. An older one is migrated by the recorder, at the start of the writer goroutine and before its first write: `events` is derived again from `events_raw` and `api_requests.agent_id` is filled from `telemetry.attrs`, all in one transaction that also sets `user_version` to 2. Hooks are answered meanwhile and wait in the queue. If it fails or the process stops halfway, the old table stays whole, the failure is logged, recording goes on and the next start tries again. `garret rebuild` runs the same code.

### Telemetry tables

- `telemetry`: `id`, `received_at`, `ts` (`event.timestamp`, else `timeUnixNano`, else `received_at`), `name` (short form, for example `api_request`), `session_id`, `service` (`claude-code`, or `claude-code-desktop`), `attrs` (JSON object of the kept record attributes, plus the kept resource attributes under `resource`). Index on `received_at`.
- `api_requests`: `id`, `agent_id` (the subagent run, empty for the main loop), `telemetry_id`, `ts`, `session_id`, `service`, `model`, `cost_usd`, `input_tokens` (Claude Code leaves cache tokens out of it), `output_tokens`, `cache_read_tokens`, `cache_creation_tokens`, `duration_ms`, `query_source`, `speed`, `effort`, `agent_name`, `prompt_id`, `request_id`. Indexes on `ts` and `session_id`, and a unique index on `request_id` where it is not empty. If `cost_usd` is missing, `cost_usd_micros` divided by a million is used.

Both are created with `CREATE ... IF NOT EXISTS`, so an existing database gains them when it is opened. `Totals.LastTelemetry` (in `/api/status` and `garret status`) is the newest `telemetry.received_at`.

## Storage and pruning

Nothing is deleted today. The database grows with use (about 7 MB after 16 hours of heavy use, most of it the tool output kept inside `events_raw`). Two read-only tools show where it stands:

- `garret status` ends with a `data:` line: size on disk, split into the database file, the write-ahead log (`garret.db-wal`, not `garret.log`) and its small index (`garret.db-shm`), then the date of the oldest raw row ("full payloads since", every raw row is still a full payload) and of the oldest event.
- `garret prune --dry-run [--full-days N] [--keep-days N]` (defaults 30 and 365) prints what pruning would do as of now: how many raw rows and how many bytes slimming would remove, which telemetry would go, what is older than the keep window (raw rows, events, telemetry, model requests, and the days that would get a summary row), the total freed, and the database size before and after. `garret prune` without `--dry-run` changes nothing and exits with code 2.

Both open the database read-only (`store.OpenReadOnly`), so they are safe while the recorder runs. When there is no write-ahead log the file is opened as immutable, so that no empty `-wal` or `-shm` file is created. The calculation is `Store.PrunePlan(now, fullDays, keepDays)`, a pure read. Sizes are content bytes (text lengths plus 8 per number), an estimate: the file itself only shrinks after a vacuum.

The tiers it reports are a plan, not behaviour yet: full payloads for a time, then raw rows slimmed (tool output and big inputs of Write and Edit replaced by their length and a hash) with telemetry removed, then one summary row per day in place of old rows. Rows of `fs`, `cowork` and `inventory` are never slimmed, and an inventory row that a `same_as` link points to is never slimmed or deleted. The dry run already follows those rules.

## Dashboard and summary

`GET /` serves the embedded page (plain HTML, CSS, JS; no build step). Every page with a period picker shares one period, which lives in the page (`web/charts.js`); changing it asks the recorder for nothing. The endpoints are registered in `internal/server`:

- `GET /api/app?days=N` (1 to 400, default 90) returns everything the pages show, built by `internal/record`. Times are epoch milliseconds and lists are never null. A bad `days` gets 400. A `UserPromptSubmit` is stored as kind `prompt`, with any `<system-reminder>` block removed, when the user typed it, and as `app_message` (target: the tag) when the app sent it; each message in `asks` says who sent it in `by`, and its `text` is empty unless that is `you`. Each message the user typed is one ask, also when typed during a running turn, whose prompt id it shares; a step or request belongs to the latest of the user's asks with its prompt id that is not after it. Each find in `found` lists in `hits`, step by step, the shell commands that matched.
- `POST /looks/{id}?fine=1` marks a find as fine, `?fine=0` puts it back; it answers 204. It needs an `Origin` header equal to the page's own address (else 403), a known rule name and an id of at most 200 characters, or `sign:` and a 64 digit fingerprint (else 400).
- `GET /api/toolbox` returns what the looks stored; it never reads the files itself. `items` is one entry per skill or agent (`k`, `name`, `scope`, `project`, `desc`, `only_you`, `model`, `effort`, `tools`, `files`, `scripts`, `first`, `changed`, `checked`, `partly`, `removed`, `fingerprint`, `signs`). `notes` is the notes file as Garret takes it (`checked`, `items`). `file` is the path of that file, so the page can ask Claude to write it. `twins` lists the groups of HTTP and SSE servers in the newest inventory that share a host, by the names their calls carry; the host is not sent, and servers on this computer are left out. Lists are never null, except `tools` when a header names none.
- `GET /api/data` returns the sources (hooks, telemetry, watcher, Cowork, last event), database size and pruning preview, counts and the inventory. The inventory exposes only MCP server name, type and scope, skills, plugins and hook events, never commands, hosts, arguments, headers or environment.
- `GET /api/raw/{id}` returns one raw payload, `GET /api/status` the counts used by `garret status`, `GET /api/rewind` the weekly recap.

`GET /api/live` is a server-sent event stream for the Now view. The writer goroutine publishes each derived event as `event: row` (the `store.Row` as JSON) after the insert, and `event: usage` after telemetry stored model requests. The hub fans out with a non-blocking send to a buffer of 64 per stream, so a slow or stalled browser drops messages and never delays the writer or a hook reply; the page then fetches `/api/app` again. At most 16 streams are open at once (the 17th gets 503). The handler clears the read and write deadlines that the 10 second server timeouts would otherwise apply, sends a `: ping` comment every 20 seconds, and `Shutdown` closes every stream so stopping Garret never waits for an open tab. Every response carries a `Content-Security-Policy` that allows only the recorder's own scripts and styles, `X-Content-Type-Options: nosniff` and `Referrer-Policy: no-referrer`. The recorder registers `.js` and `.css` content types itself, because the Windows registry can map `.js` to `text/plain`.

Headline counts of `garret today`: sessions are distinct session ids; sites are distinct domains fetched; files written are distinct file paths; commands are shell calls; MCP calls are MCP tool calls. A tool call is counted once, not once per phase.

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

`/api/app` (`changed`) leaves out files in the Claude app's own data folder (`AppData/Local/Claude-Data`) and the temporary files of `sed` (`sed` and 6 letters or digits), and counts a rename as its new path. The summary list "Files changed by commands" holds `file_change` rows that have no claude-code `file_write` of the same path within 5 seconds (either side), counted per target. Path comparison ignores case on Windows. Matched changes are also left out of the session timeline, since the agent's own write is already there. The count is `files_changed`.

## Inventory (`internal/inventory`)

When the writer stores a claude-code `SessionStart` it reads what the agent has installed (names only; see `docs/agents/claude-code.md` for exactly what is and is not read) and stores a raw row with agent `inventory`. If the result equals the latest full inventory for the same `cwd` (ignoring the session id), a small row `{"session_id","cwd","same_as":<raw id>}` is stored instead, so each session still links to an inventory. Derived: one event of kind `inventory`, target like `3 MCP, 5 skills, 2 plugins`. `/api/app` lists every server and skill of every inventory in `tools`. The reading runs in the writer goroutine; a missing or unreadable file is skipped. `events_raw` has an extra index on `(agent, id)` for the lookup of the latest inventory.

## Skills and agents (`internal/toolbox`)

The writer goroutine reads skill folders and agent files after a claude-code `SessionStart` (the user's and the session's project) and once shortly after the recorder starts (the user's and the projects already known). Events go first. An item is read again only when its files' sizes or dates changed. The checks and limits are in `docs/agents/claude-code.md`.

### The notes file

`toolbox-notes.json`, next to the database. Claude writes it when you ask for a check; Garret only reads it. A missing, broken or larger than 1 MB file is the same as none. At most 2,000 notes are taken, long texts are cut, unknown fields are ignored and a link must be `https`.

```json
{"version": 1, "checked": "2026-12-26",
 "items": [{"k": "skill, agent or mcp", "name": "", "label": "", "what": "one plain sentence",
   "status": "same, newer, retired or unknown", "theirs": "2026-10-28", "url": "https://...", "note": ""}]}
```

`label` is a readable name for a connector that only has an id.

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
- **Output.** `garret status` prints `cowork: N sessions seen, last <time>`, `cowork: no sessions seen` (the file exists, nothing recorded) or `cowork: none (session file not found)`. `Totals` has `cowork_sessions` and `last_cowork` for it. `garret today` lists the sessions seen that day with their folders and the number of file changes recorded under each; the block is left out when there are none.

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

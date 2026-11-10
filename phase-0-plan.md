# Agent recorder: Phase 0 build plan

This file is the brief for Claude Code. Read it fully before writing code. Work one milestone at a time and stop after each for review.

`agentlog` is a placeholder name. Keep it in one constant so it can be renamed in one place.

## What we are building

A program that runs on my own computer and records what my AI coding agents do: which sites they fetch and search, which files they read and write, which commands they run, which MCP tools they call. A local page shows "where did my agent go today, and what did it do".

Phase 0 is about curiosity, not security. It only watches. It never blocks, changes or delays what the agent does.

## Decisions already made (do not reopen)

- **Language: Go.** One codebase, builds for Windows, macOS and Linux.
- **First platform: Windows 11, x64.** That is my machine. It must also build on macOS and Linux, but test on Windows first.
- **First agent: Claude Code.** Codex CLI and OpenCode come in milestone 4. The design must make adding an agent cheap.
- **Local only.** No cloud, no telemetry, no outbound network calls of any kind.
- **Never touch credentials.** Do not read, store or use any agent's login, token or API key. Do not proxy or intercept traffic to model providers. We only receive what the agent's official hooks send.
- **Fail open.** If the recorder is down, slow or broken, the agent must carry on as if it were not there.
- **SQLite via `modernc.org/sqlite`** (pure Go, no cgo), so the Windows build needs no C compiler.
- **Few dependencies.** This will become a security tool. Prefer the standard library. Every third-party module needs a one-line justification in `docs/dependencies.md`, pinned to an exact version.

## Architecture

```
Claude Code --HTTP hook--> agentlog serve (127.0.0.1) --> SQLite
                                   |
                                   +--> dashboard page + `agentlog today`
```

- `agentlog serve`: one long-running process. Listens on `127.0.0.1:47600` only (never `0.0.0.0`). Receives hook events, answers at once, stores them.
- Hook requests are answered with HTTP 200 and the body `{}` before any slow work. Write to the database through a buffered channel and a single writer goroutine. Target: reply in under 5 ms.
- Storage: one SQLite file in the per-user data folder (`%LOCALAPPDATA%\agentlog\` on Windows, `~/Library/Application Support/agentlog/` on macOS, `$XDG_DATA_HOME/agentlog/` on Linux). WAL mode.
- Dashboard: static HTML, CSS and JS embedded in the binary with `embed`, served by the same process. No frontend build step, no npm.

## Claude Code hooks

Claude Code supports HTTP hooks that POST the event JSON to a URL. Before writing the installer, read the current reference and follow it exactly, because the format changes between versions:

- https://code.claude.com/docs/en/hooks

Known from the docs at the time of writing (verify each):

- Hooks are configured in `~/.claude/settings.json` under `hooks`, by event name.
- An HTTP hook looks like `{ "type": "http", "url": "http://127.0.0.1:47600/hooks/claude-code" }`.
- A failed or unreachable HTTP hook is non-blocking by default. Do not set `onFailure: "block"`.
- Every event carries `session_id`, `transcript_path`, `cwd`, `permission_mode`, `hook_event_name`. Tool events add `tool_name`, `tool_input`, `tool_use_id`.
- The field holding a tool's result on `PostToolUse` was not confirmed. Log one real payload and check.

Events to subscribe to: `SessionStart`, `SessionEnd`, `UserPromptSubmit`, `PreToolUse`, `PostToolUse`, `PostToolUseFailure`, `SubagentStart`, `SubagentStop`.

Open question to resolve in milestone 1: I do not know whether my Claude Code runs directly on Windows or inside WSL. Detect it and document what you find. If it runs in WSL, check that `127.0.0.1:47600` on Windows is reachable from inside WSL and document the fix if it is not.

## Data model

Keep the raw event forever and derive everything else from it, so the normaliser can be improved and re-run later.

`events_raw`
- `id` integer primary key
- `received_at` UTC timestamp, millisecond precision
- `agent` text (`claude-code`, later `codex`, `opencode`)
- `payload` the full JSON exactly as received

`events` (derived, can be rebuilt from `events_raw`)
- `id`, `raw_id`, `ts`, `agent`, `session_id`, `cwd`
- `phase`: `before` | `after` | `failed` | `none`
- `kind`: `session_start` | `session_end` | `prompt` | `web_fetch` | `web_search` | `file_read` | `file_write` | `shell` | `mcp_call` | `subagent` | `other`
- `tool_name` as the agent reported it
- `target`: the one thing a person would want to see. A domain plus path for `web_fetch`, the query for `web_search`, the file path for file events, the command line for `shell`, `server/tool` for `mcp_call`
- `domain`: for web events only, the host
- `ok`: success or failure, when known
- `bytes_in`, `bytes_out`: sizes of input and result, when known

The agent-specific mapping lives in one file per agent behind this interface, so milestone 4 only adds files:

```go
type Adapter interface {
    Name() string
    Normalize(raw []byte) ([]Event, error)
    Install(opts InstallOpts) error   // add our hook to the agent's config
    Uninstall(opts InstallOpts) error
    Status() (InstallStatus, error)
}
```

## Command line

- `agentlog serve` runs the recorder and dashboard.
- `agentlog install claude-code` adds the hooks. It must back up the settings file first, merge with existing hooks without removing or reordering any, be safe to run twice, and print exactly what it changed.
- `agentlog uninstall claude-code` removes only what we added.
- `agentlog status` shows whether the recorder is running, which agents are hooked, the event count and the time of the last event.
- `agentlog today` prints a text summary of today: sessions, top domains, files written, commands run, MCP tools called.
- `agentlog rebuild` re-derives `events` from `events_raw`.

## Dashboard (one page for now)

"Today" view, newest first:

- Headline counts: sessions, sites, files written, commands, MCP calls.
- A timeline grouped by session: time, kind, target. Clicking a row shows the raw JSON.
- Three lists: domains visited (with count), files written, MCP servers and tools used.
- A date picker to look at earlier days.

Plain and readable. No charts yet.

## Safety rules for the recorder itself

The database will contain prompts, file contents and possibly secrets. Treat it as sensitive.

- Bind to loopback only. Reject requests whose remote address is not loopback.
- Create the data folder and database readable by the current user only.
- Never print payload contents to the console at default log level.
- Cap stored payload size (for example 1 MB per event; truncate and mark as truncated).
- No outbound network calls. Add a test that fails if the binary imports an HTTP client outside the test files.

## Milestones

Stop after each one and show me what works.

1. **Receive and store.** `serve`, raw storage, `install`/`uninstall`/`status` for Claude Code. Done when I run Claude Code normally and see rows appear in `events_raw`, and Claude Code behaves the same with the recorder stopped.
2. **Normalise.** The `events` table and the Claude Code adapter. Done when a session that fetches a page, reads a file, edits a file, runs a command and calls an MCP tool produces the right `kind` and `target` for each. Use captured real payloads as test fixtures in `testdata/`.
3. **See it.** `today` and the dashboard page. Done when I can answer "which sites did my agent visit yesterday" in under ten seconds.
4. **More agents.** Codex CLI and OpenCode. Codex has no HTTP hooks, so add `agentlog hook codex`: a tiny command that reads the event from stdin, forwards it to the recorder with a short timeout, and always exits 0. OpenCode needs a small JS plugin that does the same. Evaluate `github.com/speakeasy-api/agenthooks` (MIT) for install logic and payload parsing: read its code, check it on Windows, and recommend "depend on it", "copy the parts we need" or "write our own", with reasons. Do not add it without my approval.
5. **Live with it.** Start automatically at login on Windows, a single downloadable `.exe`, and the docs below complete. Phase 0 is finished when a full week of my own agents' activity is recorded and summarised.

## Documentation (as important as the code)

I want everything documented as we go. Update docs in the same change as the code.

- `README.md`: what it is, a screenshot, install in three commands, how to remove it completely.
- `docs/architecture.md`: the diagram above, kept current.
- `docs/agents/<agent>.md`: one page per agent: how its hooks work, exact config we write, which events we get, what we cannot see, quirks on Windows, macOS and Linux.
- `docs/compatibility.md`: one table, agents down the side, columns for each event kind and each operating system, marked supported / partial / not available. This is meant to be useful to other people on its own.
- `docs/dependencies.md`: every third-party module and why.
- `docs/journal/YYYY-MM-DD.md`: a short dated note after each milestone: what was built, what surprised us, what is next. I will publish these.

## Not in Phase 0

Do not build these yet, but do not make them harder:

- Detection of secrets, personal data or prompt-injection text (Phase 2).
- Rules that ask or deny (Phase 3). Our hook replies must stay `{}`.
- An operating-system sensor for processes and network (Phase 5; a separate program, possibly in Rust or Swift, sending events to the same recorder).
- The Claude desktop app's agent mode (Cowork). It has no hooks we can rely on. Its activity export uses OpenTelemetry and is set up by an organisation admin on Team and Enterprise plans. Leave an `otel` adapter as a documented idea only.
- Accounts, sync, cloud, mobile.

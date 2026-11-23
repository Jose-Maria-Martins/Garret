# Garret

Garret records what my AI coding agents do on my own computer: the sites they fetch and search, the files they read and write, the commands they run, the MCP tools they call, and which MCP servers, skills and plugins each session had installed. A local page then answers one question: where did my agent go today, and what did it do? Cowork runs in the cloud and sends no hooks, so for it Garret only records which folders on this computer each session is connected to and the files written there (see Cowork below).

I started it out of curiosity. I give agents a lot of room on my machine and had no simple way to look back at a day of their work.

## Status

Early. It targets Claude Code on Windows 11, which is what I use. Until 22 Nov 2026 I ran it only with sample events built from the Claude Code hooks reference; the first week with live sessions starts then. The code also compiles for macOS and Linux, but I have not tested it there, and the file watcher is Windows only for now. Codex CLI and OpenCode come later.

For now Garret only watches. It never blocks or changes what the agent does. Rules that ask or deny come later and will be opt-in (see [docs/roadmap.md](docs/roadmap.md)).

## How it works

Claude Code has hooks: it can send a small JSON message to a local address each time it receives a prompt or uses a tool. (Session start is the exception. Claude Code only allows a command there, so that one goes through `curl`.) Garret listens on `127.0.0.1:47600`, answers `{}` at once and saves the message to a SQLite file afterwards.

```
Claude Code --hook--> garret serve (127.0.0.1:47600) --> SQLite --> local page
```

Three rules shaped the design:

- The agent must not get slower. Garret replies before it touches the database. On my machine a hook call took a median of 2.7 ms over 100 requests, and about 2 ms to fail when Garret is stopped.
- If Garret is stopped or broken, Claude Code carries on as if it were not installed.
- Nothing leaves the computer. Garret makes no outbound network calls, has no telemetry of its own and never reads the agent's login or API keys.

## Install

You need Go 1.27 or newer. From the repo folder:

```
go build -o garret.exe ./cmd/garret
garret.exe install claude-code
garret.exe autostart on
```

`install claude-code` adds Garret's hooks to `~/.claude/settings.json`. It makes a backup copy first, leaves your other hooks where they are and prints what it changed.

`autostart on` copies `garret.exe` to `%LOCALAPPDATA%\Programs\garret\`, adds one value named `Garret` to your user's Run key so it starts with Windows without a window, and starts it now. If you would rather start it by hand, skip that line and run `garret.exe serve`.

The background recorder shows a tray icon with Open Garret, Start with Windows and Quit Garret. Windows puts new tray icons in the ^ overflow, so drag it onto the taskbar once to keep it in view.

Then use Claude Code as usual and open http://127.0.0.1:47600/. The dot in the page header is green while the recorder is running.

There is no signed release yet. Windows Smart App Control blocks unsigned `.exe` files built on your own machine; if it is on, `go run ./cmd/garret <command>` works for everything except autostart.

## Commands

| Command | What it does |
| --- | --- |
| `garret serve` | Runs the recorder and the local page |
| `garret serve --background` | Starts the recorder without a window and returns (Windows) |
| `garret stop` | Stops a recorder started in the background cleanly, so queued events are saved; it only kills the process as a fallback |
| `garret autostart on`, `off`, `status` | Starts Garret with Windows, stops doing that, or says which it is |
| `garret install claude-code` | Adds the hooks to Claude Code's settings |
| `garret install claude-code --telemetry` | Also turns on Claude Code's usage events, so Garret shows tokens and cost (see Tokens and cost) |
| `garret uninstall claude-code` | Removes only the hooks and telemetry settings Garret added |
| `garret status` | Shows if the recorder is running, if the hooks, usage telemetry and autostart are on, the event count, when the last usage event arrived, and how much disk the data uses |
| `garret today` | Prints a text summary of the day: sessions, sites, files written, files changed by commands, commands, MCP tools, and cost and tokens per model when usage was reported |
| `garret rebuild` | Derives the readable events again from the raw ones |
| `garret prune --dry-run` | Shows what pruning old data would free, without changing anything (`--full-days N`, default 30, and `--keep-days N`, default 365) |

## Tokens and cost

Claude Code can export a usage event for each model request. To have it send them to Garret:

```
garret.exe install claude-code --telemetry
```

This adds six keys to the `env` block of `~/.claude/settings.json` (same backup and merge rules as the hooks). If one of those keys already has a different value, for example because you run your own collector, Garret changes nothing there, says which key it is and leaves usage off. A Claude Code session started afterwards picks it up; running sessions do not. `uninstall claude-code` removes only the keys that still hold Garret's values.

Claude Code posts the events as JSON to `http://127.0.0.1:47600/v1/logs`, in batches every few seconds. Per request Garret keeps the model, cost, the input, output, cache read and cache write token counts, the duration and the request id. It also keeps the names of the other events (prompt, tool result and so on) and their non-identifying attributes. Before anything is written to disk it drops the email, the account and organisation ids, the user id, the host name and any content (prompts, responses, tool input). The raw export is never stored. If the same request arrives twice, it is counted once.

`garret today` and the page then show the day's cost in US$, the number of requests, the tokens and a per-model breakdown, and the same per session. The cost is the figure Claude Code reports. On a subscription plan it is an estimate, not a bill.

This covers Claude Code in the CLI and the Code tab of the desktop app. It does not cover Cowork. Only JSON is accepted; if Claude Code is set to protobuf, Garret answers 415 and counts the refusal.

## Cowork

Since 6 Oct 2026 Cowork (the agent tab of the Claude desktop app) runs in Anthropic's cloud, and hooks never fire for it. The desktop app keeps one local file, `remote-session-spaces.json`, that lists each Cowork session and the folders on this computer it is connected to. Garret checks it every 30 seconds and records each new session with its folders. Cowork reads and writes those folders through the desktop app, so for a session that starts while Garret is running, the file watcher lists the files written there under that session. `garret status` and `garret today` show the sessions seen. That is all there is: no prompts, tool calls, reads or token counts, and no way to tell a resumed old session. Edits you make in a connected folder while it is watched are listed as Cowork's too. Details in [docs/architecture.md](docs/architecture.md).

## What it cannot see

Garret sees what the agent's own tools report. When a command has a web address in it, as in `curl https://example.com/file`, Garret records that site too. A site the command reaches without writing it down stays hidden: a script that downloads something, an address kept in a variable, the registry `npm install` talks to.

Files are covered better. While a session is active in a folder, Garret watches that folder and lists files that changed without one of the agent's own edits, such as the output of a script or a `git checkout`. It skips `.git`, `node_modules` and other build or cache folders, and it never watches your home folder or a whole drive. It cannot tell who made a change, so if you edit files in the same folder while the agent works, your edits are listed too. It also does not see the traffic between the agent and the model provider, on purpose.

## Your data

The database holds your prompts, file paths, commands and sometimes file contents, so treat it as sensitive. Usage events add model names, token counts and costs, but no email or account. For installed MCP servers it keeps names, the command name or the host only, never arguments, environment values or headers. It lives in `%LOCALAPPDATA%\garret\` on Windows, `~/Library/Application Support/garret/` on macOS and `~/.local/share/garret/` on Linux. The page is served on loopback only.

## Remove it completely

```
garret.exe uninstall claude-code
garret.exe autostart off
garret.exe stop
```

Then delete the data folder above, `%LOCALAPPDATA%\Programs\garret\` and the repo folder. The backup copies of your settings sit next to `settings.json` with `garret-backup` in the name; delete those too if you do not want them.

## More

- [docs/architecture.md](docs/architecture.md)
- [docs/agents/claude-code.md](docs/agents/claude-code.md): the exact hook config and which events arrive
- [docs/compatibility.md](docs/compatibility.md): what is supported per agent and operating system
- [docs/journal/](docs/journal/): dated notes on what was built and what surprised me
- [docs/roadmap.md](docs/roadmap.md)

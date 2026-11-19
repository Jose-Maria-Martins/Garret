# Garret

Garret records what my AI coding agents do on my own computer: the sites they fetch and search, the files they read and write, the commands they run and the MCP tools they call. A local page then answers one question: where did my agent go today, and what did it do?

I started it out of curiosity. I give agents a lot of room on my machine and had no simple way to look back at a day of their work.

## Status

Early. It targets Claude Code on Windows 11, which is what I use. So far I have run it with sample events built from the Claude Code hooks reference; the first week with live sessions comes next. The code also compiles for macOS and Linux, but I have not tested it there. Codex CLI and OpenCode are next.

For now Garret only watches. It never blocks or changes what the agent does. Rules that ask or deny come later and will be opt-in (see [docs/roadmap.md](docs/roadmap.md)).

## How it works

Claude Code has hooks: it can send a small JSON message to a local address each time it receives a prompt or uses a tool. (Session start is the exception. Claude Code only allows a command there, so that one goes through `curl`.) Garret listens on `127.0.0.1:47600`, answers `{}` at once and saves the message to a SQLite file afterwards.

```
Claude Code --hook--> garret serve (127.0.0.1:47600) --> SQLite --> local page
```

Three rules shaped the design:

- The agent must not get slower. Garret replies before it touches the database. On my machine a hook call took a median of 2.7 ms over 100 requests, and about 2 ms to fail when Garret is stopped.
- If Garret is stopped or broken, Claude Code carries on as if it were not installed.
- Nothing leaves the computer. Garret makes no outbound network calls, has no telemetry and never reads the agent's login or API keys.

## Install

You need Go 1.27 or newer. From the repo folder:

```
go run ./cmd/garret install claude-code
go run ./cmd/garret serve
```

I run it with `go run` because Smart App Control on my Windows blocks unsigned `.exe` files built locally. If your machine allows them, `go build -o garret.exe ./cmd/garret` gives you a single binary with the same commands. A signed release is on the roadmap.

`install claude-code` adds Garret's hooks to `~/.claude/settings.json`. It makes a backup copy first, leaves your other hooks where they are and prints what it changed. Then use Claude Code as usual and open http://127.0.0.1:47600/.

## Commands

| Command | What it does |
| --- | --- |
| `garret serve` | Runs the recorder and the local page |
| `garret install claude-code` | Adds the hooks to Claude Code's settings |
| `garret uninstall claude-code` | Removes only the hooks Garret added |
| `garret status` | Shows if the recorder is running, if the hooks are installed, and the event count |
| `garret today` | Prints a text summary of the day: sessions, sites, files written, commands, MCP tools |
| `garret rebuild` | Derives the readable events again from the raw ones |

## What it cannot see

Garret sees what the agent's own tools report. When a command has a web address in it, as in `curl https://example.com/file`, Garret records that site too. What the command does without writing it down stays hidden: a script that downloads a file or writes somewhere else, an address kept in a variable, the registry `npm install` talks to. For those, Garret has the command and nothing after it. It also does not see the traffic between the agent and the model provider, on purpose.

## Your data

The database holds your prompts, file paths, commands and sometimes file contents, so treat it as sensitive. It lives in `%LOCALAPPDATA%\garret\` on Windows, `~/Library/Application Support/garret/` on macOS and `~/.local/share/garret/` on Linux. The page is served on loopback only.

## Remove it completely

```
go run ./cmd/garret uninstall claude-code
```

Then stop `garret serve`, delete the data folder above and delete the repo folder. The backup copies of your settings sit next to `settings.json` with `garret-backup` in the name; delete those too if you do not want them.

## More

- [docs/architecture.md](docs/architecture.md)
- [docs/agents/claude-code.md](docs/agents/claude-code.md): the exact hook config and which events arrive
- [docs/compatibility.md](docs/compatibility.md): what is supported per agent and operating system
- [docs/journal/](docs/journal/): dated notes on what was built and what surprised me
- [docs/roadmap.md](docs/roadmap.md)

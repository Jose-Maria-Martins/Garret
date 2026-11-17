# Agent firewall: roadmap (updated 17 Nov 2026)

Goal: local-first endpoint security for AI agents. Start by recording what my own agents do (curiosity first), then flag exposure, then enforce, then go below the agent (process and network). Second stage of my security article.

Design rule: zero impact on the user by default. Observe-only, fail-open, heavy work off the hot path. Blocking is opt-in, per rule, and every rule runs in dry-run first.

## Decisions (10 Nov 2026)
- Language: Go for the recorder and dashboard. One codebase for Windows, macOS and Linux. Later OS sensors are separate programs (Rust on Windows/Linux, Swift on macOS) that send events to the same recorder.
- First platform: Windows 11 x64 (my machine). First agent: Claude Code.
- Aim: compatible with every harness, and document everything, including a public per-agent compatibility table.
- Hooks library: evaluate speakeasy-api/agenthooks (Go, MIT, young) in Phase 0 milestone 4. Not a dependency until reviewed. The Rust crate agent-harness-adapter-core was rejected (4 commits, not an event library).
- Smart App Control on my PC blocks unsigned locally built `.exe` files, so for now Garret runs with `go run`. A downloadable `.exe` (Phase 0 milestone 5) needs code signing; cost and provider still to check.
- Name: Garret. Still open: licence (leaning MIT, public from first commit), where the journal is published.

## Capturing all of Claude (researched 17 Nov 2026)
- Claude Code, CLI and the Desktop Code tab: hooks in `~/.claude/settings.json`. Built.
- Cowork: plugin hooks run in Cowork on the device. Next: a Garret plugin for Claude Desktop.
- Chat in Desktop: the docs disagree on whether plugin hooks run there. Test with the plugin.
- Token use and cost: Claude Code exports OpenTelemetry to an endpoint I choose. Garret gets an OTLP receiver.
- Cowork OpenTelemetry needs a Team or Enterprise admin, so it is a fallback only.
- claude.ai on the web and mobile have no local hook. Not covered.

## Phase 0: Record (Claude Code first, then Codex CLI and OpenCode)
- HTTP hook to a local Go recorder on 127.0.0.1, SQLite storage. Replies `{}` immediately and queues the event. If it is down, Claude Code carries on.
- Captured: sites fetched and searched, MCP calls, files read/written by the agent's own tools, shell commands, prompts and sessions.
- Raw events kept forever; a normalised table is derived from them.
- Done when: a week of my own agents' activity is recorded and summarised.

## Phase 1: Today view
- Local dashboard: per-session timeline, domains, files touched, MCP calls, commands.
- File watcher on project folders to catch files written by scripts, which hooks miss.
- Inventory at session start: installed MCP servers, skills, plugins, settings.
- Public landing page built around a real, redacted day of my own agents.

## Phase 1b: Me next to my agents (added 10 Nov 2026)
- Record my own activity on the same PC (sites I visit, files I edit, commands I run by hand) and show it beside the agents' activity for the same day.
- Needs its own sensors (browser history, shell history, file watcher), separate from agent hooks. Same recorder, a new `actor` value (`me` or the agent).
- Open: which sources, and how to keep my own data as private as the agents' data.

## Phase 1c: Recap (added 13 Nov 2026)
- A weekly recap first (the cadence people come back for), then month and year. A recap of a week, a month or a year of my agents' work, in the spirit of the year-end summaries music apps send: sessions, hours, most visited sites, most edited files, most used commands and MCP tools, busiest day, longest session.
- Built from the `events` table that already exists, so it needs no new sensor. `garret recap --week` in the terminal first, then a page.
- A card I can share as an image. Everything on it passes a redaction step first (no file paths, prompts or private domains unless I pick them), because this one is meant to leave the computer by my own hand.
- This is the piece I use to show Garret to other people. With Phase 1b it can also set my numbers beside the agents'.

## Phase 2: Exposure
- Background detection of secrets, personal data and prompt-injection text in tool inputs and outputs. Flag only, with the reason it is risky.
- Track false-positive rate on my own data.

## Phase 3: Policies
- Rules in a file, opt-in. Prefer "ask" over "deny".
- Dry-run mode first: show what each rule would have blocked last week.

## Phase 4: More harnesses
- Adapters for Cursor, Gemini CLI, Copilot CLI, Windsurf and others. Event coverage differs per harness.
- Claude desktop agent mode (Cowork): no reliable hooks; activity export is OpenTelemetry, set by an organisation admin on Team and Enterprise plans. Possible `otel` adapter.

## Phase 4b: Cloud sessions (idea, added 13 Nov 2026)
- Today Garret sees nothing from Claude Code sessions that run in a cloud container: the hooks live in `~/.claude/settings.json` on my PC and post to `127.0.0.1` on my PC.
- Way to cover them and stay local: the repo's own `.claude/settings.json` carries a hook that appends each event to a JSONL file in the session, and `garret import <file>` on my PC loads that file into the local database, marked `origin=cloud`. Nothing is opened to the internet.
- Same limit as on the PC: only what the tools report. A `curl` inside Bash is recorded as a command.

## Phase 5: Below the agent
- Process tree and network per agent session (Windows system components, macOS Endpoint Security / Network Extension, Linux eBPF). Catches curl, package install scripts, child processes, and agents without hooks.
- Supply chain: check MCP servers, skills and packages before the agent installs them.

## Article part 2
- Write after phases 2–3, from real data on my own agents.

## Landscape to watch
- CrowdStrike Falcon Guardian, SentinelOne Prompt AI Agent Security, Palo Alto (Koi), Zenity, Backslash: agent security on endpoints.
- Fiddler AI: enterprise agent observability over OpenTelemetry.
- Cloudflare One: sees MCP traffic at the gateway, no client-side hook sensor. Best fit for a tie-in.
- Speakeasy agenthooks, Checkmarx agenthooks: Go libraries for cross-agent hooks.

# Agent firewall: roadmap (updated 22 Nov 2026)

Goal: local-first endpoint security for AI agents. Start by recording what my own agents do (curiosity first), then give it back as a weekly Agent Rewind, then flag exposure, then enforce, then go below the agent (process and network). Second stage of my security article.

Design rule: zero impact on the user by default. Observe-only, fail-open, heavy work off the hot path. Blocking is opt-in, per rule, and every rule runs in dry-run first.

## Decisions (10 Nov 2026)
- Language: Go for the recorder and dashboard. One codebase for Windows, macOS and Linux. Later OS sensors are separate programs (Rust on Windows/Linux, Swift on macOS) that send events to the same recorder.
- First platform: Windows 11 x64 (my machine). First agent: Claude Code.
- Aim: compatible with every harness, and document everything, including a public per-agent compatibility table.
- Hooks library: evaluate speakeasy-api/agenthooks (Go, MIT, young) in Phase 0 milestone 4. Not a dependency until reviewed. The Rust crate agent-harness-adapter-core was rejected (4 commits, not an event library).
- Smart App Control blocked unsigned locally built `.exe` files, so until 22 Nov Garret ran with `go run`. I turned it off that day; Garret now runs as `garret.exe` and starts with Windows. A downloadable `.exe` for other people still needs code signing; cost and provider still to check.
- Name: Garret. Still open: licence (leaning MIT, public from first commit), where the journal is published.

## Where we are (22 Nov 2026)
- Phase 0 is built (recorder, Claude Code adapter, `garret today`). The week of real data starts 22 Nov, with Garret installed on my PC and starting with Windows.
- Phase 1 is built except the public landing page, which needs that real week first: local page, file watcher (Windows), inventory, autostart and a recording indicator.
- Next pieces: token use, cost and model through OpenTelemetry so the first week has them, a tray icon and logo, Claude Desktop capture (Cowork), then the Agent Rewind.

## Capturing all of Claude (researched 17 Nov 2026)
- Claude Code, CLI and the Desktop Code tab: hooks in `~/.claude/settings.json`. Built.
- Cowork: since 6 Oct 2026 Cowork on Pro and Max runs in Anthropic's cloud, and hooks on my PC never fire for it (checked 23 Nov 2026). Garret reads the app's list of Cowork sessions and their connected folders, and watches those folders for file changes. Full content (prompts, tool calls) only comes from the user's own Cowork export, so an importer is next.
- Chat in Desktop: the docs disagree on whether plugin hooks run there. Test with the plugin.
- Token use and cost: Claude Code exports OpenTelemetry to an endpoint I choose. Garret gets an OTLP receiver.
- Cowork OpenTelemetry needs a Team or Enterprise admin and exports from Anthropic's side to a public endpoint, so it does not fit Garret.
- claude.ai on the web and mobile have no local hook. Not covered.

## Phase 0: Record (Claude Code first, then Codex CLI and OpenCode)
- HTTP hook to a local Go recorder on 127.0.0.1, SQLite storage. Replies `{}` immediately and queues the event. If it is down, Claude Code carries on.
- Captured: sites fetched and searched, MCP calls, files read/written by the agent's own tools, shell commands, prompts and sessions.
- Raw events kept forever; a normalised table is derived from them.
- Done when: a week of my own agents' activity is recorded and summarised.

## Phase 1: Today view
- Local dashboard: per-session timeline, domains, files touched, MCP calls, commands.
- File watcher on project folders to catch files written by scripts and commands, which hooks miss. It watches the folders that sessions report (`cwd`) on its own, so there is nothing to set up. It uses the operating system's change notifications instead of scanning, so it costs almost nothing and never touches the agent. Skips `.git`, `node_modules` and similar. Links a change to the agent session that was active in that folder; exact "which process" comes with Phase 6.
- Inventory at session start: installed MCP servers, skills, plugins, settings.
- Public landing page built around a real, redacted day of my own agents.

## Phase 1b: Me next to my agents (added 10 Nov 2026)
- Record my own activity on the same PC (sites I visit, files I edit, commands I run by hand) and show it beside the agents' activity for the same day.
- Needs its own sensors (browser history, shell history, file watcher), separate from agent hooks. Same recorder, a new `actor` value (`me` or the agent).
- Open: which sources, and how to keep my own data as private as the agents' data.

## Phase 2: Agent Rewind (weekly recap; was Phase 1c, moved up 19 Nov 2026)
- What Spotify Wrapped does for music, for my agents' week. Ready every Monday, so people share it at the same time. Month and year editions later.
- Story format: full-screen cards, one fact each. Hours and sessions, top sites, top files and folders, top commands and MCP tools, busiest day and hour, longest session, tokens and cost.
- An agent personality for the week, from real ratios ("The Night Shift", "The Librarian", "The Builder"...). People share what says something about them, not tables.
- Compared with my own previous week. Numbers like "top 1% of users" need other people's data and break "nothing leaves the computer", so only opt-in, much later.
- The last card exports as an image sized for stories and posts. Everything on it passes a redaction step first (no file paths, prompts, repo names or private domains unless I pick them), because this one leaves the computer by my own hand.
- Built from the `events` table that already exists, so it needs no new sensor. `garret recap --week` in the terminal first, then the story page.
- This is the piece I use to show Garret to other people. With Phase 1b it can also set my numbers beside the agents'.

## Phase 3: Exposure
- Background detection of secrets, personal data and prompt-injection text in tool inputs and outputs. Flag only, with the reason it is risky.
- Track false-positive rate on my own data.

## Phase 4: Policies
- Rules in a file, opt-in. Prefer "ask" over "deny".
- Dry-run mode first: show what each rule would have blocked last week.

## Phase 5: More harnesses
- Adapters for Cursor, Gemini CLI, Copilot CLI, Windsurf and others. Event coverage differs per harness.
- Claude Desktop Cowork and Chat: see "Capturing all of Claude" above (session list and folder watcher, then an importer for the Cowork export).

## Phase 5b: Cloud sessions (idea, added 13 Nov 2026)
- Today Garret sees nothing from Claude Code sessions that run in a cloud container: the hooks live in `~/.claude/settings.json` on my PC and post to `127.0.0.1` on my PC.
- Way to cover them and stay local: the repo's own `.claude/settings.json` carries a hook that appends each event to a JSONL file in the session, and `garret import <file>` on my PC loads that file into the local database, marked `origin=cloud`. Nothing is opened to the internet.
- Same limit as on the PC: only what the tools report. A `curl` inside Bash is recorded as a command plus the host written in it.

## Phase 6: Below the agent
- Process tree, network and file changes per agent session (Windows event tracing, macOS Endpoint Security / Network Extension, Linux eBPF), the way CrowdStrike and SentinelOne do it. Catches curl, package install scripts, child processes, files changed by commands with the exact process, and agents without hooks.
- Supply chain: check MCP servers, skills and packages before the agent installs them.

## Article part 2
- Write after phases 3–4, from real data on my own agents.

## Landscape to watch
- CrowdStrike Falcon Guardian, SentinelOne Prompt AI Agent Security, Palo Alto (Koi), Zenity, Backslash: agent security on endpoints.
- Fiddler AI: enterprise agent observability over OpenTelemetry.
- Cloudflare One: sees MCP traffic at the gateway, no client-side hook sensor. Best fit for a tie-in.
- Speakeasy agenthooks, Checkmarx agenthooks: Go libraries for cross-agent hooks.

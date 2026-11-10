# Agent firewall: roadmap (updated 10 Nov 2026)

Goal: local-first endpoint security for AI agents. Start by recording what my own agents do (curiosity first), then flag exposure, then enforce, then go below the agent (process and network). Second stage of my security article.

Design rule: zero impact on the user by default. Observe-only, fail-open, heavy work off the hot path. Blocking is opt-in, per rule, and every rule runs in dry-run first.

## Decisions (10 Nov 2026)
- Language: Go for the recorder and dashboard. One codebase for Windows, macOS and Linux. Later OS sensors are separate programs (Rust on Windows/Linux, Swift on macOS) that send events to the same recorder.
- First platform: Windows 11 x64 (my machine). First agent: Claude Code.
- Aim: compatible with every harness, and document everything, including a public per-agent compatibility table.
- Hooks library: evaluate speakeasy-api/agenthooks (Go, MIT, young) in Phase 0 milestone 4. Not a dependency until reviewed. The Rust crate agent-harness-adapter-core was rejected (4 commits, not an event library).
- Build brief for Claude Code: see `plans/phase-0-brief.md`. Current build plan (milestones 1 to 3, name `garret`): see `plans/build-plan-milestones-1-3.md`.
- Smart App Control on my PC blocks unsigned locally built `.exe` files, so for now Garret runs with `go run`. A downloadable `.exe` (Phase 0 milestone 5) needs code signing; cost and provider still to check.
- Name: Garret. Still open: licence (leaning MIT, public from first commit), where the journal is published.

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

## Phase 2: Exposure
- Background detection of secrets, personal data and prompt-injection text in tool inputs and outputs. Flag only, with the reason it is risky.
- Track false-positive rate on my own data.

## Phase 3: Policies
- Rules in a file, opt-in. Prefer "ask" over "deny".
- Dry-run mode first: show what each rule would have blocked last week.

## Phase 4: More harnesses
- Adapters for Cursor, Gemini CLI, Copilot CLI, Windsurf and others. Event coverage differs per harness.
- Claude desktop agent mode (Cowork): no reliable hooks; activity export is OpenTelemetry, set by an organisation admin on Team and Enterprise plans. Possible `otel` adapter.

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

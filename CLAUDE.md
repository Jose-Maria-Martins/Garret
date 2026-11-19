# Garret

Records what AI coding agents do on this computer (sites fetched and searched, files read and written, shell commands, MCP calls) from Claude Code hooks, and shows it on a local page. Go, SQLite, watch-only.

## Commands

```bash
go build ./...
go vet ./...
go test ./...
go run ./cmd/garret serve
```

## Rules

- **Watch-only and fail-open.** Garret never blocks, changes or delays the agent. The hook handler replies `{}` before touching the database.
- **Nothing leaves the computer.** Only `internal/loopback` may open network connections; a test enforces it.
- **The recorder listens on 127.0.0.1:47600 only** and refuses non-loopback addresses, foreign `Host` headers and cross-origin requests.
- **No payload content in default logs.** The database holds prompts and file paths, so treat it as sensitive.

## Commits and pull requests

- José is the only author. Never add Claude as a co-author or committer: no `Co-Authored-By: Claude` trailer, no "Generated with Claude Code" line and no Claude session links in commits, pull request descriptions or comments.
- Commit with José's git identity (`git config user.name` and `user.email`), never as "Claude".

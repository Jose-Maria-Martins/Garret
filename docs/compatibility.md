# Compatibility

| Agent | Event kinds | Windows 11 x64 | macOS | Linux |
| --- | --- | --- | --- | --- |
| Claude Code | session_start, session_end, prompt, web_fetch, web_search, file_read, file_write, shell, mcp_call, subagent, other | tested (unit tests and a manual run with fixtures; not yet with a live Claude Code session) | builds, not tested | builds, not tested |
| Codex | not built yet | - | - | - |
| OpenCode | not built yet | - | - | - |

"Builds, not tested" means `GOOS=darwin go build ./...` and `GOOS=linux go build ./...` compile. Nothing has been run there.

## Features that are not agent adapters

| Feature | Windows 11 x64 | macOS | Linux |
| --- | --- | --- | --- |
| File watcher (kind `file_change`, source `fs`) | built and tested (unit tests, and a test that watches a real temp folder) | stub: watches nothing | stub: watches nothing |
| Session inventory (source `inventory`) | built and tested with fake home folders | builds, not tested | builds, not tested |
| `serve --background`, `stop`, `autostart` | built; the registry and process calls are tested through fakes, not against the real Run key | prints "not supported yet", exit 1 | prints "not supported yet", exit 1 |

The file watcher on macOS (FSEvents) and Linux (inotify) is not written. On those systems it opens nothing, logs "file watching is not supported on this OS yet" once per folder, and the rest of Garret works as before. The "Files changed by commands" list is then always empty.

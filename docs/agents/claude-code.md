# Claude Code

Source: https://code.claude.com/docs/en/hooks (checked 10 Nov 2026).

## How its hooks work

Hooks live in `~/.claude/settings.json`: `hooks` holds event names, each an array of matcher groups, each with a `hooks` array. A group without `matcher` matches everything. An HTTP hook is `{ "type": "http", "url": "...", "timeout": <seconds> }`; the event JSON is the POST body. A non-2xx reply, a connection failure and a timeout are all non-blocking unless `onFailure` is `"block"`. Garret never sets `onFailure`. Claude Code waits for a synchronous hook's reply, so the recorder answers `{}` at once.

## Exact config `garret install claude-code` writes

One group per event, no `matcher`, appended at the end of that event's array.

For `SessionEnd`, `UserPromptSubmit`, `PreToolUse`, `PostToolUse`, `PostToolUseFailure`, `SubagentStart`, `SubagentStop`:

```json
{ "hooks": [ { "type": "http", "url": "http://127.0.0.1:47600/hooks/claude-code", "timeout": 2 } ] }
```

For `SessionStart`:

```json
{ "hooks": [ { "type": "command", "command": "curl.exe -s -m 1 -X POST -H \"Content-Type: application/json\" --data-binary @- http://127.0.0.1:47600/hooks/claude-code", "async": true } ] }
```

`curl.exe` on Windows, `curl` on macOS and Linux. The `{}` reply goes to stdout, which is a valid empty hook result.

### The SessionStart exception

`SessionStart` does not accept HTTP hooks, only `command` and `mcp_tool`. `async: true` exists for command hooks only. So `SessionStart` uses `curl`, which ships signed with Windows. No hook points at `garret.exe`, because Smart App Control blocks unsigned executables built on this machine.

### Install rules

- The settings file is copied to `settings.json.garret-backup-<timestamp>` before any change. A missing file is created with only Garret's hooks.
- Every existing key, hook and group is kept in the same order. After `install` then `uninstall` the JSON content is the same as before. Whitespace is re-indented with two spaces.
- An entry is Garret's when its `url` starts with `http://127.0.0.1:47600/hooks/` or its `command` contains that text. A second install changes nothing and makes no backup.
- `uninstall` removes only Garret's entries, removes a group or event array it has emptied, and removes the `hooks` key if it has emptied that too.
- If the file is not valid JSON, install and uninstall stop with an error and change nothing.
- `--settings FILE` points at another settings file.

## Events received

`SessionStart` (via curl), `SessionEnd`, `UserPromptSubmit`, `PreToolUse`, `PostToolUse`, `PostToolUseFailure`, `SubagentStart`, `SubagentStop`. Other event names that reach the recorder are stored raw and become kind `other`.

Normalisation: `WebFetch` is `web_fetch` (target host and path, domain host); `WebSearch` is `web_search`; `Read`, `Glob`, `Grep` are `file_read` (a Glob or Grep target is `pattern in path`, or `pattern` alone); `Write`, `Edit`, `NotebookEdit` are `file_write`; `Bash`, `PowerShell` are `shell`; `Agent` is `subagent` (`type: description`); `mcp__server__tool` is `mcp_call` with target `server/tool`; anything else is `other`. For `Bash` and `PowerShell`, Garret also records the host of the first web address written in the command (http, https, ftp and ws URLs, and `git@host:` addresses), so the site shows up in Sites. It misses addresses held in variables or files, downloads done inside scripts, and package installs that never write the address (for example `npm install`). Existing data picks this up with `garret rebuild`. The `ts` of an event is the time the recorder received it. For a prompt, `bytes_in` is the prompt length in bytes and the target is its first 200 characters.

## What Garret cannot see

- Anything a script or child process does on its own. Garret sees `npm test` as a shell command, not the network calls or file writes `npm test` makes.
- Model traffic: what is sent to and from the model.
- Tool calls made while the recorder is stopped, or dropped because the queue was full.
- Anything the hook payloads do not carry.

## Fixtures

`testdata/claude-code/` holds hand-built payloads based on the reference. They are to be replaced by real captures once the hooks are installed.

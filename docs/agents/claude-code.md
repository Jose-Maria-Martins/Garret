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

Normalisation: `WebFetch` is `web_fetch` (target host and path, domain host); `WebSearch` is `web_search`; `Read`, `Glob`, `Grep` are `file_read` (a Glob or Grep target is `pattern in path`, or `pattern` alone); `Write`, `Edit`, `NotebookEdit` are `file_write`; `Bash`, `PowerShell` are `shell`; `Agent` is `subagent` (`type: description`); `SubagentStart` and `SubagentStop` are `subagent` with the agent type as target; with an empty agent type (Claude Code's own background helpers, which fire after most prompts) they are `other` with target `background agent`; `mcp__server__tool` is `mcp_call` with target `server/tool`; anything else is `other`. For `Bash` and `PowerShell`, Garret also records the host of the first web address written in the command (http, https, ftp and ws URLs, and `git@host:` addresses), so the site shows up in Sites. It misses addresses held in variables or files, downloads done inside scripts, and package installs that never write the address (for example `npm install`). Existing data picks this up with `garret rebuild`. The `ts` of an event is the time the recorder received it. For a prompt, `bytes_in` is the prompt length in bytes and the target is its first 200 characters.

## What Garret cannot see

- Anything a script or child process does on its own. Garret sees `npm test` as a shell command, not the network calls or file writes `npm test` makes.
- Model traffic: what is sent to and from the model.
- Tool calls made while the recorder is stopped, or dropped because the queue was full.
- Anything the hook payloads do not carry.

## Fixtures

`testdata/claude-code/` holds hand-built payloads based on the reference. They are to be replaced by real captures once the hooks are installed.

## Inventory at session start

On `SessionStart`, Garret records what the agent has installed, as a raw row from the source `inventory` (see `docs/architecture.md`). It reads these files and nothing else, and skips any that is missing or unreadable:

| File | What is read |
| --- | --- |
| `~/.claude.json` | top-level `mcpServers`, and `projects[<cwd>].mcpServers` for the session's folder: for each server the name, the type (`stdio`, `http` or `sse`; a server with no type counts as `stdio`, or `http` if it has a `url`), the base name of the command for `stdio` (for example `npx`), and the host of the URL for `http` and `sse` |
| `<cwd>/.mcp.json` | `mcpServers`, read the same way |
| `~/.claude/settings.json`, `<cwd>/.claude/settings.json` | the keys of `enabledPlugins` whose value is true, and the names of the events under `hooks` |
| `~/.claude/skills/`, `<cwd>/.claude/skills/` | the names of folders that contain a `SKILL.md` |

Scope is `user` for the home files and `project` for the folder files and for `projects[<cwd>]`.

### What is never read or stored

- `~/.claude/.credentials.json` is never opened.
- From `~/.claude.json`: not `oauthAccount`, the account or e-mail fields, `userID`, history, or anything else outside the fields above. From any MCP entry: not `env`, `headers`, `args`, tokens, or the rest of the command or URL (only the base name of the command and the host of the URL).
- From `settings.json`: not `env`, `apiKeyHelper`, or the commands inside hooks (only the event names).
- The files are decoded into structs that have only the fields above, so other fields are skipped by the JSON decoder and never held. A test with a fake home that has secret-looking values in `oauthAccount`, `env`, `args`, `headers` and a URL query checks that none reaches the stored payload.

If the inventory equals the latest full one for the same folder (ignoring the session id), a small row pointing at it (`same_as`) is stored instead.

## Skill and agent files

For the Toolbox page, Garret also reads the files of each skill and agent, to check them:

- `~/.claude/skills/<name>/`, `<cwd>/.claude/skills/<name>/` and the synced skills in `~/.claude/skills/synced/`: the files of each folder that holds a `SKILL.md`.
- The `.md` files in `~/.claude/agents/` and `<cwd>/.claude/agents/`.

Limits: 2,000 files and 2 MB a file for each item, no links followed out of the item's folder, unreadable files skipped. An item cut short is shown as partly checked.

It keeps the description from the header, whether only you can start a skill, an agent's model, effort and tools, the number of files and scripts, dates, one fingerprint, and for each warning sign its kind, file and line. It never stores, logs or sends the text of a file.

## What the file watcher adds

Hooks do not see files changed by a command or script the agent runs. While a Claude Code session is active in a folder, the file watcher records changes there (Windows only for now, see `docs/compatibility.md`). They appear as "Files changed by commands" when no Claude Code `Write`, `Edit` or `NotebookEdit` of the same path happened within 5 seconds. It does not say which command made the change, and it cannot tell a change made by the agent's command from one made by you or another program in the same folder while a session is active.

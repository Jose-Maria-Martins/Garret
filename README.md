<p align="center"><img src="assets/logo/garret-256.png" width="88" alt=""></p>

<h1 align="center">Garret</h1>

<p align="center">
  <b>Endpoint monitoring for AI agents.</b><br>
  See every site, file and command your coding agents touch on your computer. Then get their week back as a Wrapped.
</p>

<p align="center">
  <a href="LICENSE"><img src="https://img.shields.io/badge/licence-MIT-blue" alt="MIT licence"></a>
</p>

<p align="center"><img src="docs/hero.png" width="720" alt="Garret's Home page in dark mode: agent actions, cost, files written and failed actions over the last 7 days, the chats running now, and recent projects drawn as small graphs. Made-up data."></p>

## What you can see

- **Now.** Follow a running chat step by step while it works: the files it opens, the commands it runs, the sites it visits.
- **Projects.** A graph of your projects, each with its chats, subagents and the folders they worked in. Click one for its own page.
- **Worth a look.** Actions you may want to check, such as deleted files, forced pushes and package installs, found by 13 named rules. Garret only points them out.
- **Toolbox.** Your skills, agents and MCP servers, which projects use each one, which ones never ran, and a check of skill and agent files for warning signs.
- **Models.** Tokens and cost per model and per chat.

Ctrl K searches everything: projects, chats, folders, tools and sites.

## Your agents' week, wrapped

<p align="center"><img src="docs/wrapped.gif" width="300" alt="Seven cards of a weekly story: the cover with one mark for each action, the longest run from one message, a project that came back, four helpers at once, a new model, the week before compared with this one, and the closing card. Made-up data."></p>

Every Monday, Garret turns the week before into a story, like Spotify Wrapped. Each week picks its own cards, and most of them compare with the week before.

Play it from Home, save any card as a picture, or save the whole story as a short video. Project names and chat titles stay hidden in what you save, unless you choose to show them.

## Get started

Garret works with Claude Code, in the terminal and in the Code tab of the Claude desktop app. I use it on Windows 11. It also builds for macOS and Linux, but I haven't tested those yet.

You need [Go](https://go.dev/dl/) 1.27 or newer. From the repo folder:

```
go build -o garret.exe ./cmd/garret
garret.exe install claude-code --telemetry
garret.exe autostart on
```

The first command builds Garret. The second adds its hooks to Claude Code's settings (with a backup first), and `--telemetry` adds tokens and cost. The third starts it with Windows, with an icon in the tray.

Then use Claude Code as usual and open http://127.0.0.1:47600.

## Does it see everything?

It sees what the agent's own tools report: every prompt, file read and write, command, web search and fetch, MCP call and subagent. It also watches the folders an agent works in, so it catches files that a script or a `git checkout` changed.

What it misses:

- **Hidden network calls.** A site reached by a script or by `npm install`, without its address in the command.
- **Cloud sessions.** Claude Code running in the cloud sends nothing to your computer.
- **Cowork.** It runs in Anthropic's cloud, so Garret only sees which folders it uses and the files written there.

The full list is in [Using Garret](docs/usage.md#what-it-cannot-see).

## Your data

- **It never leaves your computer.** Garret makes no outbound calls and has no telemetry of its own. The page only answers on `127.0.0.1`.
- **It never slows the agent down.** Garret answers each hook before it saves anything. On my computer that took a median of 2.7 ms. If Garret is stopped, Claude Code carries on as if it were not there.
- **It only watches.** It never blocks or changes what the agent does.
- **Treat it as private.** The database holds your prompts, file paths, commands and sometimes file contents. It lives in `%LOCALAPPDATA%\garret\`, and the Data page shows how much space it uses.

## Why I built it

I started it out of curiosity. I give my agents a lot of room on my computer, and I had no simple way to look back at a day of their work: where they went, which files they touched, what they ran.

Garret is my answer. One local page with everything they did, and a recap every week.

Made by [José Maria Martins](https://portfolio.jose-maria-martins.workers.dev/). Say hi on [X](https://x.com/JoseMartiiins) or [LinkedIn](https://www.linkedin.com/in/josemsfmartins/).

## Learn more

- [Using Garret](docs/usage.md): every command, tokens and cost, Cowork, and how to remove it
- [Architecture](docs/architecture.md): how the recorder, database and page fit together
- [Claude Code hooks](docs/agents/claude-code.md): the exact hook config and which events arrive
- [Compatibility](docs/compatibility.md): what works per agent and operating system
- [Roadmap](docs/roadmap.md) and [journal](docs/journal/): what comes next and what surprised me along the way

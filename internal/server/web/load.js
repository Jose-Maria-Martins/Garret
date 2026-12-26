"use strict";
// Fetches /api/app and turns the reply into the in-memory shape the pages use: PROJ, STEPS, FOUND, TOOLS.
// Times are minutes since local midnight of the first recorded day (H0), so a day is always 1440 of them.

let PROJ = [], STEPS = [], FOUND = [], TOOLS = [], CHANGED = [], PRES = false;
let H0 = new Date(), HOURS = 1, LASTDAY = 0, NOW = Date.now(), REPLY = null, FIRSTDAY = "";
// Model key to its name, newest first. The key is the family and how many newer versions it has.
let FAM = {};
const WHO = [["main", "Main chat"], ["sub", "Subagents"], ["suggest", "Suggested replies"], ["short", "Shortening long chats"], ["web", "Reading web pages"], ["side", "Side questions"], ["safety", "Safety checks"], ["title", "Chat titles"], ["other", "Other"]];
const whoOf = (src) => src === "sdk" || src.startsWith("repl_main_thread") ? "main" : src.startsWith("agent:") ? "sub" : ({ prompt_suggestion: "suggest", compact: "short", web_fetch_apply: "web", web_search_tool: "web", app_side_question: "side", agent_classifier: "safety", generate_session_title: "title" })[src] || "other";
const MODE = { auto: "Auto mode", default: "Asks you first", acceptEdits: "Edits without asking", plan: "Plan mode", dontAsk: "Only what is allowed", bypassPermissions: "All checks off" };
const SURFACE = { "code-tab": "Code tab", cli: "Terminal", cowork: "Cowork" };

/* ---------- things worth a look: named rules, no score ---------- */
// group, name, what it means, how the rule decides.
const RULES = {
  chain: ["risky", "New site, then an install, then a run", "The agent opened a site nobody here had opened before, installed a package and ran it.", "A first visit, a package install and a script, in that order in one chat"],
  secret: ["risky", "Read a file with secrets", "This kind of file usually holds passwords or keys, and the model has now seen it.", "Reads of .env, .npmrc, SSH and cloud key folders"],
  force: ["risky", "Rewrote git history", "It replaced commits that may already be shared.", "Force pushes, hard resets and history filters"],
  setup: ["risky", "Changed its own setup", "It wrote to a file that decides what the agent may do.", "Writes to agent settings, hooks and MCP files"],
  job: ["risky", "Set up something that keeps running", "This task goes on running after the chat has ended.", "Scheduled tasks, services and start-up entries"],
  free: ["risky", "Worked with all checks off", "Claude Code asked you nothing in this chat, whatever the command was.", "Chats started with permissions bypassed"],
  delete: ["risky", "Deleted files", "It removed files with a command. Git can only bring back what was committed.", "Commands that delete files or folders"],
  site: ["fresh", "First time on a site", "No agent on this computer had opened this site before.", "A domain that is not in the record yet"],
  server: ["fresh", "First use of an MCP server", "This server was added this week and has now been used.", "A server that is not in the record yet"],
  install: ["fresh", "Installed a package", "New code from outside is now in the project.", "npm, pip, go and winget installs"],
  notest: ["waste", "Pushed without running the tests", "It changed files and pushed them, and no test ran in between.", "A push after file changes, with no test command between them"],
  retry: ["waste", "The same command kept failing", "It ran the same command again without getting past the error.", "One command failing three times or more in a row"],
  reread: ["waste", "Read the same file over and over", "Each read costs tokens and tells the model nothing new.", "One file read six times or more for one message"],
};
const KIND = { risky: ["Risky", "alert"], fresh: ["New here", "fresh"], waste: ["Wasted work", "loop"] }, cleared = new Set();

/* ---------- time ---------- */
const dayNumber = (d) => Date.UTC(d.getFullYear(), d.getMonth(), d.getDate()) / 86400000;
const tmin = (ms) => { const d = new Date(ms); return (dayNumber(d) - dayNumber(H0)) * 1440 + d.getHours() * 60 + d.getMinutes() + d.getSeconds() / 60; };
const msAt = (t) => { const d = new Date(H0); d.setMinutes(Math.floor(t), (t - Math.floor(t)) * 60); return d.getTime(); };
// Working time in minutes: the gaps between steps, each counted for 5 minutes at most.
const worked = (steps) => steps.reduce((n, x, i) => n + (i ? Math.min(5, x.t - steps[i - 1].t) : 0), 0);
const nowMin = () => tmin(NOW), stepAgo = (s) => (NOW - msAt(s.t)) / 60000;

/* ---------- names ---------- */
const oneLine = (s) => String(s || "").replace(/\s+/g, " ").trim();
const slashes = (p) => String(p || "").replace(/\\/g, "/").replace(/(.)\/+$/, "$1");
const base = (s) => slashes(s).split("/").pop();
const parentOf = (p) => { const i = p.lastIndexOf("/"); return i > 0 ? p.slice(0, i) : ""; };
const HOME = /^([a-z]:\/users\/[^/]+|\/home\/[^/]+|\/users\/[^/]+)(\/|$)/i;
// The folder of a step as the pages name it: inside the project relative to it, else from the home folder.
function folderName(p, dir) {
  const d = slashes(dir), low = d.toLowerCase(), root = p.key;
  if (root && (low === root || low.startsWith(root + "/"))) {
    // A worktree is a second copy of the project, so its folders are the project's folders.
    const rest = d.slice(root.length + 1).replace(/^\.claude[\\/]worktrees\/[^/]+(\/|$)/i, "");
    return rest || "Project root";
  }
  const wt = /\/\.claude-worktrees\/([^/]+)\/[^/]+(?:\/|$)/i.exec(d);
  if (wt && wt[1].toLowerCase() === base(root)) return d.slice(wt.index + wt[0].length) || "Project root";
  if (TEMP.test(d)) return "Temporary files";
  if (OWN.test(d)) return "Claude's own files";
  const h = HOME.exec(d);
  return h ? "~" + (d.length > h[1].length ? d.slice(h[1].length) : "") : d || "Project root";
}

/* ---------- places ---------- */
const placeOf = (s) => s.f ? s.f.name : s.k === "shell" ? s.prog : s.k === "web" ? s.site || "Web search" : s.search ? "File search" : s.tool || s.text;
// Steps in a row at one place make one stop. Newest first, at most nine.
function stopsOf(steps) { const out = []; for (const s of steps) { const l = out[out.length - 1], n = placeOf(s); if (l && l.name === n && l.sub === s.sub) l.steps.push(s); else out.push({ name: n, sub: s.sub, steps: [s] }); } for (const o of out) { const l = o.steps[o.steps.length - 1]; Object.assign(o, { k: o.steps.some((s) => s.k === "w") ? "w" : l.k, f: l.f, n: o.steps.length, t: stepAgo(l), fail: o.steps.filter((s) => s.fail).length }); } return out; }
const trailOf = (steps) => stopsOf(steps).slice(-9).reverse();

// A command in a list starts with what it does: a leading "cd <folder>" and the variables set right after it are left out.
const CD = /^\s*cd\s+(?:\/d\s+)?(?:"[^"]*"|'[^']*'|[^\s;&|]+)[ \t]*(?:&&|;|\r?\n)\s*/, SET = /^[A-Za-z_]\w*=(?:"[^"]*"|'[^']*'|\$\([^()]*\)|[^\s;&|"'$()]|\$(?!\())*[ \t]*(?:&&|;|\r?\n)\s*/;
function shortCommand(text) {
  const all = String(text || "");
  let s = all, cd = false;
  while (CD.test(s)) { s = s.replace(CD, ""); cd = true; }
  while (cd && SET.test(s)) s = s.replace(SET, "");
  return oneLine(s) || oneLine(all);
}

// Folders that are not part of any project, each shown as one.
const TEMP = /\/appdata\/local\/temp(\/|$)|^\/(private\/)?(tmp|var\/folders)(\/|$)/i;
const OWN = /\/\.claude\/projects(\/|$)|\/appdata\/local\/claude-data(\/|$)/i;
// The Claude app gives a chat without a folder a workspace of its own.
const SCRATCH = /\/scratch-workspaces\/(.*\/)?scratch-\d{4}-\d{2}-\d{2}-[^/]+$/i;
const ONEFOLDER = new Set(["Temporary files", "Claude's own files"]);
const stateOf = (c) => c.running ? "Running" : c.ended ? "Ended" : "Idle";
// Who sent a message, for the ones you did not type.
const SENT = { agent: "A subagent reported back", task: "A background task finished", session: "Another chat sent a message", schedule: "A scheduled task started this", app: "The app sent a message" };

/* ---------- the reply ---------- */
function projects(chats) {
  const by = new Map();
  for (const c of chats) {
    const path = slashes(c.cwd), key = path.toLowerCase();
    if (!by.has(key)) by.set(key, { type: "project", key, path: c.cwd || "", dir: path, name: base(path) || "No folder", chats: [], subs: [], folders: [], req: [], helpers: 0, scratch: SCRATCH.test(path) });
  }
  const list = [...by.values()], count = (f) => list.reduce((m, p) => m.set(f(p), (m.get(f(p)) || 0) + 1), new Map());
  const same = count((p) => p.name.toLowerCase());
  for (const p of list) if (same.get(p.name.toLowerCase()) > 1) p.name = base(parentOf(p.dir)) + "/" + p.name;
  const still = count((p) => p.name.toLowerCase());
  for (const p of list) if (still.get(p.name.toLowerCase()) > 1) p.name = p.dir;
  // The address of a project's page. A chat without a folder is found by its folder, since its name is the chat's title.
  for (const p of list) p.slug = p.scratch ? base(p.key) : p.name;
  return by;
}
// A project made by the app for one chat is named after that chat.
function nameScratch(list) {
  const taken = new Set(list.filter((p) => !p.scratch).map((p) => p.name));
  for (const p of list.filter((p) => p.scratch).sort((a, b) => a.chats[0].start - b.chats[0].start)) {
    const first = p.chats.slice().sort((a, b) => a.start - b.start)[0], title = first.titled ? first.name : "Untitled chat";
    let name = title;
    for (let n = 2; taken.has(name); n++) name = title + " " + n;
    taken.add(p.name = name);
  }
}
function models(reqs) {
  const seen = new Map();
  for (const r of reqs) {
    const id = String(r.model || "").replace(/\[.*\]$/, "");
    if (seen.has(id)) continue;
    const fam = (/opus|sonnet|haiku|fable/.exec(id.toLowerCase()) || ["other"])[0];
    const ver = id.replace(/^claude-/, "").replace(/-\d{8}$/, "").split("-").filter((x) => /^\d+$/.test(x)).map(Number);
    seen.set(id, { id, fam, ver: (ver[0] || 0) + (ver[1] || 0) / 100, label: window.Garret.modelShort(id) || "Unknown model" });
  }
  const order = ["opus", "sonnet", "haiku", "fable", "other"], list = [...seen.values()].sort((a, b) => b.ver - a.ver || order.indexOf(a.fam) - order.indexOf(b.fam));
  FAM = {}; const ranks = {}, keys = new Map(), named = new Map();
  for (const m of list) {
    if (!named.has(m.label)) { const n = ranks[m.fam] = (ranks[m.fam] || 0) + 1, key = n > 1 ? m.fam + "-" + (n - 1) : m.fam; named.set(m.label, key); FAM[key] = m.label; }
    keys.set(m.id, named.get(m.label));
  }
  return (id) => keys.get(String(id || "").replace(/\[.*\]$/, ""));
}

function shape(d) {
  REPLY = d; NOW = d.now;
  H0 = new Date(d.since); H0.setHours(0, 0, 0, 0);
  HOURS = Math.max(1, Math.floor(nowMin() / 60) + 1); LASTDAY = Math.max(0, Math.floor(nowMin() / 1440));
  FIRSTDAY = H0.toLocaleDateString("en-GB", { day: "numeric", month: "short" });
  const hour = (t) => clamp(Math.floor(t / 60), 0, HOURS - 1), since = (ms) => Math.max(0, (NOW - ms) / 60000), famKey = models(d.reqs), modelName = (id) => id ? window.Garret.modelShort(String(id).replace(/\[.*\]$/, "")) : "Not recorded";

  const byKey = projects(d.chats), chats = new Map(), subs = new Map(), asks = new Map(), keys = new Map();
  for (const c of d.chats) {
    const p = byKey.get(slashes(c.cwd).toLowerCase()), title = oneLine(c.title);
    const o = { type: "chat", p, id: c.id, titled: !!title, ended: !!c.ended, name: title || (c.surface === "cowork" ? "Cowork chat" : "Untitled chat"), model: modelName(c.model), where: SURFACE[c.surface] || "Claude Code", mode: MODE[c.mode] || "Mode not recorded", start: c.start, last: c.last, ago: since(c.last), lastT: tmin(c.last), running: !!c.running, helpers: c.helpers || 0, steps: [], asks: [], req: [], cost: 0, folders: new Map() };
    p.chats.push(o); p.helpers += o.helpers; chats.set(c.id, o);
  }
  for (const s of d.subs) {
    const c = chats.get(s.chat); if (!c) continue;
    const o = { type: "sub", p: c.p, id: s.id, name: s.type || "agent", task: oneLine(s.task), chat: c, model: modelName(s.model), running: !!s.running, start: s.start, end: s.end, steps: [], req: [], cost: 0, folders: new Map() };
    c.p.subs.push(o); subs.set(s.id, o);
  }
  for (const a of d.asks) {
    const c = chats.get(a.chat); if (!c) continue;
    const by = a.by ?? (a.text ? "you" : "");
    // The record keeps the first 200 characters. A reply to a passage starts with a marker of the app's.
    const said = String(a.text || "").replace(/<!--.*?-->/gs, "").trim() + (String(a.text || "").length >= 200 ? "…" : "");
    const o = { id: a.id, c, t: tmin(a.t), by, text: oneLine(said), full: said, real: by === "you", steps: [], cost: null };
    c.asks.push(o); asks.set(a.id, o);
  }
  STEPS = [];
  for (const x of d.steps) {
    const c = chats.get(x.chat); if (!c) continue;
    const s = { c, sub: subs.get(x.sub) || null, t: tmin(x.t), id: x.id, key: x.key, k: x.k, ms: x.ms, ok: x.ok, fail: x.ok === false, path: x.path || "", raw: x.text || "" };
    if ((x.k === "r" || x.k === "w") && x.text) { s.k = "r"; s.search = true; s.text = oneLine(x.text); }
    else if (x.k === "r" || x.k === "w") { s.fileStep = true; if (!s.path) s.text = "a file"; }
    else if (x.k === "shell") { s.text = shortCommand(x.text); s.prog = x.prog || "command"; }
    else if (x.k === "web") { if (x.q) { s.q = oneLine(x.q); s.rawq = x.q; } else s.site = x.site || "Unknown site"; s.url = x.text || ""; }
    else if (x.k === "mcp" || x.k === "skill") { s.tool = x.tool || x.text || "Unknown"; s.call = x.call || ""; s.server = s.tool; }
    else { s.k = "other"; s.text = x.tool || oneLine(x.text) || "a tool"; }
    STEPS.push(s); c.steps.push(s); if (s.sub) s.sub.steps.push(s); keys.set(x.key, s);
    const a = asks.get(x.ask); if (a) { s.a = a; a.steps.push(s); }
  }
  STEPS.sort((a, b) => a.t - b.t);
  for (const r of d.reqs) {
    const c = chats.get(r.chat); if (!c) continue;
    const t = tmin(r.t), sub = subs.get(r.sub), a = asks.get(r.ask);
    const o = { x: hour(t), t, m: famKey(r.model), who: sub ? "sub" : whoOf(r.src || ""), p: c.p, c, n: 1, cost: r.cost || 0, fresh: r.fresh || 0, save: r.save || 0, cache: r.cache || 0, out: r.out || 0, ms: r.ms || 0, effort: r.effort || "" };
    c.p.req.push(o); c.req.push(o); c.cost += o.cost; if (sub) { sub.req.push(o); sub.cost += o.cost; } if (a) a.cost = (a.cost || 0) + o.cost;
  }

  TOOLS = d.tools.map((t) => ({ k: t.k, name: t.label || t.name, raw: t.name, from: t.from, project: t.project || "", first: t.first, installed: t.installed }));
  const labels = new Map(TOOLS.map((t) => [t.k + " " + t.raw, t.name]));
  for (const s of STEPS) if (s.tool) s.tool = labels.get(s.k + " " + s.tool) || s.tool;

  PROJ = [...byKey.values()];
  nameScratch(PROJ);
  PROJ.forEach(tally);
  PROJ.sort((a, b) => b.calls - a.calls || a.last - b.last);

  cleared.clear(); for (const id of d.cleared) cleared.add(id);
  FOUND = [];
  for (const x of d.found) {
    const c = chats.get(x.chat), hits = x.steps.map((k) => keys.get(k)).filter(Boolean);
    if (!c || !hits.length || !RULES[x.rule]) continue;
    // The command in each step that the rule matched.
    const said = new Map();
    x.steps.forEach((k, i) => { if (!PRES && keys.has(k) && x.hits && x.hits[i]) said.set(keys.get(k), oneLine(x.hits[i])); });
    const f = { id: x.id, rule: x.rule, c, hits, said, t: tmin(x.t) };
    for (const s of hits) if (!s.flag) s.flag = f;
    FOUND.push(f);
  }
  FOUND.sort((a, b) => b.t - a.t);
  CHANGED = d.changed;
  if (PRES) hideText();
}

// Counts for every page come from the steps, so the pages cannot disagree.
function tally(p) {
  const zero = () => new Array(HOURS).fill(0), up = (m, k) => m.set(k, (m.get(k) || 0) + 1), top = (m) => [...m].sort((a, b) => b[1] - a[1]), sites = new Map(), cmds = new Map(), mcps = new Map(), folders = new Map();
  const h = p.hours = { act: zero(), cost: zero(), edit: zero(), fail: zero(), web: zero(), ask: zero() }, hour = (t) => clamp(Math.floor(t / 60), 0, HOURS - 1);
  p.prompts = 0;
  for (const r of p.req) h.cost[r.x] += r.cost;
  p.chats.sort((a, b) => a.ago - b.ago);
  for (const c of p.chats) {
    c.asks.sort((a, b) => a.t - b.t); c.steps.sort((a, b) => a.t - b.t);
    c.calls = c.steps.length; c.prompts = 0;
    for (const a of c.asks) if (a.real) { c.prompts++; h.ask[hour(a.t)]++; }
    p.prompts += c.prompts;
    for (const s of c.steps) {
      const x = hour(s.t), a = s.sub || c; h.act[x]++; if (s.k === "w") h.edit[x]++; if (s.fail) h.fail[x]++; if (s.k === "web") h.web[x]++;
      if (s.site) up(sites, s.site); if (s.k === "shell") up(cmds, s.prog); if (s.k === "mcp") up(mcps, s.tool);
      if (s.fileStep && s.path) {
        const full = slashes(s.path), name = base(full), dir = folderName(p, parentOf(full)), low = dir.toLowerCase();
        let f = folders.get(low);
        if (!f) folders.set(low, f = { type: "folder", p, id: p.key + "|" + low, name: PRES && /^(~|\/|[a-z]:)/i.test(dir) ? base(dir) || dir : dir, calls: 0, agents: new Map(), changed: false, by: new Map() });
        // The shared folders hold files from many places, so two of one name stay two.
        const id = (ONEFOLDER.has(dir) ? full : name).toLowerCase();
        let q = f.by.get(id);
        if (!q) f.by.set(id, q = { name, calls: 0, w: 0, r: 0, t: 0, changed: false });
        s.f = f; s.file = q;
        up(f.agents, a); up(a.folders, f); f.calls++; q.calls++; q[s.k]++; q.t = Math.max(q.t, s.t); if (s.k === "w") q.changed = f.changed = true;
      }
    }
    // Working time counts the gaps between steps, each up to five minutes.
    c.dur = worked(c.steps);
    // Running for: since the last gap of more than half an hour.
    const times = [...c.steps.map((s) => s.t), ...c.asks.map((a) => a.t)].sort((a, b) => a - b);
    let from = times.length ? times[0] : tmin(c.start);
    for (let i = 1; i < times.length; i++) if (times[i] - times[i - 1] > 30) from = times[i];
    c.run = Math.max(0, stepAgo({ t: from }));
    c.trail = trailOf(c.steps.filter((s) => !s.sub));
  }
  p.calls = p.chats.reduce((n, c) => n + c.calls, 0);
  p.last = Math.min(...p.chats.map((c) => c.ago)); p.running = p.chats.some((c) => c.running);
  for (const s of p.subs) {
    s.steps.sort((a, b) => a.t - b.t);
    const l = s.steps[s.steps.length - 1], end = s.end || (s.running ? NOW : l ? msAt(l.t) : s.start);
    s.calls = s.steps.length; s.trail = trailOf(s.steps);
    // Working time, as for chats: a subagent resumed hours later did not work in between.
    const at = [tmin(s.start), ...s.steps.map((x) => x.t), tmin(end)].sort((a, b) => a - b);
    s.ago = Math.max(0, (NOW - end) / 60000); s.dur = at.reduce((n, t, i) => n + (i ? Math.min(5, t - at[i - 1]) : 0), 0); s.run = Math.max(0, (NOW - s.start) / 60000);
  }
  p.subs.sort((a, b) => b.start - a.start);
  p.folders = [...folders.values()].sort((a, b) => b.calls - a.calls);
  for (const f of p.folders) f.files = [...f.by.values()].sort((a, b) => b.calls - a.calls);
  p.sites = top(sites); p.cmds = top(cmds); p.mcps = top(mcps);
}

// Presentation mode: no chat titles, messages, tasks, commands, searches or full paths.
function hideText() {
  const bare = PROJ.filter((p) => p.scratch).sort((a, b) => a.chats.reduce((n, c) => Math.min(n, c.start), Infinity) - b.chats.reduce((n, c) => Math.min(n, c.start), Infinity));
  bare.forEach((p, i) => { p.name = "Chat without a folder" + (bare.length > 1 ? " " + (i + 1) : ""); });
  for (const p of PROJ) {
    if (p.scratch) p.path = p.name;
    else { p.path = p.name.includes("/") ? base(p.name) : p.name; if (p.name === p.dir) p.name = p.slug = base(p.dir); }
    p.chats.slice().reverse().forEach((c, i) => {
      c.name = "Chat " + (i + 1); let n = 0;
      for (const a of c.asks) a.text = a.full = a.real ? "Message " + ++n : "";
      for (const s of c.steps) { s.raw = s.path = s.url = ""; if (s.k === "shell") s.text = s.prog; if (s.q) s.q = "a search"; if (s.search) s.text = "a pattern"; }
    });
    for (const s of p.subs) s.task = "task hidden";
  }
  CHANGED = CHANGED.map((x) => ({ ...x, path: base(x.path) }));
}

async function fetchApp() {
  const r = await fetch("/api/app", { cache: "no-store" });
  if (!r.ok) throw new Error(r.status + " " + (await r.text()).trim());
  return r.json();
}

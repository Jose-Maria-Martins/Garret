"use strict";
// The Data page: what Garret listens to and how much it keeps, as the recorder reports it.
function dataPage() {
  const g = pageTop("Data"), wait = el("p", "foot", "Loading...");
  g.append(wait);
  window.Garret.api("/api/data").then((d) => { if (g.isConnected) { wait.remove(); dataPanes(g, d); } }, (e) => { wait.textContent = "Could not load the data page: " + e.message; });
}
const bytes = (n) => { if (n < 1024) return n + " B"; let f = n, u = ""; for (u of ["KB", "MB", "GB", "TB"]) { f /= 1024; if (f < 1024) break; } return f.toFixed(1) + " " + u; };
const dayMonth = (ts) => ts ? new Date(ts).toLocaleDateString("en-GB", { day: "numeric", month: "short", year: "numeric" }) : "Nothing yet";
const since = (ts) => ago(Math.max(0, (Date.now() - Date.parse(ts)) / 60000));
function dataPanes(g, d) {
  const row = (on, a, b, c) => { const r = el("div", "rule"), t = el("span", "g", a); t.append(el("small", "", b)); r.append(el("i", on ? "lv" : "lv off"), t, el("span", "r mu", c)); return r; }, plain = (a, b) => { const r = el("div", "rule"); r.append(el("span", "g", a), el("span", "r", b)); return r; };
  const s = d.sources, size = d.data.db_bytes + d.data.wal_bytes, days = d.data.full_since ? (Date.now() - Date.parse(d.data.full_since)) / 86400000 : 0;
  g.append(cellsPane("On this computer only", [["Database", bytes(size), days >= 1 ? "grows about " + bytes(Math.round(size / days)) + " a day" : ""], ["Events", whole(d.counts.events), d.counts.first_event ? "since " + dayMonth(d.counts.first_event) : "nothing yet"], ["Last event", s.last_event ? since(s.last_event) : "None", answering ? "the recorder is answering" : "the recorder does not answer"]]));
  const low = el("div", "split even"), left = el("div", "stack"), right = el("div", "stack"), last = (ts, text) => ts ? text + ", last " + since(ts) : text;
  const rows = s.hooks.map((h) => row(h.installed && !h.error, h.agent === "claude-code" ? "Claude Code hooks" : h.agent + " hooks", "Every step of every chat", h.error ? "Error" : h.installed ? "Installed" : "Not installed"));
  rows.push(row(s.telemetry.on, "Usage telemetry", last(s.telemetry.last, "Models, tokens and cost"), s.telemetry.on ? "On" : "Off"),
    row(s.watcher.running, "File watcher", last(s.watcher.last, "Files changed by commands"), s.watcher.running ? "Watching" : "Not watching"),
    row(s.cowork.running, "Cowork", last(s.cowork.last, "Chats seen, without model or cost"), s.cowork.running ? "Looking" : "Not looking"));
  if (s.hooks.every((h) => h.agent === "claude-code")) rows.push(row(false, "Other agents", "Codex and Cursor are not recorded yet", "Off"));
  left.append(pane("What Garret listens to", rows, { cls: "list" }));
  right.append(pane("How long it keeps things", [el("p", "never", "Nothing is deleted yet. You decide when that starts."), plain("Full detail goes back to", dayMonth(d.data.full_since)), plain("Events go back to", dayMonth(d.data.events_since))], { cls: "list" }),
    pane("What it never does", ["Send anything off this computer", "Block, change or slow down an agent", "Show messages, titles or commands in presentation mode"].map((t) => el("p", "never", t)), { cls: "list" }));
  low.append(left, right); g.append(low);
}

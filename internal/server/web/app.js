"use strict";
// Every value from the database is put into the page with textContent, never innerHTML.

const $ = (id) => document.getElementById(id);

function el(tag, cls, text) {
  const e = document.createElement(tag);
  if (cls) e.className = cls;
  if (text !== undefined) e.textContent = text;
  return e;
}

function localDate(d) {
  const p = (n) => String(n).padStart(2, "0");
  return d.getFullYear() + "-" + p(d.getMonth() + 1) + "-" + p(d.getDate());
}

function clock(ts) {
  const d = new Date(ts);
  return isNaN(d) ? ts : d.toLocaleTimeString([], { hour12: false });
}

function renderCounts(c) {
  const box = $("counts");
  box.replaceChildren();
  const items = [
    ["Sessions", c.sessions, ""],
    ["Sites", c.sites, "distinct domains fetched or named in commands"],
    ["Files written", c.files_written, "distinct files"],
    ["Files changed", c.files_changed, "by commands, not by an agent write"],
    ["Commands", c.commands, "shell calls"],
    ["MCP calls", c.mcp_calls, ""],
  ];
  for (const [label, n, note] of items) {
    const d = el("div", "count");
    d.append(el("b", "", String(n)), el("span", "", note ? label + " (" + note + ")" : label));
    box.append(d);
  }
}

function renderList(id, items) {
  const ul = $(id);
  ul.replaceChildren();
  if (!items.length) {
    ul.append(el("li", "empty", "none"));
    return;
  }
  for (const it of items) {
    const li = el("li");
    li.append(el("span", "n", String(it.count)), el("span", "v", it.name));
    ul.append(li);
  }
}

async function showRaw(row, ev, btn) {
  const open = row.querySelector("pre.raw");
  if (open) {
    open.remove();
    return;
  }
  const pre = el("pre", "raw", "loading...");
  btn.after(pre);
  try {
    const r = await fetch("/api/raw/" + encodeURIComponent(ev.raw_id));
    const text = await r.text();
    let out = text;
    try { out = JSON.stringify(JSON.parse(text), null, 2); } catch (e) { /* show as received */ }
    pre.textContent = out;
  } catch (e) {
    pre.textContent = "could not load the raw payload";
  }
}

function installed(inv) {
  const box = el("div", "installed");
  const parts = [
    ["MCP", (inv.mcp || []).map((m) => m.name)],
    ["Skills", (inv.skills || []).map((k) => k.name)],
    ["Plugins", inv.plugins || []],
    ["Hooks", inv.hook_events || []],
  ];
  box.append(el("b", "", "Installed "));
  for (const [label, names] of parts) {
    box.append(el("span", "", label + ": " + (names.length ? names.join(", ") : "none") + "   "));
  }
  return box;
}

function renderTimeline(sessions) {
  const box = $("timeline");
  box.replaceChildren();
  if (!sessions.length) {
    box.append(el("p", "empty", "No events on this day."));
    return;
  }
  for (const s of sessions) {
    const sec = el("div", "session");
    const h = el("h3", "", s.id || "(no session id)");
    h.append(el("span", "", "  " + clock(s.start) + " to " + clock(s.end) + "  " + s.cwd));
    sec.append(h);
    if (s.inventory) sec.append(installed(s.inventory));
    for (const ev of s.events) {
      const wrap = el("div");
      const btn = el("button", "row" + (ev.phase === "failed" ? " failed" : ""));
      btn.type = "button";
      const kind = ev.kind + (ev.phase === "before" ? " (started)" : ev.phase === "failed" ? " (failed)" : "");
      btn.append(el("span", "time", clock(ev.ts)), el("span", "kind", kind), el("span", "target", ev.target));
      btn.title = ev.target;
      btn.addEventListener("click", () => showRaw(wrap, ev, btn));
      wrap.append(btn);
      sec.append(wrap);
    }
    box.append(sec);
  }
}

async function load() {
  const date = $("date").value;
  $("msg").textContent = "loading...";
  try {
    const r = await fetch("/api/day?date=" + encodeURIComponent(date));
    if (!r.ok) throw new Error(r.status + " " + (await r.text()));
    const d = await r.json();
    renderCounts(d.counts);
    renderTimeline(d.sessions);
    renderList("domains", d.domains);
    renderList("files", d.files_written);
    renderList("changed", d.files_changed);
    renderList("mcp", d.mcp);
    $("msg").textContent = "";
  } catch (e) {
    $("msg").textContent = "Could not load: " + e.message;
  }
}

$("date").value = localDate(new Date());
$("date").addEventListener("change", load);
$("today").addEventListener("click", () => {
  $("date").value = localDate(new Date());
  load();
});
load();

// "recording" dot: green while /api/status answers, grey otherwise.
function ago(ts) {
  const t = new Date(ts);
  if (isNaN(t)) return "";
  const min = Math.floor((Date.now() - t.getTime()) / 60000);
  if (min < 1) return "just now";
  if (min < 60) return min + " min ago";
  if (min < 1440) return Math.floor(min / 60) + " h ago";
  return Math.floor(min / 1440) + " d ago";
}

async function pollStatus() {
  const dot = $("dot"), text = $("recText");
  try {
    const r = await fetch("/api/status", { cache: "no-store" });
    if (!r.ok) throw new Error(String(r.status));
    const s = await r.json();
    dot.className = "on";
    text.textContent = "recording" + (s.last_event ? ", last event " + ago(s.last_event) : ", no events yet");
  } catch (e) {
    dot.className = "";
    text.textContent = "not recording";
  }
}
pollStatus();
setInterval(pollStatus, 10000);

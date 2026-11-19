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

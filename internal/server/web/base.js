"use strict";
// Helpers, icons, formats, the parts every page shares, the recording line and what wrapped.js expects.
const $ = (i) => document.getElementById(i);
const NS = "http://www.w3.org/2000/svg";
const el = (t, c, v) => { const n = document.createElement(t); if (c) n.className = c; if (v != null) n.textContent = v; return n; };
const sv = (t, a) => { const n = document.createElementNS(NS, t); for (const k in a) n.setAttribute(k, a[k]); return n; };
const plural = (n, w, many) => n.toLocaleString("en") + " " + (n === 1 ? w : many || w + "s");
const clamp = (v, a, b) => Math.max(a, Math.min(b, v));
const reduced = matchMedia("(prefers-reduced-motion: reduce)").matches;
const ICON = {
  now: "M3 12h4l3 8l4-16l3 8h4", timeline: "M4 18l6-8l5 4l5-8", projects: "M12 13v7M12 13L5 9M12 13l7-4M12 13V5M5 8a1.5 1.5 0 1 0 0-.01M19 8a1.5 1.5 0 1 0 0-.01M12 4a1.5 1.5 0 1 0 0-.01",
  sessions: "M13 6h8M13 18h8M3 4h6v5H3zM3 15h6v5H3z", agents: "M5 8h14v11H5zM12 8V4M9 13h.01M15 13h.01", models: "M6 6h12v12H6zM10 10h4v4h-4zM3 10h3M3 14h3M18 10h3M18 14h3M10 3v3M14 3v3M10 18v3M14 18v3",
  sites: "M12 3a9 9 0 1 0 0 18a9 9 0 0 0 0-18M3 12h18M12 3c-5 5-5 13 0 18M12 3c5 5 5 13 0 18", files: "M14 3H7a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2V8zM14 3v5h5",
  wrapped: "M12 3a9 9 0 1 0 0 18a9 9 0 0 0 0-18M10 8.5v7l6-3.5z", data: "M4 6c0-4 16-4 16 0s-16 4-16 0v12c0 4 16 4 16 0V6M4 12c0 4 16 4 16 0",
  folder: "M5 4h4l3 3h7a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2", chat: "M4 5h16v11H10l-5 4v-4H4z", down: "M6 9l6 6l6-6", x: "M6 6l12 12M18 6L6 18", back: "M15 6l-6 6l6 6", next: "M9 6l6 6l-6 6", home: "M4 11l8-7l8 7v9h-5v-6h-6v6H4z", play: "M8 5v14l11-7z", calendar: "M4 6h16v14H4zM4 10h16M9 3v5M15 3v5", look: "M5 21V4M5 4h13l-3 4.5L18 13H5", tools: "M9 3v5M15 3v5M6 8h12v3a6 6 0 0 1-12 0zM12 17v4", alert: "M12 4L2.8 20h18.4zM12 10v4.5M12 17.3v.1", fresh: "M12 3v5M12 16v5M3 12h5M16 12h5M6 6l3 3M15 15l3 3M18 6l-3 3M9 15l-3 3", loop: "M4 11a8 8 0 0 1 14-4l2 2M20 4v5h-5M20 13a8 8 0 0 1-14 4l-2-2M4 20v-5h5",
};
const icon = (n) => { const s = sv("svg", { viewBox: "0 0 24 24", "aria-hidden": "true" }); s.setAttribute("class", "ic"); s.append(sv("path", { d: ICON[n] })); return s; };

const rng = (a) => () => { a |= 0; a = a + 0x6D2B79F5 | 0; let t = Math.imul(a ^ a >>> 15, 1 | a); t = t + Math.imul(t ^ t >>> 7, 61 | t) ^ t; return ((t ^ t >>> 14) >>> 0) / 4294967296; };
const ago = (m) => m < 1 ? "just now" : m < 60 ? Math.round(m) + " min ago" : m < 1440 ? Math.round(m / 60) + " h ago" : plural(Math.round(m / 1440), "day") + " ago";
const dur = (m) => m < 60 ? Math.round(m) + " min" : Math.floor(m / 60) + " h " + Math.round(m % 60) + " min";
const money = (v) => v == null ? "Not recorded" : "$" + (v >= 100 ? Math.round(v).toLocaleString("en") : v.toFixed(2)), whole = (v) => Math.round(v).toLocaleString("en"), secs = (v) => (v / 1000).toFixed(1) + " s";
const short = (v) => v >= 1e9 ? (v / 1e9).toFixed(1) + "B" : v >= 1e6 ? (v / 1e6).toFixed(v < 1e7 ? 1 : 0) + "M" : v >= 1e3 ? (v / 1e3).toFixed(v < 1e4 ? 1 : 0) + "k" : whole(v);
const axMoney = (v) => "$" + (v < 10 && v % 1 ? v.toFixed(v < 1 ? 2 : 1) : whole(v)), axCount = (v) => v % 1 ? "" : short(v);
/* ---------- parts the other pages share ---------- */
const inSpan = (s) => { const { from, to } = period(); return s.t >= from * 60 && (to === HOURS || s.t < to * 60); };
// A chat or subagent counts when its last activity is in the period, or any step or message of it is.
const activeIn = (o) => inSpan({ t: nowMin() - o.ago }) || o.steps.some(inSpan) || !!o.asks && o.asks.some(inSpan);
function PERIOD() {
  const { key } = period(); if (key === "all") return "since " + FIRSTDAY; if (key === "today") return "today";
  if (key !== "custom") return "in the " + PRESETS[key][0].toLowerCase(); const d = dates(); return (d.one ? "on " : "from ") + d.text;
}
const clock = (t) => { const d = stamp(0); d.setMinutes(Math.floor(t)); return String(d.getHours()).padStart(2, "0") + ":" + String(d.getMinutes()).padStart(2, "0"); }, dayOf = (t) => Math.floor(t / 1440), dayName = (d) => d === LASTDAY ? "Today" : d === LASTDAY - 1 ? "Yesterday" : dd(stamp(d * 24));
const took = (ms) => ms < 1000 ? Math.round(ms) + " ms" : ms < 60000 ? (ms / 1000).toFixed(1) + " s" : dur(ms / 60000);
const openChatPage = (c) => location.hash = "session/" + encodeURIComponent(c.id);
function pageTop(title, ...side) { const g = el("div", "page"), h = el("div", "top"); h.append(el("h1", "", title), ...side); g.append(h); $("other").replaceChildren(g); return g; }
function cellsPane(title, rows, o = {}) { const w = el("div", "cells" + (rows.length === 5 ? " five" : rows.length === 3 ? " three" : "")); for (const [n, v, note, more] of rows) { const c = el("div", "cell"); c.append(el("h3", "", n), bigNum(v, note || "")); if (more) c.append(more); w.append(c); } return pane(title, [w], { cls: "flush", ...o }); }
// cols: [heading, class, what to show]. The first column holds the button, so rows work with a keyboard.
function grid(cols, rows, open, sideways) {
  const w = el("div", "tablebox"), t = el("table"), hd = el("thead"), bd = el("tbody"), th = el("tr"); for (const [n, c] of cols) th.append(el("th", c, n)); hd.append(th);
  for (const x of rows) { const r = el("tr"); cols.forEach(([, c, f], i) => { const d = el("td", c); let v = f(x); if (!i && open) { const b = el("button", "tr"); b.append(v); b.onclick = (e) => { e.stopPropagation(); open(x, b); }; r.onclick = () => open(x, b); v = b; } d.append(v); r.append(d); }); if (!open) r.className = "still"; bd.append(r); }
  t.append(hd, bd); w.append(t); return w;
}
const two = (a, b) => { const s = el("span"); s.append(el("span", "tr blk", a), el("small", "tr blk", b)); return s; };
const tag = (t, c) => el("span", "tag " + (c || ""), t);
const more = new Set();
function limited(key, rows, n, noun) { if (more.has(key) || rows.length <= n) return rows; const b = el("button", "btn", `Show ${(rows.length - n).toLocaleString("en")} more ${noun}`), w = el("div", "morebox"); b.onclick = () => { const o = openView(), y = o.scrollTop; more.add(key); route(); o.scrollTop = y; }; w.append(b); return [...rows.slice(0, n), w]; }
const barOf = (n, max, cls) => { const w = el("span", "hbar"), i = el("i", cls || ""); i.style.width = Math.max(2, n / max * 100) + "%"; w.append(i); return w; };
const VERB = { w: "Wrote ", r: "Read ", mcp: "Used ", skill: "Skill ", other: "Used " };
const flagMark = (f) => { const s = el("span", "flagm " + RULES[f.rule][0]); s.append(icon(KIND[RULES[f.rule][0]][1])); s.title = RULES[f.rule][1]; return s; };
function stepText(l, command) {
  const s = l[0], t = el("span", "tr"), n = l.length; t.title = "";
  if (s.f) { const names = [...new Set(l.map((x) => x.file.name))]; t.append(VERB[l.some((x) => x.k === "w") ? "w" : "r"], names.length > 1 ? names.length + " files in " : "", el("code", "", names.length > 1 ? s.f.name : s.f.name + "/" + names[0])); if (n > names.length) t.append(el("span", "mu", `  ${n} times`)); }
  else if (s.k === "shell") { t.append(el("code", "", command || s.text)); if (n > 1) t.append(el("span", "mu", `  ${n} times`)); }
  else if (s.k === "web") { t.append(s.q ? "Searched " : "Opened ", el("code", "", s.q || s.site)); if (n > 1) t.append(el("span", "mu", `  ${n} pages`)); }
  else if (s.search) { t.append("Searched files for ", el("code", "", s.text)); if (n > 1) t.append(el("span", "mu", `  ${n} times`)); }
  else if (s.tool) { t.append(VERB[s.k], el("code", "", s.call ? s.tool + " " + s.call : s.tool)); if (n > 1) t.append(el("span", "mu", `  ${n} times`)); }
  else t.append(VERB[s.k], el("code", "", s.text));
  t.title = t.textContent; return t;
}
const same = (a, b) => a.c === b.c && a.sub === b.sub && a.flag === b.flag && (a.f ? a.f === b.f : a.k === b.k && !a.f && !b.f && (a.text || a.q || a.site || a.tool + a.call) === (b.text || b.q || b.site || b.tool + b.call));
const bundle = (steps) => { const out = []; for (const s of steps) { const l = out[out.length - 1]; if (l && same(l[0], s)) l.push(s); else out.push([s]); } return out; };
function stepRow(l, long, command) {
  const s = l[0], bad = l.filter((x) => x.fail).length, r = el("div", "step"), k = l.some((x) => x.k === "w") ? "w" : s.k; r.append(el("time", "", clock(s.t)), el("i", "mk " + k), stepText(l, command)); const e = el("span", "end");
  if (bad) e.append(el("span", "fail", bad === l.length ? "failed" : bad + " failed")); if (s.flag) { const b = el("button", "flagb"); b.append(flagMark(s.flag), RULES[s.flag.rule][1]); b.onclick = () => { closePanel(); foundPanel(s.flag); opener = b; }; e.append(b); } if (l.some((x) => x.ms != null)) e.append(el("span", "mu", took(add(l, (x) => x.ms || 0)))); r.append(e); if (!PRES) opens(r, l); return r;
}
// A step opens the right panel with everything recorded about it.
function opens(r, l) {
  r.classList.add("go"); r.tabIndex = 0; r.setAttribute("role", "button");
  r.onclick = (e) => { if (e.target.closest("button")) return; closePanel(); stepPanel(l); opener = r; };
  r.onkeydown = (e) => { if ((e.key === "Enter" || e.key === " ") && e.target === r) { e.preventDefault(); r.onclick(e); } };
}

/* ---------- the recording line ---------- */
let answering = false, lastEvent = "";
function renderRec() {
  $("dot").className = answering ? "on" : "";
  $("recLabel").textContent = answering ? "Recording" : "Not recording";
  const age = lastEvent ? Math.max(0, (Date.now() - Date.parse(lastEvent)) / 60000) : 0;
  $("recText").textContent = !answering ? "no answer" : !lastEvent ? "no events yet" : age < 1 ? "just now" : ago(age);
}
async function pollStatus() {
  try {
    const r = await fetch("/api/status", { cache: "no-store" });
    if (!r.ok) throw new Error(String(r.status));
    lastEvent = (await r.json()).last_event || "";
    answering = true;
  } catch (e) {
    answering = false;
  }
  renderRec();
}
pollStatus();
setInterval(pollStatus, 10000);

/* ---------- what wrapped.js expects ---------- */
window.Garret = {
  views: {}, pres: false, $, el,
  svg: (tag, attrs) => sv(tag, attrs || {}),
  api: async (url) => {
    const r = await fetch(url, { cache: "no-store" });
    if (!r.ok) throw new Error(r.status + " " + (await r.text()).trim());
    return r.json();
  },
  // "2h 14m", "6m", "4m 55s" (seconds only when asked), "40s".
  dur: (ms, withSeconds) => {
    const s = Math.max(0, Math.round(ms / 1000));
    const h = Math.floor(s / 3600), m = Math.floor((s % 3600) / 60), sec = s % 60;
    if (h > 0) return h + "h " + m + "m";
    if (m > 0) return m + "m" + (withSeconds && sec ? " " + sec + "s" : "");
    return sec + "s";
  },
  money: (n) => "US$" + n.toFixed(2),
  // claude-opus-5-5 becomes "Opus 5.5". Anything that does not fit stays as it is.
  modelShort: (id) => {
    if (!id) return "";
    const parts = id.replace(/^claude-/, "").replace(/-\d{8}$/, "").split("-");
    const fam = parts[0], ver = parts.slice(1);
    if (!/^[a-z]+$/.test(fam) || !ver.length || !ver.every((p) => /^\d+$/.test(p))) return id;
    return fam.charAt(0).toUpperCase() + fam.slice(1) + " " + ver.join(".");
  },
  family: (id) => {
    const m = /opus|sonnet|haiku/.exec(String(id || "").toLowerCase());
    return m ? m[0] : "other";
  },
  empty: (text) => el("p", "empty", text),
};

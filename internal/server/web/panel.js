"use strict";
/* ---------- right panel ---------- */
let opener = null;
function openPanel(title, lines, fill) {
  const p = $("panel"), h = el("header"), x = el("button", "iconbtn"), b = el("div", "body"); x.setAttribute("aria-label", "Close"); x.append(icon("x"));
  x.onclick = () => { const o = opener; clear(); if (o && o.isConnected) o.focus(); }; h.append(el("h2", "", title), x, ...lines.map((l) => el("p", "", l))); fill(b); p.replaceChildren(h, b); p.hidden = false; $("stage").classList.add("haspanel");
}
function closePanel() { $("panel").hidden = true; $("stage").classList.remove("haspanel"); document.querySelectorAll(".fcard").forEach((c) => c.setAttribute("aria-expanded", "false")); }
const facts = (b, rows) => { const d = el("dl", "facts"); for (const [v, n] of rows) { const w = el("div"); w.append(el("dt", "", n), el("dd", "", v)); d.append(w); } b.append(d); };
function item(b, mark, text, n, fn, max) {
  const i = el(fn ? "button" : "div", "item"); if (mark) i.append(el("i", "mk " + mark));
  const g = el("div", "g"); g.append(el("div", "tr", text)); g.title = text; if (max) { const bar = el("span", "b"); bar.style.width = Math.max(2, n / max * 100) + "%"; g.append(bar); }
  i.append(g, el("span", "n", typeof n === "number" ? n.toLocaleString("en") : n)); if (fn) i.onclick = fn; b.append(i); return i;
}
// Opens an agent or folder from a list: in the graph it also moves there, on the project page only the panel changes.
function go(o) { if (!$("graph").hidden) { let n = nodeOf(o); if (!n && o.type === "folder") { const c = o.p.cl; c.open = true; build(o.p); for (let i = 0; i < 160; i++) step(c); measure(c); pack(false); n = nodeOf(o); } if (n) return select(n); } show(o); }
function rest(b, n) { if (n > 0) b.append(el("p", "mu", "and " + n.toLocaleString("en") + " more")); }
function toGraph(b, o) { if (!$("graph").hidden) return; const a = el("div", "acts"), g = el("button", "btn", "Show in graph"); g.onclick = () => { pending = o; mode = "graph"; location.hash = "projects"; }; a.append(g); b.append(a); }
function show(o) {
  if (o.type === "folder") return openPanel(o.name, [o.p.name + (o.changed ? ", changed by agents" : ", only read")], (b) => {
    facts(b, [[o.calls, "Actions"], [o.files.length, "Files"], [o.agents.size, "Agents"]]); toGraph(b, o);
    b.append(el("h3", "", "Who worked here")); const who = [...o.agents].sort((x, y) => y[1] - x[1]); for (const [a, n] of who.slice(0, 10)) item(b, a.type === "sub" ? "sub" : "chat", labelOf({ type: a.type, o: a }), n, () => go(a)); rest(b, who.length - 10);
    b.append(el("h3", "", "Files")); for (const f of o.files.slice(0, 20)) item(b, f.changed ? "w" : "r", f.name, f.calls); rest(b, o.files.length - 20);
  });
  const chat = o.type === "chat", subs = chat ? o.p.subs.filter((s) => s.chat === o) : [];
  openPanel(o.name, chat ? [o.p.name + ", " + o.where + ", " + o.model, o.running ? "Running for " + dur(o.run) : o.ended ? "Ended " + ago(o.ago) : "Idle, last active " + ago(o.ago)] : [(o.task ? o.task + ", " : "") + o.model, (o.running ? "Running, started by " : "Started by ") + o.chat.name], (b) => {
    facts(b, [[o.calls.toLocaleString("en"), "Actions"], chat ? [money(costOf(o)), "Cost"] : [o.folders.size, "Folders"], chat ? [subs.length, "Subagents"] : [dur(o.dur), "Time"], ...(chat ? [] : [[money(costOf(o)), "Cost"]])]); toGraph(b, o);
    b.append(el("h3", "", "What it did, newest first")); const t = el("div", "trail");
    for (const s of o.trail) { const i = item(t, s.k, s.name, ago(s.t), s.f && (() => go(s.f))); i.querySelector(".g .tr").append(el("span", s.fail ? "fail" : "mu", "  " + plural(s.n, "action") + (s.fail ? ", " + s.fail + " failed" : ""))); } b.append(t);
    const a = el("div", "acts"), l = el("button", "btn", "See every step"); l.onclick = () => openChatPage(chat ? o : o.chat); a.append(l); b.append(a);
    if (chat) { const look = chatLook(o); if (look.length) b.append(el("h3", "", "Worth a look"), ...look.map((f) => { const r = foundRow(f, true); r.querySelector("small").textContent = clock(f.t); r.lastChild.remove(); return r; })); const by = groupBy(o.req, (r) => r.m + " " + r.who).map(([x, l]) => [x.split(" "), add(l, (r) => r.cost)]).sort((x, y) => y[1] - x[1]); b.append(el("h3", "", "What it cost since it started")); if (!by.length) b.append(el("p", "mu", "Not recorded")); for (const [[m, w], v] of by) { const i = item(b, "", whoName(w) + ", " + FAM[m], v, null, by[0][1]); i.lastChild.textContent = money(v); i.querySelector(".b").className = "b mb m-" + m; } }
    const fs = [...o.folders].sort((x, y) => y[1] - x[1]); b.append(el("h3", "", "Folders")); for (const [f, n] of fs.slice(0, 10)) item(b, f.changed ? "w" : "r", f.name, n, () => go(f)); rest(b, fs.length - 10);
    if (chat) { if (subs.length) { b.append(el("h3", "", "Subagents")); for (const s of subs.slice(0, 12)) item(b, "sub", labelOf({ type: "sub", o: s }), s.calls, () => go(s)); rest(b, subs.length - 12); } b.append(el("p", "say", plural(o.helpers, "background helper") + " also ran. Claude Code starts these itself and they did nothing you can see, so they are only counted.")); }
    else item(b, "chat", "Back to " + o.chat.name, "", () => go(o.chat));
  });
}

// One row of a list can stand for the same step done several times; each one is shown.
function stepPanel(l) {
  const s = l[0], what = s.fileStep ? (s.k === "w" ? "Wrote a file" : "Read a file") : s.search ? "File search" : s.k === "shell" ? "Command" : s.k === "web" ? (s.q ? "Web search" : "Web page") : s.k === "mcp" ? "MCP call" : s.k === "skill" ? "Skill" : "Other tools";
  openPanel(what, [s.c.name + ", " + s.c.p.name, `${dayName(dayOf(s.t))} at ${clock(s.t)}`], (b) => {
    for (const x of l.slice(0, 20)) {
      if (l.length > 1) b.append(el("h3", "", clock(x.t)));
      const text = x.fileStep ? x.path : x.search ? x.raw : x.k === "shell" ? x.raw : x.k === "web" ? x.rawq || x.url || x.site : x.k === "mcp" ? x.tool + " " + x.call : x.k === "skill" ? x.tool : x.raw || x.text;
      const dir = x.fileStep ? x.path.replace(/[\\/][^\\/]*$/, "") : x.search && x.path ? x.path : x.c.p.path;
      b.append(el("p", "full", text || "Not recorded"));
      facts(b, [[x.ok === false ? "Failed" : x.ok === true ? "Worked" : "Not recorded", "Result"], [x.ms == null ? "Not recorded" : took(x.ms), "Time taken"]]);
      b.append(el("h3", "", "Folder"), el("p", "full", dir || "Not recorded"));
      const a = el("div", "acts"), btn = el("button", "btn", "Show the raw record"); a.append(btn); b.append(a);
      btn.onclick = async () => {
        const open = a.nextElementSibling;
        if (open && open.classList.contains("raw")) return open.remove();
        const pre = el("pre", "raw", "Loading..."); a.after(pre);
        try {
          const r = await fetch("/api/raw/" + encodeURIComponent(x.id), { cache: "no-store" });
          if (!r.ok) throw new Error(String(r.status));
          let out = await r.text();
          try { out = JSON.stringify(JSON.parse(out), null, 2); } catch (e) { /* shown as received */ }
          pre.textContent = out;
        } catch (e) { pre.textContent = "Could not load the raw record."; }
      };
    }
    rest(b, l.length - 20);
  });
}

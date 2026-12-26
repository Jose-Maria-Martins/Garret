"use strict";
// The project page and the list of projects.
/* ---------- project page ---------- */
const status = (c) => { const s = el("span", "st" + (c.running ? " on" : "")); s.append(el("i"), stateOf(c)); return s; };
let shownProject = null;
function projectPage(p) {
  shownProject = p; const box = $("project"), g = el("div", "page"); closePanel();
  const back = el("button", "crumb"); back.append(icon("back"), "Projects"); back.onclick = () => location.hash = "projects";
  const strip = el("div", "strip"); strip.append(el("h1", "", p.name));
  const nums = el("div", "cells"); for (const k of ["act", "cost", "edit", "fail"]) { const c = el("div", "cell"), h = el("h3", "", METRICS[k][0]); h.title = METRICS[k][4]; c.append(h, ...metric(k, [p], 52, true)); nums.append(c); }
  const meta = el("div", "meta"), act = el("span"), run = p.chats.filter((c) => c.running).length; act.append(el("i", "lv")); act.append(run ? plural(run, "chat") + " running" : "Last active " + ago(p.last)); if (!run) act.firstChild.remove(); meta.append(p.scratch ? el("span", "", "No folder of its own") : el("code", "", p.path), act, el("span", "", plural(p.chats.length, "chat") + " since " + FIRSTDAY));
  const flow = el("div", "flow" + (p.running ? " live" : "")), svg = sv("svg", { "aria-hidden": "true" }), inn = el("div", "col"), out = el("div", "col"), core = el("button", "core"), cc = el("canvas");
  core.setAttribute("aria-label", "Show " + p.name + " in the graph"); core.onclick = () => { pending = p; mode = "graph"; location.hash = "projects"; }; core.append(cc);
  inn.append(el("h2", "", "What went in")); out.append(el("h2", "", "What it touched"));
  const cards = [], card = (col, dir, name, n, small, list) => { const b = el("button", "fcard"), t = el("div", "t"); t.append(el("span", "", name), el("b", "", n.toLocaleString("en"))); b.append(t, ...small.map((s) => el("small", "tr", s))); b.setAttribute("aria-expanded", "false"); b.onclick = () => { if (b.getAttribute("aria-expanded") === "true") return clear(); closePanel(); list(); opener = b; b.setAttribute("aria-expanded", "true"); requestAnimationFrame(wire); }; b.onmouseenter = b.onfocus = () => lines(b, true); b.onmouseleave = b.onblur = () => lines(b, false); col.append(b); cards.push({ b, dir, n, name, list }); };
  const simple = (title, note, rows, mark) => () => openPanel(title, [note], (b) => { b.append(el("h3", "", "Most used first")); const m = rows[0] ? rows[0][1] : 1; for (const [x, n] of rows.slice(0, 30)) item(b, mark, x, n, null, m); rest(b, rows.length - 30); if (!rows.length) b.append(el("p", "say", "None in this project.")); });
  card(inn, "in", "Sessions", p.chats.length, [run ? run + " running now" : "none running"], () => openPanel("Sessions", [p.name], (b) => { b.append(el("h3", "", "Newest first")); const l = byTime(p); for (const c of l.slice(0, 30)) item(b, "chat", c.name, ago(c.ago), () => show(c)); rest(b, l.length - 30); }));
  card(inn, "in", "Subagents", p.subs.length, ["and " + plural(p.helpers, "background helper")], () => openPanel("Subagents", [p.name], (b) => { const k = new Map(); for (const s of p.subs) k.set(s.name, (k.get(s.name) || []).concat(s)); for (const [t, l] of [...k].sort((x, y) => y[1].length - x[1].length)) { b.append(el("h3", "", t + ", " + l.length)); for (const s of l.slice(0, 6)) item(b, "sub", s.task || s.name, s.calls, () => show(s)); rest(b, l.length - 6); } b.append(el("p", "say", plural(p.helpers, "background helper") + " also ran. Claude Code starts these itself and they made no tool calls, so they are only counted.")); }));
  card(inn, "in", "Prompts", p.prompts, ["last one " + ago(p.last)], () => openPanel("Prompts", [p.name], (b) => { b.append(el("h3", "", "Newest first")); const l = p.chats.flatMap((c) => c.asks).filter((a) => a.real).sort((x, y) => y.t - x.t); for (const a of l.slice(0, 14)) item(b, "prompt", a.text, ago(stepAgo(a)), () => openChatPage(a.c)); rest(b, l.length - 14); }));
  const two = (r) => r.length ? r.slice(0, 2).map((x) => x[0]).join(", ") : "none";
  const changed = p.folders.reduce((n, f) => n + f.files.filter((x) => x.changed).length, 0), nfiles = p.folders.reduce((n, f) => n + f.files.length, 0);
  card(out, "out", "Files", nfiles, [`in ${plural(p.folders.length, "folder")}, ${changed} changed`], () => openPanel("Folders and files", [`${plural(nfiles, "file")} in ${plural(p.folders.length, "folder")}. Pick a folder to see its files.`], (b) => { b.append(el("h3", "", "Most used first")); for (const f of p.folders.slice(0, 40)) item(b, f.changed ? "w" : "r", f.name, f.calls, () => show(f)); rest(b, p.folders.length - 40); }));
  card(out, "out", "Commands", p.cmds.reduce((n, x) => n + x[1], 0), [two(p.cmds)], simple("Commands", "Grouped by program", p.cmds, "shell"));
  card(out, "out", "Sites", p.sites.length, [two(p.sites)], simple("Sites", "Pages fetched, by site", p.sites, "web"));
  card(out, "out", "MCP servers", p.mcps.length, [two(p.mcps)], simple("MCP servers", "Calls, by server", p.mcps, "mcp"));
  flow.append(svg, inn, core, out);
  function lines(b, on) { const c = cards.find((x) => x.b === b); if (c.path) c.path.classList.toggle("on", on); }
  // Branches from each card to the project, thicker for bigger counts.
  function wire() {
    if (!flow.isConnected) return; const F = flow.getBoundingClientRect(), C = core.getBoundingClientRect(), R = C.width / 2, cx = C.left - F.left + R, cy = C.top - F.top + C.height / 2; svg.replaceChildren(); if (innerWidth <= 760) return mini(cc, p);
    for (const dir of ["in", "out"]) { const L = cards.filter((c) => c.dir === dir); L.forEach((c, i) => { const b = c.b.getBoundingClientRect(), s = dir === "in" ? -1 : 1, x0 = (dir === "in" ? b.right : b.left) - F.left, y0 = b.top - F.top + b.height / 2, an = (i - (L.length - 1) / 2) * .3, x1 = cx + s * Math.cos(an) * (R - 3), y1 = cy + Math.sin(an) * R, m = (x0 + x1) / 2, d = dir === "in" ? `M${x0} ${y0}C${m} ${y0} ${m} ${y1} ${x1} ${y1}` : `M${x1} ${y1}C${m} ${y1} ${m} ${y0} ${x0} ${y0}`; if (!c.n) return; c.path = sv("path", { d, "stroke-width": clamp(1 + Math.log10(c.n) * 1.7, 1.2, 7).toFixed(1) }); const q = sv("path", { d, class: "pulse", pathLength: 220 }); svg.append(c.path, q); }); }
    mini(cc, p);
  }
  const tb = el("div", "tablebox"), t = el("table"), th = el("tr");
  for (const [n, c] of [["Status", ""], ["Session", ""], ["Model", "opt"], ["Subagents", "r opt"], ["Actions", "r opt"], ["Cost", "r"], ["Working time", "r opt"], ["Last active", "r"]]) th.append(el("th", c, n)); const hd = el("thead"), bd = el("tbody"); hd.append(th);
  for (const c of byTime(p).slice(0, 8)) { const r = el("tr"), a = el("td"), b = el("td", "wide"), n = el("button", "tr", c.name); a.append(status(c)); b.append(n); n.onclick = (e) => { e.stopPropagation(); closePanel(); show(c); opener = n; }; r.onclick = n.onclick; r.append(a, b, el("td", "opt", c.model), el("td", "r opt", p.subs.filter((s) => s.chat === c).length), el("td", "r opt", c.calls.toLocaleString("en")), el("td", "r", money(costOf(c))), el("td", "r opt", dur(c.dur)), el("td", "r", ago(c.ago))); bd.append(r); }
  t.append(hd, bd); tb.append(t);
  const opens = (name) => () => { closePanel(); cards.find((c) => c.name === name).list(); }, map = el("button", "btn", "Open in graph"); map.onclick = core.onclick;
  // A short list in a panel: rows are [mark, text, number, function, number as text].
  const brief = (title, rows, to, side) => { const w = el("div"); for (const [mk, x, n, fn, txt, cls] of rows) { const i = item(w, mk, x, n, fn, rows[0][2]); if (txt) i.lastChild.textContent = txt; if (cls) i.querySelector(".b").className = "b mb " + cls; } return pane(title, rows.length ? [...w.children] : [el("p", "mu", title === "Cost" ? "Not recorded" : "None in this project.")], { cls: "list", note: "Since " + FIRSTDAY, side, to: rows.length ? to : null }); };
  const right = el("div", "stack"), lower = el("div", "split"), money1 = groupBy(p.req, (r) => r.m).map(([m, l]) => [m, add(l, (r) => r.cost)]).sort((x, y) => y[1] - x[1]), chats1 = groupBy(p.req, (r) => r.c).map(([c, l]) => [c, add(l, (r) => r.cost)]).sort((x, y) => y[1] - x[1]);
  right.append(brief("Folders", p.folders.slice(0, 5).map((f) => [f.changed ? "w" : "r", f.name, f.calls, () => { closePanel(); show(f); }]), ["all folders and files", opens("Files")]),
    brief("Cost", pCut === "chat" ? chats1.slice(0, 6).map(([c, v]) => ["", c.name, v, () => { closePanel(); show(c); }, money(v), "one"]) : money1.map(([m, v]) => ["", FAM[m], v, null, money(v), "m-" + m]), ["the Models page", () => location.hash = "models"], pickSeg("Cost by", [["model", "Model"], ["chat", "Chat"]], pCut, (v) => { pCut = v; })),
    brief("Sites", p.sites.slice(0, 4).map(([x, n]) => ["web", x, n]), ["all sites", opens("Sites")]));
  lower.append(pane("Recent sessions", [tb], { cls: "flush", note: p.chats.length > 8 ? "8 of " + p.chats.length : "", to: ["all sessions", opens("Sessions")] }), right);
  g.append(back, strip, meta, pane("Activity", [nums], { cls: "flush", side: periodPick(), mt: true }), pane("What went in and what it touched", [flow], { cls: "flush", note: "Since " + FIRSTDAY, side: map, mt: true }), lower); box.replaceChildren(g); box.scrollTop = 0;
  if (projectPage.ro) projectPage.ro.disconnect(); (projectPage.ro = new ResizeObserver(wire)).observe(flow); wire();
}
const byTime = (p) => p.chats.slice().sort((a, b) => a.ago - b.ago);
// The project's own cluster, small and without names, in the middle of the flow.
function mini(cc, p, plain) {
  const b = cc.getBoundingClientRect(), d = devicePixelRatio || 1, s = b.width; if (!s) return; cc.width = cc.height = s * d; const g = cc.getContext("2d"); g.scale(d, d);
  // A build of its own: the graph's cluster holds only the period, this picture shows the whole project.
  let c = p.mini; if (!c) { c = p.mini = build(p, true); for (let i = 0; i < 260; i++) step(c); c.alpha = 0; }
  const xs = c.nodes.map((n) => n.x), ys = c.nodes.map((n) => n.y), mx = (Math.min(...xs) + Math.max(...xs)) / 2, my = (Math.min(...ys) + Math.max(...ys)) / 2, k = Math.min(1.6, (s / 2 - (plain ? 8 : 26)) / Math.max(1, ...c.nodes.map((n) => Math.hypot(n.x - mx, n.y - my)))), at = (n) => [s / 2 + (n.x - mx) * k, s / 2 + (n.y - my) * k];
  if (!plain) { g.beginPath(); g.arc(s / 2, s / 2, s / 2 - 1, 0, 7); g.fillStyle = col.raise; g.fill(); g.strokeStyle = col.branch; g.lineWidth = 1.5; g.stroke(); }
  drawLinks(g, c, at, k, () => ({ a: 1 }), 0); for (const n of c.nodes) { const [x, y] = at(n); dot(g, n, x, y, Math.max(2, n.r * Math.pow(k, .85)), 0); }
}

/* ---------- list view, sidebar, search ---------- */
function listPage() {
  const g = el("div", "page"), top = el("div", "strip"), seg = el("div", "seg"), a = el("button", "", "Graph"), b = el("button", "", "List"); a.onclick = () => setMode("graph"); a.setAttribute("aria-pressed", "false"); b.setAttribute("aria-pressed", "true"); seg.append(a, b); const h = el("h1", "", "Projects"); top.append(h, seg); g.append(top);
  const t = el("table"), th = el("tr"), hd = el("thead"), bd = el("tbody"), w = el("div", "tablebox"); for (const [n, c] of [["Project", ""], ["Sessions", "r"], ["Subagents", "r opt"], ["Folders", "r"], ["Actions", "r"], ["Last active", "r"]]) th.append(el("th", c, n)); hd.append(th);
  for (const p of PROJ.slice().sort((x, y) => x.last - y.last)) { const r = el("tr"), c = el("td", "wide"), n = el("button", "tr", p.name); n.onclick = r.onclick = () => location.hash = "project/" + encodeURIComponent(p.slug); c.append(n); r.append(c, el("td", "r", p.chats.length), el("td", "r opt", p.subs.length), el("td", "r", p.folders.length), el("td", "r", p.calls.toLocaleString("en")), el("td", "r", p.running ? "Running now" : ago(p.last))); bd.append(r); }
  t.append(hd, bd); w.append(t); g.append(PROJ.length ? w : el("p", "foot", "Nothing recorded yet.")); $("list").replaceChildren(g);
}

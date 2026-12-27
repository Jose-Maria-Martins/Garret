"use strict";
// The sidebar, search, the routes and the switches. Loaded last: it starts the app.
let mode = "graph"; const setMode = (m) => { mode = m; route(); };
const NAV = [["Live", [["now", "Now"], ["timeline", "Timeline"]]], ["Explore", [["projects", "Projects"], ["sessions", "Sessions"], ["models", "Models"], ["toolbox", "Toolbox"], ["sites", "Sites"], ["files", "Files"]]], ["Settings", [["data", "Data"]]]];
// Pages without a group of their own: Home sits on top, Wrapped is played from Home.
const MORE = [["home", "Home"], ["look", "Worth a look"], ["wrapped", "Wrapped"]], shut = new Set();
function sidebar(cur) {
  const box = $("navs"); box.replaceChildren();
  const group = (name, rows, cls) => { const g = el("div", "grp " + (cls || "")), h = el("button", "", name); h.prepend(icon("down")); h.setAttribute("aria-expanded", String(!shut.has(name))); h.onclick = () => { shut.has(name) ? shut.delete(name) : shut.add(name); sidebar(cur); }; g.append(h); if (!shut.has(name) || $("shell").classList.contains("slim")) g.append(...rows); box.append(g); };
  const row = (ic, text, fn, on, live) => { const b = el("button", "nav"); b.append(icon(ic), el("span", "tr", text)); b.title = text; if (live) b.append(el("i", "lv")); if (on) b.setAttribute("aria-current", "page"); b.onclick = () => { $("shell").classList.remove("menu"); fn(); }; return b; };
  const ps = PROJ.slice().sort((a, b) => a.last - b.last), cs = PROJ.flatMap((p) => p.chats).sort((a, b) => a.ago - b.ago);
  const first = el("div", "grp"); first.append(row("home", "Home", () => location.hash = "home", cur === "home")); const lk = row("look", "Worth a look", () => location.hash = "look", cur === "look"), red = Toolbox.redNow().red.length, nf = openFound().length + red; if (nf) { const n = el("b", "count", nf); n.title = "In the last 7 days" + (red ? ", and files with warning signs" : ""); lk.append(n); } first.append(lk); box.append(first);
  group("Recents", [...ps.slice(0, 3).map((p) => row("projects", p.name, () => location.hash = "project/" + encodeURIComponent(p.slug), cur === "project/" + p.slug, p.running)), ...cs.slice(0, 3).map((c) => row("chat", c.name, () => openChatPage(c), cur === "session/" + c.id, c.running))], "recents");
  for (const [name, l] of NAV) group(name, l.map(([id, t]) => row(id, t, () => { if (id === "projects") { mode = "graph"; if (location.hash === "#projects") return route(); } location.hash = id; }, cur === id || (id === "sessions" && cur.startsWith("session/") && !cs.slice(0, 3).some((c) => cur === "session/" + c.id)) || (id === "projects" && cur.startsWith("project/") && !ps.slice(0, 3).some((p) => cur === "project/" + p.slug)))));
}
function openChat(c) { pending = c; if (location.hash === "#projects" && mode === "graph") return arrive(); mode = "graph"; location.hash === "#projects" ? route() : location.hash = "projects"; }
function setSlim(s) { $("shell").classList.toggle("slim", s); const t = (s ? "Expand" : "Collapse") + " sidebar"; $("fold").title = t; $("fold").setAttribute("aria-label", t); sidebar(here); }
$("fold").onclick = () => { const s = !$("shell").classList.contains("slim"); setSlim(s); try { localStorage.setItem("garret.sidebar", s ? "slim" : "wide"); } catch (e) { /* not remembered */ } };
$("burger").onclick = (e) => { e.stopPropagation(); $("shell").classList.add("menu"); };
$("stage").addEventListener("click", () => $("shell").classList.remove("menu"), true);

const pal = $("pal"), palq = $("palq"); let found = [], at = 0;
function search() {
  const q = palq.value.trim().toLowerCase(), all = [];
  for (const p of PROJ) { all.push(["projects", p.name, "Project", () => location.hash = "project/" + encodeURIComponent(p.slug), 0]); for (const c of p.chats) all.push(["chat", c.name, p.name, () => openChatPage(c), 1]); for (const f of p.folders) all.push(["folder", f.name, p.name, () => openChat(f), 2]); }
  for (const t of TOOLS) all.push(["toolbox", t.name, t.k === "mcp" ? "MCP server" : "Skill", () => toolboxPage.open(t.k + ":" + t.raw), 2]); for (const x of new Set(STEPS.map((q) => q.site).filter(Boolean))) all.push(["sites", x, "Site", () => location.hash = "sites", 3]);
  for (const [, l] of [["", MORE], ...NAV]) for (const [id, t] of l) all.push([id, t, "Page", () => location.hash = id, 0]);
  found = (q ? all.filter((x) => (x[1] + " " + x[2]).toLowerCase().includes(q)).sort((a, b) => (b[1].toLowerCase().startsWith(q) - a[1].toLowerCase().startsWith(q)) || a[4] - b[4]) : all.filter((x) => x[2] === "Project")).slice(0, 12); at = 0; results();
}
function results() {
  const u = $("pall"); u.replaceChildren(); found.forEach((x, i) => { const l = el("li"); l.id = "r" + i; l.setAttribute("role", "option"); l.setAttribute("aria-selected", i === at); l.append(icon(x[0]), el("span", "tr", x[1]), el("span", "n", x[2])); l.onclick = () => { pal.close(); x[3](); }; l.onpointermove = () => { if (at !== i) { at = i; mark(); } }; u.append(l); });
  if (!found.length) u.append(el("li", "none", "Nothing found. Try part of a project, chat, folder, tool or site name.")); mark();
}
function mark() { [...$("pall").children].forEach((l, i) => l.setAttribute("aria-selected", i === at)); palq.setAttribute("aria-activedescendant", "r" + at); const c = $("pall").children[at]; if (c) c.scrollIntoView({ block: "nearest" }); }
palq.oninput = search; palq.onkeydown = (e) => { if (e.key === "ArrowDown" || e.key === "ArrowUp") { e.preventDefault(); at = (at + (e.key === "ArrowDown" ? 1 : -1) + found.length) % Math.max(1, found.length); mark(); } else if (e.key === "Enter" && found[at]) { e.preventDefault(); pal.close(); found[at][3](); } };
pal.onclick = (e) => { if (e.target === pal) pal.close(); };
// The Wrapped story covers the page and has keys of its own.
const openPal = () => { if (pal.open || document.body.classList.contains("wr-open")) return; palq.value = ""; search(); pal.showModal(); }; $("find").onclick = openPal;
addEventListener("keydown", (e) => { if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === "k") { e.preventDefault(); openPal(); } else if (e.key === "Escape" && (pickOpen() || document.querySelector(":popover-open"))) return; else if (e.key === "Escape" && !pal.open && !$("panel").hidden) clear(); else if (e.key === "Escape") $("shell").classList.remove("menu"); });

const PAGES = { now: nowPage, look: lookPage, timeline: timelinePage, sessions: sessionsPage, toolbox: toolboxPage, sites: sitesPage, files: filesPage, data: dataPage, wrapped: wrappedPage };

/* ---------- routes and switches ---------- */
const G = window.Garret;
let here = "home", pending = null;
function arrive() {
  if (!pending) return; const o = pending; pending = null;
  // What the period does not show is looked up in everything.
  const seen = o.chats ? o.chats.some(activeIn) : o.type === "folder" ? [...o.agents.keys()].some(activeIn) : activeIn(o) && (o.type !== "sub" || activeIn(o.chat));
  if (!seen) { setPreset("all"); rebuildAll(false); sidebar(here); }
  if (o.chats) { const c = clusters.find((c) => c.p.key === o.key); if (c) fitCluster(c); return; } go(o);
}
function hashNow() { const h = location.hash.slice(1); try { return decodeURIComponent(h); } catch (e) { return h; } }
const viewId = (v) => v === "home" ? "view-home" : v;
function route() {
  // The pages the Toolbox replaced lead to it.
  if (hashNow() === "agents" || hashNow() === "tools") { toolboxPage.tab(hashNow() === "agents" ? "agents" : "all"); history.replaceState(null, "", "#toolbox"); }
  const h = hashNow() || "home", p = h.startsWith("project/") && PROJ.find((x) => x.slug === h.slice(8)), ch = h.startsWith("session/") && PROJ.flatMap((x) => x.chats).find((x) => x.id === h.slice(8)), v = p ? "project" : h === "home" || h === "models" ? h : h !== "projects" ? "other" : mode;
  shutPick(); if (h !== here) { $("other").scrollTop = 0; if (G.views.wrapped) G.views.wrapped.hide(); } here = h; $("other").setAttribute("aria-label", h); for (const s of ["graph", "list", "home", "models", "project", "other"]) $(viewId(s)).hidden = s !== v; sel = null; files = null; hover = null; closePanel(); sidebar(here);
  if (v === "graph") { if (graphStale) { graphStale = false; size(); refreshGraph(); for (const c of clusters) { c.x = c.tx; c.y = c.ty; } fitAll(true); } else if (size()) { pack(true); fitAll(true); } kick(); arrive(); } else if (v === "list") listPage(); else if (v === "project") projectPage(p); else if (v === "home") homePage(); else if (v === "models") modelsPage();
  else if (ch) sessionPage(ch); else (PAGES[h] || sessionsPage)();
}
const seg = (id, v) => { for (const b of $(id).children) b.setAttribute("aria-pressed", String(b.dataset.v === String(v) || +b.dataset.v === v)); };
const onSeg = (id, fn) => { $(id).onclick = (e) => { const b = e.target.closest("button"); if (b) { for (const x of $(id).children) x.setAttribute("aria-pressed", String(x === b)); fn(b.dataset.v); } }; };
onSeg("modeSeg", (v) => { setMode(v); seg("modeSeg", "graph"); });

function repaint() { readColours(); kick(); if (!$("project").hidden) { const c = document.querySelector(".core canvas"); if (c) mini(c, shownProject); } if (!$("view-home").hidden && homePage.draw) homePage.draw(); }
matchMedia("(prefers-color-scheme: dark)").addEventListener("change", repaint);
// theme.js applies the saved theme before the page is drawn; without one the page follows the system.
const THEMES = ["light", "dark", "system"], root = document.documentElement;
onSeg("themeSeg", (v) => {
  if ($("shell").classList.contains("slim")) v = THEMES[(THEMES.indexOf(v) + 1) % 3]; // folded, only the theme in use shows: a click moves to the next
  if (v === "system") delete root.dataset.theme; else root.dataset.theme = v;
  try { localStorage.setItem("garret.theme", v); } catch (e) { /* not remembered */ }
  seg("themeSeg", v); document.querySelector("#themeSeg [aria-pressed=true]").focus(); repaint();
});
addEventListener("hashchange", () => { if (REPLY) route(); });
new ResizeObserver(() => { if (REPLY && !$("graph").hidden && size()) { pack(true); if (sel) select(sel); else fitAll(true); draw(performance.now()); } }).observe($("graph"));

$("pres").onclick = () => {
  PRES = G.pres = !PRES; $("pres").setAttribute("aria-pressed", String(PRES));
  try { localStorage.setItem("garret.presentation", PRES ? "1" : "0"); } catch (e) { /* not remembered */ }
  if (!REPLY) return;
  $("other").replaceChildren(); $("project").replaceChildren(); found = []; $("pall").replaceChildren();
  for (const c of clusters) for (const n of c.nodes) old.set(n.id, [n.x, n.y]);
  shape(REPLY); graphStale = false; rebuildAll(false); route();
};

/* ---------- live ---------- */
let loadedAt = 0, waiting = 0, loading = false, graphStale = false;
// Not while the panel, search, the period menu, a drag or the story is open: they hold on to what is on screen.
const busy = () => !$("panel").hidden || pal.open || document.querySelector(":popover-open") || grab || dragging || document.body.classList.contains("wr-open");
let dragging = false;
addEventListener("pointerdown", () => { dragging = true; }, true);
for (const e of ["pointerup", "pointercancel", "blur"]) addEventListener(e, () => { dragging = false; }, true);
function plan() {
  if (waiting || document.hidden) return;
  waiting = setTimeout(reload, Math.max(0, 4000 - (Date.now() - loadedAt)));
}
async function reload() {
  waiting = 0;
  if (document.hidden || loading) return;
  if (busy()) { loadedAt = Date.now(); return plan(); }
  loading = true;
  try {
    const d = await fetchApp();
    loadedAt = Date.now();
    if (busy()) plan(); else apply(d);
  } catch (e) { loadedAt = Date.now(); }
  loading = false;
}
// The pages that follow the record redraw where they are; the others are drawn afresh when opened.
function apply(d) {
  const first = !REPLY, wasH0 = H0, running = here.startsWith("session/") && PROJ.flatMap((p) => p.chats).some((c) => "session/" + c.id === here && c.running);
  for (const h of document.querySelectorAll(".askh[data-k]")) shutAsk.set(h.dataset.k, h.getAttribute("aria-expanded") === "true");
  for (const c of clusters) for (const n of c.nodes) old.set(n.id, [n.x, n.y]);
  shape(d);
  if (first) { size(); rebuildAll(true); route(); if (here !== "toolbox") loadToolbox(); return; }
  const moved = Math.round((H0 - wasH0) / 86400000); if (moved) { if (tDay != null) tDay = Math.max(0, tDay - moved); tZoom = null; }
  if (!$("graph").hidden) refreshGraph(); else graphStale = true;
  keepPlace(() => {
    sidebar(here);
    if (here === "home") homePage(); else if (here === "now") nowPage(); else if (here === "look") lookPage(); else if (here === "toolbox") toolboxPage(); else if (running) { const c = PROJ.flatMap((p) => p.chats).find((x) => "session/" + x.id === here); if (c) sessionPage(c); }
  });
  // The Toolbox page fetches its list itself.
  if (here !== "toolbox") loadToolbox();
}
// Red signs count in Worth a look, so the Toolbox's list is read with the record, after the
// page has drawn. Without it the rest works as before.
async function loadToolbox() {
  try { if (await Toolbox.load()) toolboxArrived(); } catch (e) { /* the rest works without it */ }
}
// A new list: the sidebar's count, and the pages outside the Toolbox that show red signs.
function toolboxArrived() {
  keepPlace(() => { sidebar(here); if (busy()) return; if (here === "home") homePage(); else if (here === "look") lookPage(); });
}
function keepPlace(draw2) {
  const view = openView(), y = view.scrollTop, side = $("navs").scrollTop, at2 = document.activeElement, box = at2 && ($("navs").contains(at2) ? $("navs") : view.contains(at2) ? view : null), all = (b) => [...b.querySelectorAll("button, [tabindex], input, a[href]")], i = box ? all(box).indexOf(at2) : -1, text = i >= 0 ? at2.textContent : "";
  const metros = [...view.querySelectorAll(".metro, .gbox, .punch")].map((m) => m.scrollLeft + m.clientWidth >= m.scrollWidth - 4 ? 1e5 : m.scrollLeft);
  draw2();
  view.scrollTop = y; $("navs").scrollTop = side;
  requestAnimationFrame(() => view.querySelectorAll(".metro, .gbox, .punch").forEach((m, j) => { if (j < metros.length) m.scrollLeft = metros[j]; }));
  if (i >= 0) { const l = all(box), n = l[i] && l[i].textContent === text ? l[i] : l.find((x) => x.textContent === text) || l[i]; if (n) n.focus({ preventScroll: true }); }
}
let es = null;
function connect() {
  es = new EventSource("/api/live");
  es.addEventListener("row", plan); es.addEventListener("usage", plan);
  // The browser reconnects by itself; after a refusal it gives up, so try again later.
  es.onerror = () => { if (es.readyState === EventSource.CLOSED) setTimeout(connect, 15000); };
}
document.addEventListener("visibilitychange", () => { if (!document.hidden && REPLY) plan(); });
// Running chats stop and "ago" moves even when nothing arrives.
setInterval(() => { if (REPLY) plan(); }, 60000);
setInterval(renderRec, 5000);

async function start() {
  try { apply(await fetchApp()); loadedAt = Date.now(); connect(); }
  catch (e) {
    const g2 = pageTop("Garret"); g2.append(el("p", "foot", "Could not load the record: " + e.message + ". Trying again."));
    for (const s of ["graph", "list", "view-home", "models", "project"]) $(s).hidden = true; $("other").hidden = false;
    setTimeout(start, 5000);
  }
}
try { PRES = G.pres = localStorage.getItem("garret.presentation") === "1"; } catch (e) { /* the page works without it */ }
$("pres").setAttribute("aria-pressed", String(PRES));
seg("modeSeg", "graph");
seg("themeSeg", root.dataset.theme || "system");
readColours();
try { if (localStorage.getItem("garret.sidebar") === "slim") setSlim(true); } catch (e) { /* the page works without it */ }
start();
document.fonts.load("500 13px Geist").then(kick, () => {});

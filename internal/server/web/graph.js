"use strict";
/* ---------- graph: nodes, links and forces ---------- */
const TOP_FOLDERS = 12;
let DATA = 1, clusters = [], sel = null, hover = null, dim = 0;
const old = new Map(); // positions survive a rebuild
// all: a cluster of the whole project, apart from the graph's, which holds what the period does.
function build(p, all) {
  const fresh = { p, x: 0, y: 0, tx: 0, ty: 0, open: false }, c = all ? fresh : p.cl || (p.cl = fresh);
  for (const n of c.nodes || []) old.set(n.id, [n.x, n.y]);
  const chats = all ? p.chats : p.chats.filter(activeIn), subs = p.subs.filter((s) => (all || activeIn(s)) && chats.includes(s.chat)), alive = new Set([...chats, ...subs]);
  const fs = p.folders.filter((f) => [...f.agents.keys()].some((a) => alive.has(a)));
  const shown = c.open || fs.length <= TOP_FOLDERS + 2 ? fs : fs.slice(0, TOP_FOLDERS), R = rng(p.name.length * 31 + p.calls);
  const nodes = [], links = [], by = new Map(), big = c.big = .5 + Math.log10(p.calls + 1) * .28;
  const add = (o, type, r, parent, extra) => {
    const a = R() * 6.283, d = type === "chat" ? 60 : type === "sub" ? 24 : 70, id = o.id || p.key + "/" + type, was = old.get(id);
    const n = { o, type, id, r, c, parent, x: was ? was[0] : (parent ? parent.x : 0) + Math.cos(a) * d, y: was ? was[1] : (parent ? parent.y : 0) + Math.sin(a) * d, vx: 0, vy: 0, nb: new Set(), ...extra };
    nodes.push(n); by.set(o, n); return n;
  };
  const link = (a, b, len, kind, f) => { links.push({ a, b, len: len * big, kind, f }); a.nb.add(b); b.nb.add(a); };
  const root = add(p, "project", 10 * big, null); root.x = root.y = 0;
  for (const x of chats) link(root, add(x, "chat", clamp(5 + Math.sqrt(x.calls) * .32, 6, 16), root), chats.length > 6 ? 130 : 92, "branch");
  for (const s of subs) link(by.get(s.chat), add(s, "sub", clamp(2.6 + Math.sqrt(s.calls) * .45, 3, 5.6), by.get(s.chat)), 36, "twig");
  for (const f of shown) {
    const who = [...f.agents.keys()].filter((a) => alive.has(a)), n = add(f, "folder", clamp(3 + Math.sqrt(f.calls) * .33, 3.6, 8.5), by.get(who[0]));
    for (const a of who) link(by.get(a), n, 74, "thread", f);
  }
  if (fs.length > TOP_FOLDERS + 2) {
    const m = add({ p }, "more", 8, root, { count: fs.length - TOP_FOLDERS }); link(root, m, 110, "thread");
    if (!c.open) for (const s of subs) { const n = by.get(s); if (n.nb.size === 1) link(n, m, 60, "thread"); }
  }
  Object.assign(c, { nodes, links, by, root, alpha: 1, nfold: fs.length, empty: !chats.length });
  return c;
}
function step(c) {
  const N = c.nodes, a = c.alpha;
  for (let i = 0; i < N.length; i++) for (let j = i + 1; j < N.length; j++) {
    const p = N[i], q = N[j]; let dx = q.x - p.x, dy = q.y - p.y; if (!dx && !dy) dx = .1;
    const d2 = dx * dx + dy * dy, d = Math.sqrt(d2), ch = ((p.type === "sub" || q.type === "sub") ? 190 : 760) * c.big;
    let f = ch * a / Math.max(d2, 60);
    if (d < p.r + q.r + 5) f += (p.r + q.r + 5 - d) * .12;
    let fx = dx / d * f, fy = dy / d * f;
    // Folder names are wide, so folders keep more room sideways than up and down.
    if (p.type !== "sub" && q.type !== "sub") { const ex = dx / 92, ey = dy / 32, e = ex * ex + ey * ey; if (e < 1) { const k = (1 - e) * 2.6 * (a + .15); fx += Math.sign(dx || 1) * k * Math.min(1, Math.abs(ex) + .3); fy += Math.sign(dy || 1) * k; } }
    p.vx -= fx; p.vy -= fy; q.vx += fx; q.vy += fy;
  }
  for (const l of c.links) {
    const dx = l.b.x - l.a.x, dy = l.b.y - l.a.y, d = Math.hypot(dx, dy) || 1, k = (d - l.len) / d * a * (l.kind === "thread" ? .05 / Math.sqrt(l.b.nb.size) : .16);
    l.a.vx += dx * k; l.a.vy += dy * k; l.b.vx -= dx * k; l.b.vy -= dy * k;
  }
  for (const n of N) {
    n.vx -= n.x * .012 * a; n.vy -= n.y * .016 * a;
    if (n === c.root || n.held) { n.vx = n.vy = 0; if (!n.held) { n.x *= .9; n.y *= .9; } continue; }
    n.vx *= .62; n.vy *= .62; const v = Math.hypot(n.vx, n.vy); if (v > 12) { n.vx *= 12 / v; n.vy *= 12 / v; }
    n.x += n.vx; n.y += n.vy;
  }
  c.alpha *= .985;
}
// The room a cluster takes: its dots, the folder names beside them and its title on top.
const measure = (c) => {
  const x = c.nodes.map((n) => n.x), y = c.nodes.map((n) => n.y), mid = (Math.min(...x) + Math.max(...x)) / 2;
  // A chat's title as a project name is long: the cluster is at least as wide, with some room for a zoomed-out fit.
  ctx.font = "600 15px Geist, system-ui, sans-serif"; const half = ctx.measureText(cut34(c.p.name)).width * .6;
  c.box = [Math.min(Math.min(...x) - 42, mid - half), Math.min(...y) - 52, Math.max(Math.max(...x) + 42, mid + half), Math.max(...y) + 24]; c.w = c.box[2] - c.box[0]; c.h = c.box[3] - c.box[1];
};
const world = (c) => [c.tx + c.box[0], c.ty + c.box[1], c.tx + c.box[2], c.ty + c.box[3]];
// Most active project in the middle, the next ones in the nearest free place around it.
function pack(now) {
  const L = clusters.slice().sort((a, b) => b.p.calls - a.p.calls), done = [], asp = clamp(W / H, .6, 2.2), G = 14;
  for (const c of L) {
    let best = [0, 0];
    for (let s = 0; s < 9000; s++) { const t = s * .17, r = 4 * t, x = Math.cos(t) * r * Math.sqrt(asp), y = Math.sin(t) * r / Math.sqrt(asp); if (done.every((o) => Math.abs(o.mx - x) > (o.w + c.w) / 2 + G || Math.abs(o.my - y) > (o.h + c.h) / 2 + G)) { best = [x, y]; break; } }
    [c.mx, c.my] = best; c.tx = c.mx - (c.box[0] + c.box[2]) / 2; c.ty = c.my - (c.box[1] + c.box[3]) / 2; done.push(c); if (now) { c.x = c.tx; c.y = c.ty; }
  }
}
function rebuildAll(first) {
  const had = sel && sel.o; sel = hover = null; files = null;
  clusters = PROJ.map((p) => build(p)).filter((c) => !c.empty);
  for (const c of clusters) { for (let i = 0; i < 260; i++) step(c); c.alpha = 0; measure(c); }
  pack(true); $("gempty").hidden = clusters.length > 0; notDrawn();
  intro = first && !reduced ? performance.now() : 0;
  if (had) { const n = nodeOf(had); if (n) select(n, true); else closePanel(); }
  fitAll(true); kick();
}
function notDrawn() {
  const helpers = PROJ.reduce((n, p) => n + p.chats.filter(activeIn).reduce((m, c) => m + c.helpers, 0), 0);
  $("left").textContent = helpers ? `Not drawn: ${plural(helpers, "background helper")} with no actions of their own.` : "";
  $("gempty").textContent = PROJ.length ? "No agent worked in this period. Pick another period." : "Nothing recorded yet. Run a Claude Code session and it appears here.";
  // The control shows dates, so it is drawn again with the graph. Its width can change, and names keep clear of it.
  const box = $("gpick"), had = box.contains(document.activeElement) && document.activeElement.dataset.k;
  box.replaceChildren(periodPick()); size(); if (had) { const n = box.querySelector(`[data-k="${had}"]`); if (n) n.focus({ preventScroll: true }); }
}
// New data while the graph is on screen: the same dots stay where they are and the camera does not move.
function refreshGraph() {
  const was = new Map(clusters.map((c) => [c.p.key, c]));
  for (const p of PROJ) { const o = was.get(p.key); if (o) p.cl = { p, x: o.x, y: o.y, tx: o.tx, ty: o.ty, open: o.open, nodes: o.nodes }; }
  sel = hover = null; files = null; clusters = PROJ.map((p) => build(p)).filter((c) => !c.empty);
  for (const c of clusters) { if (was.has(c.p.key)) { for (let i = 0; i < 30; i++) step(c); c.alpha = .06; } else { for (let i = 0; i < 260; i++) step(c); c.alpha = 0; } measure(c); }
  pack(false); $("gempty").hidden = clusters.length > 0; notDrawn(); kick();
}
const nodeOf = (o) => { const c = clusters.find((c) => c.p === (o.p || o)); return c && c.by.get(o); };

/* ---------- graph: camera and drawing ---------- */
const cv = $("cv"), ctx = cv.getContext("2d");
let W = 900, H = 700, cam = { x: 0, y: 0, k: 1 }, goal = null, raf = 0, intro = 0, files = null, col = {}, hits = [], chrome = [];
// Canvas needs plain colours, so let the browser resolve each token on a hidden element.
function readColours() {
  const t = el("i"); t.hidden = true; document.body.append(t);
  for (const k of ["field", "raise", "ink", "ink-2", "ink-3", "line", "line-2", "branch", "agent", "read", "write", "live"]) { t.style.color = `var(--${k})`; col[k] = getComputedStyle(t).color; }
  t.remove();
}
function size() {
  const b = $("graph").getBoundingClientRect(); if (!b.width) return false;
  const changed = Math.abs(b.width - W) > 1 || Math.abs(b.height - H) > 1;
  W = b.width; H = b.height; const d = devicePixelRatio || 1; // Setting the size wipes the canvas, so it is done only when the size changes, and a new frame is asked for.
  if (cv.width !== Math.floor(W * d) || cv.height !== Math.floor(H * d)) { cv.width = W * d; cv.height = H * d; kick(); }
  // Names stay out from under the title, the switches, the legend and the zoom buttons.
  chrome = [...document.querySelectorAll(".gtop > *, .key, .zoom")].map((n) => { const r = n.getBoundingClientRect(); return [r.left - b.left, r.top - b.top, r.right - b.left, r.bottom - b.top]; });
  return changed;
}
const inset = () => ({ l: 24, r: $("panel").hidden || W < 700 ? 24 : 364, t: 76, b: W >= 700 ? 60 : $("panel").hidden ? 150 : H * .58 });
function fit(x0, y0, x1, y1, max, now) {
  const i = inset(), w = W - i.l - i.r, h = H - i.t - i.b, k = clamp(Math.min(w / (x1 - x0), h / (y1 - y0)), .12, max);
  goal = { k, x: (x0 + x1) / 2 - (i.l + w / 2 - W / 2) / k, y: (y0 + y1) / 2 - (i.t + h / 2 - H / 2) / k };
  if (now || reduced) { cam = { ...goal }; goal = null; } kick();
}
// The names beside folders and above projects keep their size on screen, so the room they need depends on the zoom.
// Where the screen is wide enough, the fit makes room for them.
function fitAll(now) {
  if (!clusters.length) return kick();
  const b = clusters.map(world), y0 = Math.min(...b.map((v) => v[1])), y1 = Math.max(...b.map((v) => v[3]));
  let x0 = Math.min(...b.map((v) => v[0])), x1 = Math.max(...b.map((v) => v[2]));
  if (W >= 700) {
    const i = inset(), names = [];
    for (const c of clusters) {
      ctx.font = "600 15px Geist, system-ui, sans-serif"; const half = ctx.measureText(cut34(c.p.name)).width / 2 + 14, mid = c.tx + (c.box[0] + c.box[2]) / 2;
      names.push([mid, -half], [mid, half]);
      ctx.font = "400 12px Geist, system-ui, sans-serif";
      for (const n of c.nodes) if (n.type === "folder" || n.type === "more") { const w = n.r + 8 + ctx.measureText(n.type === "more" ? "+" + n.count + " folders" : cut34(shortPath(n.o.name))).width; names.push([c.tx + n.x, n.x > 0 ? w : -w]); }
    }
    for (let pass = 0; pass < 6; pass++) {
      const k = clamp(Math.min((W - i.l - i.r) / (x1 - x0), (H - i.t - i.b) / (y1 - y0)), .12, 1.7);
      for (const [x, w] of names) { x0 = Math.min(x0, x + w / k); x1 = Math.max(x1, x + w / k); }
    }
  }
  fit(x0, y0, x1, y1, 1.7, now);
}
const fitCluster = (c, now) => fit(...world(c), 2.2, now);
const ease = (t) => 1 - Math.pow(1 - clamp(t, 0, 1), 3);
const DELAY = { project: 0, chat: 120, sub: 420, folder: 560, more: 560 };
// World position. During the opening, every dot grows out of the one it hangs from.
function pos(n, now) {
  if (!intro) return [n.c.x + n.x, n.c.y + n.y];
  const t = ease((now - intro - DELAY[n.type]) / 520); if (!n.parent) return [n.c.x + n.x, n.c.y + n.y];
  const q = pos(n.parent, now); return [q[0] + (n.c.x + n.x - q[0]) * t, q[1] + (n.c.y + n.y - q[1]) * t];
}
function lit() {
  const n = sel || hover; if (!n) return null;
  const s = new Set([n]); for (const m of n.nb) s.add(m);
  if (n.type === "project") for (const m of n.c.nodes) s.add(m);
  if (n.type === "chat") for (const m of n.nb) if (m.type === "sub") for (const f of m.nb) s.add(f);
  if (n.type === "sub" || n.type === "folder") for (const m of [...n.nb]) if (m.type === "chat") s.add(n.c.root); else if (m.type === "sub") s.add(m.parent);
  return s;
}
function kick() { if (!raf) raf = requestAnimationFrame(frame); }
function frame(now) {
  raf = 0; if ($("graph").hidden) return;
  let busy = false;
  if (goal) { const e = .16; for (const k of ["x", "y"]) cam[k] += (goal[k] - cam[k]) * e; cam.k *= Math.pow(goal.k / cam.k, e); if (Math.abs(goal.x - cam.x) * cam.k < .4 && Math.abs(goal.y - cam.y) * cam.k < .4 && Math.abs(goal.k / cam.k - 1) < .002) { cam = goal; goal = null; } busy = true; }
  for (const c of clusters) {
    if (c.alpha > .02) { step(c); busy = true; if (c.alpha <= .02) { measure(c); } }
    if (Math.abs(c.tx - c.x) + Math.abs(c.ty - c.y) > .3) { c.x += (c.tx - c.x) * .14; c.y += (c.ty - c.y) * .14; busy = true; }
  }
  const want = sel || hover ? 1 : 0; if (Math.abs(dim - want) > .02) { dim += (want - dim) * (reduced ? 1 : .25); busy = true; } else dim = want;
  if (files && files.t < 1) { files.t = reduced ? 1 : Math.min(1, files.t + .07); busy = true; }
  if (intro && now - intro > 1150) intro = 0; if (intro) busy = true;
  draw(now);
  if (busy || (!reduced && clusters.some((c) => c.p.running && onScreen(c)))) kick();
}
const onScreen = (c) => { const X = (v) => (c.x + v - cam.x) * cam.k + W / 2, Y = (v) => (c.y + v - cam.y) * cam.k + H / 2; return X(c.box[2]) > 0 && X(c.box[0]) < W && Y(c.box[3]) > 0 && Y(c.box[1]) < H; };
const square = (g, x, y, r) => { g.beginPath(); g.roundRect(x - r, y - r, r * 2, r * 2, Math.min(3, r * .5)); };
function curve(g, x0, y0, x1, y1, bend) { const mx = (x0 + x1) / 2, my = (y0 + y1) / 2; g.beginPath(); g.moveTo(x0, y0); g.quadraticCurveTo(mx - (y1 - y0) * bend, my + (x1 - x0) * bend, x1, y1); }
// Draws one node. Shared with the small picture on the project page.
function dot(g, n, x, y, r, now, edge) {
  const o = n.o;
  if (n.type === "project") { g.beginPath(); g.arc(x, y, r, 0, 7); g.fillStyle = col.branch; g.fill(); g.beginPath(); g.arc(x, y, r * .42, 0, 7); g.fillStyle = col.field; g.fill(); return; }
  if (n.type === "folder") { square(g, x, y, r); if (o.changed) { g.fillStyle = col.write; g.fill(); } else { square(g, x, y, r - .8); g.fillStyle = col.field; g.fill(); g.strokeStyle = col.read; g.lineWidth = clamp(r * .36, 1.2, 2.5); g.stroke(); } return; }
  if (n.type === "more") { square(g, x, y, r); g.fillStyle = col.field; g.fill(); g.setLineDash([3, 2.5]); g.strokeStyle = col["ink-3"]; g.lineWidth = 1.3; g.stroke(); g.setLineDash([]); return; }
  g.beginPath(); g.arc(x, y, r + (edge || 1.2), 0, 7); g.fillStyle = col.field; g.fill();
  g.beginPath(); g.arc(x, y, r, 0, 7); g.fillStyle = col.agent; g.fill();
  if (o.running) {
    g.beginPath(); g.arc(x, y, r + 2.5, 0, 7); g.strokeStyle = col.live; g.lineWidth = 2; g.stroke();
    if (!reduced && now) { const t = now / 1800 % 1, a = g.globalAlpha; g.globalAlpha = a * (1 - t) * .7; g.beginPath(); g.arc(x, y, r + 3 + t * 13, 0, 7); g.stroke(); g.globalAlpha = a; }
  }
}
function drawLinks(g, c, at, k, alpha, now) {
  for (const l of c.links) {
    const [x0, y0] = at(l.a), [x1, y1] = at(l.b), al = alpha(l), hot = al.hot;
    g.globalAlpha = al.a * (l.kind === "branch" ? .75 : l.kind === "twig" ? .6 : hot ? .8 : .3);
    g.strokeStyle = l.kind === "thread" ? (hot && l.f ? (l.f.changed ? col.write : col.read) : col["ink-3"]) : col.branch;
    g.lineWidth = l.kind === "branch" ? clamp(2.6 * k, 1.2, 5) : l.kind === "twig" ? clamp(1.4 * k, .8, 2.6) : hot ? 1.6 : clamp(.9 * k, .6, 1.2);
    const bend = l.kind === "thread" ? .08 : .16; curve(g, x0, y0, x1, y1, bend); g.stroke();
    // A running agent sends a light to the folder it is in now.
    const a = l.a.o, cur = a.running && l.f && a.trail.find((s) => s.f);
    if (now && cur && cur.f === l.f && !reduced) { const t = now / 1300 % 1, u = 1 - t, mx = (x0 + x1) / 2 - (y1 - y0) * bend, my = (y0 + y1) / 2 + (x1 - x0) * bend; g.globalAlpha = al.a; g.fillStyle = col.live; g.beginPath(); g.arc(u * u * x0 + 2 * u * t * mx + t * t * x1, u * u * y0 + 2 * u * t * my + t * t * y1, 2.6, 0, 7); g.fill(); }
  }
  g.globalAlpha = 1;
}
function draw(now) {
  const d = devicePixelRatio || 1, k = cam.k, L = lit(); ctx.setTransform(d, 0, 0, d, 0, 0); ctx.clearRect(0, 0, W, H); hits = [];
  const S = (n) => { const [x, y] = pos(n, now); return [(x - cam.x) * k + W / 2, (y - cam.y) * k + H / 2]; };
  const fade = (n) => !L || L.has(n) ? 1 : 1 - dim * .84, labels = [], busyAt = chrome.slice();
  for (const c of clusters) {
    if (!onScreen(c)) continue;
    const cx = (c.x + (c.box[0] + c.box[2]) / 2 - cam.x) * k + W / 2, cy = (c.y + c.box[1] + 40 - cam.y) * k + H / 2, mine = L && (sel || hover).c === c, off = L && !mine ? 1 - dim * .7 : 1;
    const at = new Map(c.nodes.map((n) => [n, S(n)]));
    drawLinks(ctx, c, (n) => at.get(n), k, (l) => { const hot = mine && L.has(l.a) && L.has(l.b) && (sel || hover).type !== "project"; return { hot, a: !L ? 1 : mine && L.has(l.a) && L.has(l.b) ? 1 : 1 - dim * .84 }; }, now);
    for (const n of c.nodes) {
      const [x, y] = at.get(n), r = Math.max(n.type === "sub" ? 1.8 : 2.4, n.r * Math.pow(k, .85)); ctx.globalAlpha = fade(n); dot(ctx, n, x, y, r, now);
      if (n === sel) { ctx.beginPath(); ctx.arc(x, y, r * (n.type === "folder" ? 1.35 : 1) + 5, 0, 7); ctx.strokeStyle = col.ink; ctx.lineWidth = 1.6; ctx.stroke(); }
      hits.push({ n, x, y, r });
      const on = L && L.has(n), m = n.o, base = { x, y, r, n, a: fade(n), side: n.x > 0 ? 1 : -1, low: n.y > 0 };
      if (n.type !== "sub") busyAt.push([x - r, y - r, x + r, y + r]);
      if (n === sel || n === hover) labels.push({ ...base, t: labelOf(n), w: 1e6, s: 13, b: 500 });
      else if (n.type === "folder") labels.push({ ...base, t: shortPath(m.name), w: (on && sel ? 1e4 : 0) + m.calls, s: 12 });
      else if (n.type === "more") labels.push({ ...base, t: c.open ? "Show fewer folders" : "+" + n.count + " folders", w: 5e4, s: 12 });
      else if (n.type === "chat" && (k > 1.25 || (on && sel))) labels.push({ ...base, t: m.name, w: 2e4 + m.calls, s: 12, b: 500 });
      else if (n.type === "sub" && (k > 2.1 || (on && sel && sel.type !== "project"))) labels.push({ ...base, t: m.name, w: on ? 9e3 : 1, s: 11 });
    }
    ctx.globalAlpha = 1;
    if (files && files.c === c) drawFiles(at, k, labels);
    labels.push({ x: cx, y: cy, r: 0, n: c.root, t: c.p.name, w: 1e5 + c.p.calls, s: 15, b: 600, a: off, title: true, live: c.p.running, sub: k > .5 ? plural(c.by.size && c.nodes.filter((n) => n.type === "chat").length, "chat") + ", " + plural(c.nodes.filter((n) => n.type === "sub").length, "subagent") : "" });
  }
  drawLabels(labels, busyAt);
}
function labelOf(n) { const o = n.o; return n.type === "sub" ? o.name + (o.task ? ": " + o.task : "") : n.type === "more" ? (n.c.open ? "Show fewer folders" : "Show " + n.count + " more folders") : o.name; }
const cut34 = (t) => t.length > 34 ? t.slice(0, 32) + "…" : t;
function drawLabels(L, taken) {
  L.sort((a, b) => b.w - a.w); ctx.textBaseline = "middle"; ctx.lineJoin = "round";
  const free = (b) => !taken.some((t) => b[0] < t[2] && b[2] > t[0] && b[1] < t[3] && b[3] > t[1]);
  for (const l of L) {
    if (l.a < .3 && !l.title) continue;
    ctx.font = `${l.b || 400} ${l.s}px Geist, system-ui, sans-serif`;
    let t = l.t; if (l.w < 1e6) t = cut34(t); else if (t.length > 80) t = t.slice(0, 78) + "…";
    const w = ctx.measureText(t).width, h = l.s + 4; let best = null, half = 0;
    if (l.sub) { ctx.font = "400 12px Geist, system-ui, sans-serif"; half = Math.max(0, (ctx.measureText(l.sub).width - w) / 2); ctx.font = `600 ${l.s}px Geist, system-ui, sans-serif`; }
    const fixed = l.title ? [[-w / 2, -h / 2 - (l.sub ? 16 : 2)], [-w / 2, -h / 2 - 30]] : null;
    const R = [l.r + 5, 0], Le = [-l.r - 5 - w, 0], D = [-w / 2, l.r + h / 2 + 3], U = [-w / 2, -l.r - h / 2 - 3], spots = fixed || (l.side < 0 ? [Le, l.low ? D : U, l.low ? U : D, R] : [R, l.low ? D : U, l.low ? U : D, Le]);
    // A name is not cut by the edge of the canvas. The one under the pointer or selected shows whatever is in the way.
    const forced = l.w >= 1e6, boxes = spots.map(([dx, dy]) => [dx, dy, [l.x + dx - 2 - half, l.y + dy - h / 2, l.x + dx + w + 2 + half, l.y + dy + h / 2 + (l.title && l.sub ? 16 : 0)]]);
    best = boxes.find(([, , b]) => (l.title || (b[0] >= 0 && b[2] <= W)) && (forced || free(b))) || (forced ? boxes[0] : null);
    if (!best) continue;
    const [dx, dy, b] = best; taken.push(b); ctx.globalAlpha = l.a; ctx.strokeStyle = col.field; ctx.lineWidth = 4;
    const tone = l.title || l.b ? col.ink : col["ink-2"];
    ctx.strokeText(t, l.x + dx, l.y + dy); ctx.fillStyle = tone; ctx.fillText(t, l.x + dx, l.y + dy);
    if (l.title) {
      if (l.live) { ctx.beginPath(); ctx.arc(l.x + dx - 10, l.y + dy, 3.5, 0, 7); ctx.fillStyle = col.live; ctx.fill(); }
      if (l.sub) { ctx.font = "400 12px Geist, system-ui, sans-serif"; const sw = ctx.measureText(l.sub).width; ctx.strokeText(l.sub, l.x - sw / 2, l.y + dy + 17); ctx.fillStyle = col["ink-3"]; ctx.fillText(l.sub, l.x - sw / 2, l.y + dy + 17); }
      hits.push({ n: l.n, box: b });
    }
  }
  ctx.globalAlpha = 1;
}
// Files fan out of a folder only while it, or an agent that worked there, is open.
function openFiles(n) {
  files = null; const list = n.type === "folder" ? [n] : n.type === "sub" || n.type === "chat" ? [...n.nb].filter((m) => m.type === "folder").slice(0, 8) : [];
  if (!list.length) return;
  files = { c: n.c, t: 0, sets: list.map((f) => ({ f, items: f.o.files.slice(0, n.type === "folder" ? 14 : 4), from: n })) };
}
function drawFiles(at, k, labels) {
  const e = ease(files.t);
  for (const { f, items, from } of files.sets) {
    const p = at.get(f); if (!p) continue;
    const away = from.type === "folder" ? Math.atan2(f.y, f.x) : Math.atan2(f.y - from.y, f.x - from.x), n = items.length, full = from.type === "folder" && n > 6, spread = full ? 6.283 * (n - 1) / n : Math.min(2.6, n * .62);
    items.forEach((it, i) => {
      const a = away + (n > 1 ? (i / (n - 1) - .5) * spread : 0), d = ((full ? 40 + (i % 2) * 20 : 26) * Math.max(k, .8)) * e, x = p[0] + Math.cos(a) * d, y = p[1] + Math.sin(a) * d;
      ctx.globalAlpha = .55; ctx.strokeStyle = it.changed ? col.write : col.read; ctx.lineWidth = 1; ctx.beginPath(); ctx.moveTo(p[0], p[1]); ctx.lineTo(x, y); ctx.stroke(); ctx.globalAlpha = 1;
      ctx.beginPath(); ctx.arc(x, y, 3, 0, 7); ctx.fillStyle = it.changed ? col.write : col.field; ctx.fill(); if (!it.changed) { ctx.strokeStyle = col.read; ctx.lineWidth = 1.5; ctx.stroke(); }
      if (files.t > .9) labels.push({ x, y, r: 3, n: f, t: it.name, w: 5e3 - i, s: 11, a: 1 });
    });
  }
}

/* ---------- graph: pointer and keys ---------- */
function hit(x, y) {
  for (const h of hits) if (h.box && x > h.box[0] - 4 && x < h.box[2] + 4 && y > h.box[1] - 2 && y < h.box[3] + 2) return h.n;
  let b = null, bd = 1e9; for (const h of hits) if (!h.box) { const d = Math.hypot(h.x - x, h.y - y) - h.r; if (d < 7 && d < bd) { bd = d; b = h.n; } } return b;
}
const xy = (e) => { const b = cv.getBoundingClientRect(); return [e.clientX - b.left, e.clientY - b.top]; };
let grab = null;
cv.onpointerdown = (e) => { const [x, y] = xy(e); cv.setPointerCapture(e.pointerId); grab = { x, y, n: hit(x, y), cx: cam.x, cy: cam.y, moved: false }; };
cv.onpointermove = (e) => {
  const [x, y] = xy(e);
  if (grab) {
    if (!grab.moved && Math.hypot(x - grab.x, y - grab.y) < 5) return;
    grab.moved = true; goal = null; cv.classList.add("drag");
    if (grab.n && grab.n.type !== "project") { const n = grab.n; n.held = true; n.x = (x - W / 2) / cam.k + cam.x - n.c.x; n.y = (y - H / 2) / cam.k + cam.y - n.c.y; n.c.alpha = Math.max(n.c.alpha, .45); }
    else if (grab.n) { const c = grab.n.c; c.x = c.tx = (x - W / 2) / cam.k + cam.x; c.y = c.ty = (y - H / 2) / cam.k + cam.y; }
    else { cam.x = grab.cx - (x - grab.x) / cam.k; cam.y = grab.cy - (y - grab.y) / cam.k; }
    return kick();
  }
  const n = hit(x, y); if (n !== hover) { hover = n; cv.classList.toggle("hot", !!n); kick(); }
};
cv.onpointerup = cv.onpointercancel = (e) => {
  const g = grab; grab = null; cv.classList.remove("drag"); if (!g) return; if (g.n) g.n.held = false;
  if (g.moved || e.type === "pointercancel") return;
  if (!g.n) return clear(); click(g.n);
};
cv.onpointerleave = () => { if (!grab) { hover = null; kick(); } };
cv.addEventListener("wheel", (e) => { e.preventDefault(); const [x, y] = xy(e); zoomAt(x, y, Math.exp(-e.deltaY * .0014)); }, { passive: false });
function zoomAt(x, y, f) { goal = null; const k = clamp(cam.k * f, .12, 6), wx = (x - W / 2) / cam.k + cam.x, wy = (y - H / 2) / cam.k + cam.y; cam = { k, x: wx - (x - W / 2) / k, y: wy - (y - H / 2) / k }; kick(); }
const zoomMid = (f) => { const i = inset(); zoomAt((i.l + W - i.r) / 2, (i.t + H - i.b) / 2, f); };
$("zi").onclick = () => zoomMid(1.35); $("zo").onclick = () => zoomMid(1 / 1.35); $("zf").onclick = () => { clear(); fitAll(); };
cv.onkeydown = (e) => { const s = 60 / cam.k, m = { ArrowLeft: [-s, 0], ArrowRight: [s, 0], ArrowUp: [0, -s], ArrowDown: [0, s] }[e.key]; if (m) { e.preventDefault(); goal = null; cam.x += m[0]; cam.y += m[1]; kick(); } else if (e.key === "+" || e.key === "=") zoomMid(1.35); else if (e.key === "-") zoomMid(1 / 1.35); else if (e.key === "0") $("zf").click(); };
function click(n) {
  if (n.type === "project") { location.hash = "project/" + encodeURIComponent(n.o.slug); return; }
  if (n.type === "more") { const c = n.c; c.open = !c.open; clear(); build(c.p); for (let i = 0; i < 160; i++) step(c); measure(c); c.alpha = .25; pack(false); hover = null; return fitCluster(c); }
  select(n);
}
function select(n, still) {
  sel = n; openFiles(n); show(n.o); kick(); if (still) return;
  const s = [...lit()].filter((m) => m !== n.c.root || n.type === "chat"), xs = s.map((m) => n.c.tx + m.x), ys = s.map((m) => n.c.ty + m.y), pad = n.type === "folder" ? 80 : 60;
  fit(Math.min(...xs) - pad, Math.min(...ys) - pad, Math.max(...xs) + pad, Math.max(...ys) + pad, 2.4);
}
function clear() { sel = null; files = null; closePanel(); kick(); }
// A long path keeps its end, which tells folders apart.
const shortPath = (n) => n.length > 30 && n.includes("/") ? "…/" + n.split("/").slice(-2).join("/") : n;

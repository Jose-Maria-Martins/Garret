"use strict";
// Periods, series, plain SVG charts, panels with a header bar.
const SPANS = [["24", "24 hours"], ["168", "7 days"], ["0", "All"]]; let span = 168;
const stamp = (x) => { const d = new Date(H0); d.setHours(x); return d; }, dd = (d) => d.toLocaleDateString("en-GB", { weekday: "short", day: "numeric", month: "short" }), hh = (d) => String(d.getHours()).padStart(2, "0") + ":00";
// The points of the chosen period: one per hour, per 6 hours or per day.
function slots() {
  const size = span === 24 ? 1 : span === 168 ? 6 : 24, from = span ? HOURS - span : 0, n = Math.ceil((HOURS - from) / size);
  return { from, size, n, at: (x) => Math.floor((x - from) / size), name: (i) => { const a = stamp(from + i * size), b = stamp(from + i * size + size); return size === 24 ? dd(a) : dd(a) + ", " + hh(a) + " to " + hh(b); }, tick: (i) => { const a = stamp(from + i * size); return size === 1 ? hh(a) : a.toLocaleDateString("en-GB", { day: "numeric", month: "short" }); } };
}
function series(ps, key) { const s = slots(), v = new Array(s.n).fill(0); let prev = 0; for (const p of ps) p.hours[key].forEach((a, x) => { if (x >= s.from) v[s.at(x)] += a; else if (span && x >= s.from - span) prev += a; }); return { v, total: v.reduce((a, b) => a + b, 0), prev }; }
const before = () => span === 24 ? "the day before" : "the week before";
function change(now, prev) {
  if (!span) return "since " + FIRSTDAY; if (!prev) return now ? "none " + before() : ""; const d = Math.round((now - prev) / prev * 100);
  return !d ? "same as " + before() : now > prev * 4 ? Math.round(now / prev) + " times " + before() : Math.abs(d) + "% " + (d > 0 ? "more" : "less") + " than " + before();
}
const openView = () => document.querySelector(".view:not([hidden])");
function pickSeg(name, opts, cur, fn) {
  const g = el("div", "seg"); g.setAttribute("role", "group"); g.setAttribute("aria-label", name);
  for (const [v, t] of opts) { const b = el("button", "", t); b.setAttribute("aria-pressed", String(v === cur)); b.onclick = () => { const o = openView(), y = o.scrollTop; fn(v); route(); o.scrollTop = y; const n = [...o.querySelectorAll(".seg button")].find((x) => x.textContent === t); if (n) n.focus({ preventScroll: true }); }; g.append(b); }
  return g;
}
const spanSeg = () => pickSeg("Period", SPANS, String(span), (v) => { span = +v; });

/* ---------- charts: plain SVG, sized to their box ---------- */
const niceTop = (m) => { if (m <= 0) return 1; const e = Math.pow(10, Math.floor(Math.log10(m))); return [1, 1.2, 1.6, 2, 2.4, 3, 4, 5, 6, 8, 10].map((x) => x * e).find((x) => x >= m * .999); };
// paint() draws the marks, tip() fills the tooltip for one slot.
function plot(H, max, axis, name, bare, paint, tip) {
  const box = el("div", "plot"), svg = sv("svg", { role: "img", "aria-label": name, tabindex: 0 }), t = el("div", "tip"), s = slots(); box.style.height = H + "px"; t.hidden = true; box.append(svg, t);
  let W = 0, L = 0, at = -1; const base = H - (bare ? 1 : 18), X = (i) => L + (W - L) * (i + .5) / s.n, y = (v) => base - v / max * (base - 6);
  const render = () => {
    W = box.clientWidth; if (!W) return; svg.replaceChildren(); L = bare ? 0 : 42;
    if (bare) svg.append(sv("line", { class: "gl", x1: 0, x2: W, y1: base, y2: base }));
    else {
      for (const f of [0, .5, 1]) { svg.append(sv("line", { class: "gl", x1: L, x2: W, y1: y(max * f), y2: y(max * f) })); const l = sv("text", { x: L - 8, y: y(max * f) + 4, "text-anchor": "end" }); l.textContent = axis(max * f); svg.append(l); }
      const every = Math.ceil(s.n / Math.max(2, Math.floor((W - L) / 80)));
      for (let i = 0; i < s.n; i += every) { if (i && X(i) > W - 20) continue; const l = sv("text", { x: i ? X(i) : L, y: H - 2, "text-anchor": i ? "middle" : "start" }); l.textContent = s.tick(i); svg.append(l); }
    }
    paint(svg, { W, L, base, X, y, at, step: (W - L) / s.n }); if (at < 0) { t.hidden = true; return; }
    t.replaceChildren(el("span", "", s.name(at))); tip(t, at); t.hidden = false; const w = t.offsetWidth, x = X(at) + 12 + w > W ? X(at) - 12 - w : X(at) + 12; t.style.left = clamp(x, 0, Math.max(0, W - w)) + "px"; t.style.top = "0px";
  };
  const set = (i) => { if (i !== at) { at = i; render(); } };
  svg.onpointermove = (e) => { const b = svg.getBoundingClientRect(); set(clamp(Math.floor((e.clientX - b.left - L) / (W - L) * s.n), 0, s.n - 1)); }; svg.onpointerleave = svg.onblur = () => set(-1);
  svg.onkeydown = (e) => { const d = { ArrowLeft: -1, ArrowRight: 1 }[e.key]; if (d) { e.preventDefault(); set(clamp(at < 0 ? s.n - 1 : at + d, 0, s.n - 1)); } };
  new ResizeObserver(render).observe(box); return box;
}
function area(v, fmt, axis, name, H, bare) {
  return plot(H, niceTop(Math.max(...v)), axis, name, bare, (svg, g) => {
    // null means nothing to measure in that slot: the line runs past it, from one measured slot to the next.
    const has = v.map((q, i) => i).filter((i) => v[i] != null);
    if (has.length === 1) svg.append(sv("circle", { class: "dot", cx: g.X(has[0]), cy: g.y(v[has[0]]), r: 2 }));
    else if (has.length) { const d = has.map((i, j) => (j ? "L" : "M") + g.X(i).toFixed(1) + " " + g.y(v[i]).toFixed(1)).join(""); svg.append(sv("path", { class: "ar", d: d + `L${g.X(has.at(-1))} ${g.base}L${g.X(has[0])} ${g.base}Z` }), sv("path", { class: "ln", d })); }
    if (g.at >= 0 && v[g.at] != null) svg.append(sv("line", { class: "cross", x1: g.X(g.at), x2: g.X(g.at), y1: 4, y2: g.base }), sv("circle", { class: "pt", cx: g.X(g.at), cy: g.y(v[g.at]), r: 4.5 }));
  }, (t, i) => { const r = el("div"); r.append(el("b", "", v[i] == null ? "No use" : fmt(v[i]))); t.append(r); });
}
// Columns stacked by model.
function columns(by, fmt, axis, name, H) {
  const ms = Object.keys(by), sums = by[ms[0]].map((_, i) => ms.reduce((a, m) => a + by[m][i], 0));
  return plot(H, niceTop(Math.max(...sums)), axis, name, false, (svg, g) => {
    const w = Math.min(26, g.step * .72); if (g.at >= 0) svg.append(sv("rect", { class: "hv", x: g.X(g.at) - g.step / 2, width: g.step, y: 4, height: g.base - 4 }));
    sums.forEach((_, i) => { let y = g.base; for (const m of ms) { const h = g.base - g.y(by[m][i]); if (h < .4) continue; y -= h; svg.append(sv("rect", { class: "m-" + m, x: g.X(i) - w / 2, width: w, y, height: Math.max(1, h - (h > 4 ? 2 : 0)), rx: h > 5 ? 2 : 0 })); } });
  }, (t, i) => { const line = (m, text, v) => { const r = el("div"); if (m) r.append(el("i", "m-" + m)); r.append(text, el("b", "", fmt(v))); t.append(r); }; for (const m of ms) line(m, FAM[m], by[m][i]); if (ms.length > 1) line("", "Total", sums[i]); });
}

/* ---------- panels with a header bar ---------- */
// to: [what it opens, function] draws the arrow at the right end of the bar.
function pane(title, body, o = {}) {
  const s = el("section", "pane " + (o.mt ? "mt" : "")), h = el("div", "ph"), b = el("div", "pb " + (o.cls || "")); h.append(el("h2", "", title)); if (o.note) h.append(el("span", "mu", o.note)); if (o.side) h.append(o.side);
  if (o.to) { const a = el("button", "iconbtn"); a.append(icon("next")); a.title = "Open " + o.to[0]; a.setAttribute("aria-label", a.title); a.onclick = o.to[1]; h.append(a); } b.append(...body); s.append(h, b); return s;
}
const bigNum = (n, note) => { const d = el("div", "big"); d.append(el("b", "", n), el("span", "", note)); return d; };
// Plain names for what Garret counts: name, format, text when empty, page it opens, what it means.
const METRICS = {
  act: ["Agent actions", whole, "No agent worked in this period.", "sessions", "Every command, file, search and tool call your agents made"],
  cost: ["Cost at API prices", money, "No model was used in this period.", "models", "What this use would cost on the API. A subscription is not billed this way."],
  edit: ["Files written", whole, "No file was written in this period.", "files", "Each time an agent created or changed a file"],
  fail: ["Actions that failed", whole, "Nothing failed in this period.", "timeline", "Commands and tools that ended with an error"],
  ask: ["Your messages", whole, "You sent no message in this period.", "sessions", "Messages you typed to an agent"],
  web: ["Web pages opened", whole, "No page was opened in this period.", "sites", "Pages your agents fetched or searched"],
};
function metric(k, ps, H, bare) {
  const [name, fmt, none] = METRICS[k], s = series(ps, k), note = k === "fail" && s.total ? (s.total / series(ps, "act").total * 100).toFixed(1) + "% of all actions" : change(s.total, s.prev);
  const e = el("div", "nodata", none); e.style.height = H + "px"; if (k === "cost" && !ps.some((p) => p.req.length) && ps.some((p) => p.calls)) { const none2 = el("div", "nodata", "Not recorded"); none2.style.height = H + "px"; return [bigNum("Not recorded", ""), none2]; } return [bigNum(fmt(s.total), note), s.total ? area(s.v, fmt, k === "cost" ? axMoney : axCount, name + " over time", H, bare) : e];
}
const pageTo = (id) => ["the " + NAV.flatMap((x) => x[1]).concat(MORE).find((x) => x[0] === id)[1] + " page", () => location.hash = id];

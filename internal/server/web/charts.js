"use strict";
// Periods, series, plain SVG charts, panels with a header bar.
// One period for every page with a picker. Hours count from H0, midnight of the first recorded day, and `to` is not part of the period.
// A preset: name, first hour, how far back the comparison and the arrows go. A preset ends now.
const PRESETS = { today: ["Today", () => LASTDAY * 24, 24], "24h": ["Last 24 hours", () => HOURS - 24, 24], "7d": ["Last 7 days", () => HOURS - 168, 168], "30d": ["Last 30 days", () => (LASTDAY - 29) * 24, 720], all: ["Everything", () => 0, 0] };
// A preset's key, or a custom { from, to } in milliseconds, because H0 moves when the record grows past what is fetched.
let picked = "7d", lastPreset = "7d";
const stamp = (x) => { const d = new Date(H0); d.setHours(x); return d; }, dd = (d) => d.toLocaleDateString("en-GB", { weekday: "short", day: "numeric", month: "short" }), hh = (d) => String(d.getHours()).padStart(2, "0") + ":00";
const dm = (d) => d.toLocaleDateString("en-GB", { day: "numeric", month: "short" }), hourAt = (ms) => Math.round(tmin(ms) / 60);
function period() {
  const custom = typeof picked !== "string", p = custom ? null : PRESETS[picked];
  // A custom end is kept as it was picked, so a period whose last day is today keeps growing.
  const from = clamp(custom ? hourAt(picked.from) : p[1](), 0, HOURS - 1), to = custom ? clamp(hourAt(picked.to), from + 1, HOURS) : HOURS;
  return { from, to, key: custom ? "custom" : picked, shift: !custom ? p[2] || to : from % 24 || (to % 24 && to < HOURS) ? to - from : Math.ceil((to - from) / 24) * 24 };
}
const setPreset = (k) => { picked = lastPreset = k; };
function setCustom(from, to) { if (from === LASTDAY * 24 && to >= HOURS) return setPreset("today"); picked = { from: stamp(from).getTime(), to: stamp(to).getTime() }; }
// The arrows: the period before, or the one after with the same length.
function stepPeriod(dir) {
  const { from, to, shift } = period(), len = to - from, end = to + len;
  if (dir < 0) return from - shift < 0 ? setCustom(0, shift) : setCustom(from - shift, from);
  if (PRESETS[lastPreset][2] === len && HOURS - end < len / 2) return setPreset(lastPreset);
  setCustom(to, Math.min(end, HOURS));
}
// "17 Dec", "12 to 19 Dec", "28 Nov to 3 Dec", with hours for a custom period of up to 48 hours that cuts a day.
function dates() {
  const { from, to, key } = period(), a = stamp(from), b = stamp(to - 1), one = Math.floor(from / 24) === Math.floor((to - 1) / 24);
  if (key === "custom" && to - from <= 48 && (from % 24 || hourAt(picked.to) % 24)) return { one, text: dm(a) + ", " + hh(a) + " to " + (one ? "" : dm(b) + ", ") + hh(stamp(to)) };
  return { one, text: one ? dm(b) : (a.getMonth() === b.getMonth() && a.getFullYear() === b.getFullYear() ? a.getDate() : dm(a)) + " to " + dm(b) };
}
// The points of the chosen period: one per hour, per 6 hours or per day.
function slots() {
  const { from, to } = period(), size = to - from <= 48 ? 1 : to - from <= 240 ? 6 : 24, n = Math.ceil((to - from) / size);
  return { from, to, size, n, at: (x) => Math.floor((x - from) / size), name: (i) => { const a = stamp(from + i * size), b = stamp(from + i * size + size); return size === 24 ? dd(a) : dd(a) + ", " + hh(a) + " to " + hh(b); }, tick: (i) => { const a = stamp(from + i * size); return size === 1 ? hh(a) : a.toLocaleDateString("en-GB", { day: "numeric", month: "short" }); } };
}
function series(ps, key) {
  const s = slots(), { shift } = period(), back = s.from - shift, v = new Array(s.n).fill(0); let prev = 0;
  for (const p of ps) p.hours[key].forEach((a, x) => { if (x >= s.from && x < s.to) v[s.at(x)] += a; if (back >= 0 && x >= back && x < s.to - shift) prev += a; });
  return { v, total: v.reduce((a, b) => a + b, 0), prev };
}
// A period that starts at midnight and runs until now is compared up to the same hour, and says so.
const before = () => {
  const { from, to, key, shift } = period(); if (key === "today") return "yesterday by this time"; if (key === "custom" && to === HOURS && !(from % 24) && shift !== to - from) return `the same time ${shift / 24} days earlier`;
  return "the " + (shift === 24 ? "day" : shift === 168 ? "week" : shift % 24 ? (shift === 1 ? "hour" : shift + " hours") : shift / 24 + " days") + " before";
};
function change(now, prev) {
  const { from, key, shift } = period();
  if (key === "all") return "since " + FIRSTDAY; if (from - shift < 0) return "nothing earlier to compare with"; if (!prev) return now ? "none " + before() : ""; const d = Math.round((now - prev) / prev * 100);
  return !d ? "same as " + before() : now > prev * 4 ? Math.round(now / prev) + " times " + before() : Math.abs(d) + "% " + (d > 0 ? "more" : "less") + " than " + before();
}
const openView = () => document.querySelector(".view:not([hidden])");
function pickSeg(name, opts, cur, fn) {
  const g = el("div", "seg"); g.setAttribute("role", "group"); g.setAttribute("aria-label", name);
  for (const [v, t] of opts) { const b = el("button", "", t); b.setAttribute("aria-pressed", String(v === cur)); b.onclick = () => { const o = openView(), y = o.scrollTop; fn(v); route(); o.scrollTop = y; const n = [...o.querySelectorAll(".seg button")].find((x) => x.textContent === t); if (n) n.focus({ preventScroll: true }); }; g.append(b); }
  return g;
}

/* ---------- the period control: a button with the dates, arrows, and a menu with presets and a calendar ---------- */
// The menu sits in the top layer, because a pane cuts off what sticks out of it.
const pickm = el("div", "pickm"); pickm.popover = "auto"; pickm.setAttribute("role", "dialog"); pickm.setAttribute("aria-label", "Period"); document.body.append(pickm);
let pickBtn = null;
const pickOpen = () => pickm.matches(":popover-open"), shutPick = () => { if (pickOpen()) pickm.hidePopover(); };
pickm.addEventListener("beforetoggle", (e) => { if (e.newState === "closed" && pickBtn) pickBtn.setAttribute("aria-expanded", "false"); });
addEventListener("scroll", (e) => { if (e.target.classList && e.target.classList.contains("view")) shutPick(); }, true);
addEventListener("resize", shutPick);
// Changes the period and draws the view again. k: the button of the control that gets the focus.
function repick(fn, k) {
  const o = openView(), y = o.scrollTop; fn(); shutPick();
  if (o.id === "graph") { rebuildAll(false); sidebar(here); } else { graphStale = true; route(); }
  o.scrollTop = y; const n = o.querySelector(`.picker [data-k="${k}"]:not(:disabled)`) || o.querySelector(".picker [data-k=main]"); if (n) n.focus({ preventScroll: true });
}
function periodPick() {
  const p = period(), custom = p.key === "custom", g = el("div", "seg picker" + (custom ? "" : " preset")); g.setAttribute("role", "group"); g.setAttribute("aria-label", "Period");
  const btn = (k, ic, title, off, fn) => { const b = el("button", "icb"); b.dataset.k = k; b.append(icon(ic)); b.title = title; b.setAttribute("aria-label", title); b.disabled = off; b.onclick = () => repick(fn, k); g.append(b); };
  if (custom) btn("x", "x", "Back to " + PRESETS[lastPreset][0].toLowerCase(), false, () => setPreset(lastPreset));
  btn("back", "back", "Period before", p.from === 0, () => stepPeriod(-1));
  const main = el("button", "pk"); main.dataset.k = "main"; main.append(icon("calendar")); if (!custom) main.append(el("span", "", PRESETS[p.key][0])); main.append(el("span", "pkd", dates().text), icon("down"));
  main.setAttribute("aria-haspopup", "dialog"); main.setAttribute("aria-expanded", "false"); main.popoverTargetElement = pickm; main.onclick = (e) => { e.preventDefault(); pickOpen() ? shutPick() : openPick(main); }; g.append(main);
  btn("next", "next", "Period after", p.to >= HOURS, () => stepPeriod(1));
  return g;
}
// Presets on one side, a month on the other. The first day clicked and the second make a custom period.
function openPick(anchor) {
  const { from, to, key } = period(), lo = Math.floor(from / 24), hi = Math.floor((to - 1) / 24), dayOfDate = (d) => dayNumber(d) - dayNumber(H0), month = stamp(hi * 24);
  let first = null; month.setDate(1);
  const list = el("div", "presets"), cal = el("div", "cal"), head = el("div", "calh"), title = el("b"), days = el("div", "cal7"), say = el("p", "calsay", "Pick a first and a last day"); say.setAttribute("aria-live", "polite");
  for (const [k, [name]] of Object.entries(PRESETS)) { const b = el("button", "", name); b.setAttribute("aria-pressed", String(k === key)); b.onclick = () => repick(() => setPreset(k), "main"); list.append(b); }
  const mark = () => { for (const b of days.querySelectorAll("button")) { const k = +b.dataset.d, a = first ?? lo, z = first ?? hi; b.className = k === a || k === z ? "end" : k > a && k < z ? "mid" : ""; b.setAttribute("aria-pressed", String(k >= a && k <= z)); } };
  const arrow = (dir, ic, name) => { const b = el("button", "iconbtn"); b.append(icon(ic)); b.title = name; b.setAttribute("aria-label", name); b.onclick = () => { month.setMonth(month.getMonth() + dir); draw(); if (b.disabled) (dir < 0 ? next : prev).focus(); }; return b; };
  const prev = arrow(-1, "back", "Month before"), next = arrow(1, "next", "Month after");
  const draw = () => {
    const y = month.getFullYear(), m = month.getMonth(); title.textContent = month.toLocaleDateString("en-GB", { month: "long", year: "numeric" });
    days.replaceChildren(...["Mo", "Tu", "We", "Th", "Fr", "Sa", "Su"].map((w) => el("i", "", w)));
    for (let i = (month.getDay() + 6) % 7; i > 0; i--) days.append(el("span"));
    for (let n = 1, count = new Date(y, m + 1, 0).getDate(); n <= count; n++) {
      const date = new Date(y, m, n), k = dayOfDate(date), b = el("button", "", n); b.dataset.d = k; b.disabled = k < 0 || k > LASTDAY; b.setAttribute("aria-label", dd(date)); days.append(b);
      b.onclick = () => { if (first === null) { first = k; mark(); say.textContent = "From " + dm(date) + ". Now pick the last day"; } else repick(() => setCustom(Math.min(first, k) * 24, (Math.max(first, k) + 1) * 24), "main"); };
    }
    prev.disabled = dayOfDate(month) <= 0; next.disabled = dayOfDate(new Date(y, m + 1, 1)) > LASTDAY; mark();
  };
  head.append(prev, title, next); cal.append(head, days, say); pickm.replaceChildren(list, cal); draw();
  pickBtn = anchor; pickm.showPopover(); anchor.setAttribute("aria-expanded", "true");
  // Under the button, right edges lined up, kept inside the window.
  const r = anchor.getBoundingClientRect(), w = pickm.offsetWidth, h = pickm.offsetHeight;
  pickm.style.left = clamp(r.right - w, 8, Math.max(8, innerWidth - w - 8)) + "px"; pickm.style.top = clamp(r.bottom + 6, 8, Math.max(8, innerHeight - h - 8)) + "px";
  (list.querySelector("[aria-pressed=true]") || list.firstChild).focus({ preventScroll: true });
}

/* ---------- charts: plain SVG, sized to their box ---------- */
const niceTop = (m) => { if (m <= 0) return 1; const e = Math.pow(10, Math.floor(Math.log10(m))); return [1, 1.2, 1.6, 2, 2.4, 3, 4, 5, 6, 8, 10].map((x) => x * e).find((x) => x >= m * .999); };
// paint() draws the marks, tip() fills the tooltip for one slot.
function plot(H, max, axis, name, bare, paint, tip) {
  const box = el("div", "plot"), svg = sv("svg", { role: "img", "aria-label": name, tabindex: 0 }), t = el("div", "tip"), s = slots(); box.style.height = H + "px"; t.hidden = true; box.append(svg, t);
  let W = 0, L = 0, at = -1, drag = null; const base = H - (bare ? 1 : 18), X = (i) => L + (W - L) * (i + .5) / s.n, y = (v) => base - v / max * (base - 6);
  const render = () => {
    W = box.clientWidth; if (!W) return; svg.replaceChildren(); L = bare ? 0 : 42;
    if (bare) svg.append(sv("line", { class: "gl", x1: 0, x2: W, y1: base, y2: base }));
    else {
      for (const f of [0, .5, 1]) { svg.append(sv("line", { class: "gl", x1: L, x2: W, y1: y(max * f), y2: y(max * f) })); const l = sv("text", { x: L - 8, y: y(max * f) + 4, "text-anchor": "end" }); l.textContent = axis(max * f); svg.append(l); }
      const every = Math.ceil(s.n / Math.max(2, Math.floor((W - L) / 80)));
      for (let i = 0; i < s.n; i += every) { if (i && X(i) > W - 20) continue; const l = sv("text", { x: i ? X(i) : L, y: H - 2, "text-anchor": i ? "middle" : "start" }); l.textContent = s.tick(i); svg.append(l); }
    }
    paint(svg, { W, L, base, X, y, at, step: (W - L) / s.n });
    // drag: where the press was and where the pointer is, both measured in the chart.
    if (drag && Math.abs(drag[1] - drag[0]) >= 6) { const [i, j] = under(...drag), step = (W - L) / s.n; svg.append(sv("rect", { class: "band", x: L + i * step, width: (j - i + 1) * step, y: 4, height: base - 4 })); }
    if (at < 0) { t.hidden = true; return; }
    t.replaceChildren(el("span", "", s.name(at))); tip(t, at); t.hidden = false; const w = t.offsetWidth, x = X(at) + 12 + w > W ? X(at) - 12 - w : X(at) + 12; t.style.left = clamp(x, 0, Math.max(0, W - w)) + "px"; t.style.top = "0px";
  };
  const set = (i) => { if (i !== at) { at = i; render(); } };
  const px = (e) => e.clientX - svg.getBoundingClientRect().left, slot = (x) => clamp(Math.floor((x - L) / (W - L) * s.n), 0, s.n - 1), under = (a, b) => [slot(Math.min(a, b)), slot(Math.max(a, b))];
  svg.onpointermove = (e) => { const x = px(e); if (!drag) return set(slot(x)); drag[1] = x; at = slot(x); render(); }; svg.onpointerleave = svg.onblur = () => set(-1);
  // A drag makes the slots under it the period.
  if (s.n > 1) svg.classList.add("drag");
  svg.onpointerdown = (e) => { if (e.button || s.n < 2) return; drag = [px(e), px(e)]; svg.setPointerCapture(e.pointerId); };
  svg.onpointercancel = () => { drag = null; render(); };
  svg.onpointerup = (e) => {
    if (!drag) return; const a = drag[0], b = px(e); drag = null; if (Math.abs(b - a) < 6) return render();
    // The last slot may run past the period it was drawn for.
    const [i, j] = under(a, b); let end = s.from + (j + 1) * s.size; if (end > s.to && s.to < HOURS) end = s.to;
    repick(() => setCustom(s.from + i * s.size, end), "main");
  };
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

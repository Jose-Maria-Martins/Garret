"use strict";
/* ---------- timeline ---------- */
// tDay null means today, which moves by itself.
let tDay = null, tZoom = null; const KINDS = [["r", "Read"], ["w", "Wrote"], ["shell", "Commands"], ["web", "Web"], ["mcp", "MCP and skills"], ["other", "Other tools"]], kindOf = (s) => s.k === "skill" ? "mcp" : s.k;
function timelinePage() {
  const day = tDay == null || tDay > LASTDAY ? LASTDAY : Math.max(0, tDay), go2 = (d) => { tDay = d === LASTDAY ? null : d; tZoom = null; route(); };
  const nav = el("div", "seg"), step1 = (d, ic, t) => { const b = el("button", "icb"); b.append(icon(ic)); b.title = t; b.setAttribute("aria-label", t); b.disabled = day + d < 0 || day + d > LASTDAY; b.onclick = () => go2(day + d); return b; }; nav.append(step1(-1, "back", "Day before"), step1(1, "next", "Day after"));
  const g = pageTop("Timeline", nav), days = new Array(LASTDAY + 1).fill(0); for (const s of STEPS) days[dayOf(s.t)]++;
  const strip = el("div", "days"), top = Math.max(...days), every2 = Math.ceil(days.length / 31); strip.style.gridTemplateColumns = `repeat(${Math.max(28, days.length)}, minmax(0, 1fr))`; days.forEach((n, d) => { const b = el("button"), i = el("i"); i.style.height = n ? Math.max(3, n / top * 44) + "px" : "1px"; b.append(i, el("span", "", (LASTDAY - d) % every2 ? "" : stamp(d * 24).getDate())); b.title = `${dd(stamp(d * 24))}, ${plural(n, "action")}`; b.setAttribute("aria-label", b.title); b.setAttribute("aria-pressed", String(d === day)); b.onclick = () => go2(d); strip.append(b); });
  g.append(pane("Pick a day", [strip], { note: "Actions per day" }));
  const all = STEPS.filter((s) => dayOf(s.t) === day), cs = [...new Set(all.map((s) => s.c))], label = dd(stamp(day * 24)); if (!all.length) return g.append(pane(label, [el("p", "mu", "No agent worked on this day. Pick a taller bar above.")], { mt: true }));
  const T0 = tZoom ? tZoom[0] : Math.floor(Math.min(...all.map((s) => s.t)) / 60) * 60, T1 = tZoom ? tZoom[1] : Math.ceil((Math.max(...all.map((s) => s.t)) + 1) / 60) * 60, vis = all.filter((s) => s.t >= T0 && s.t <= T1);
  const box = el("div", "lanes"), leg = el("div", "leg"); for (const [k, n] of KINDS) { const x = el("span"); x.append(el("i", "mk " + k), `${n} ${whole(vis.filter((s) => kindOf(s) === k).length)}`); leg.append(x); } { const x = el("span"); x.append(el("i", "tickbad"), "Failed " + vis.filter((s) => s.fail).length); leg.append(x); }
  const draw = () => {
    const W = box.clientWidth; if (!W) return; const L = W < 560 ? 96 : 190, R = 10, row = 34, H = 22 + cs.length * row, X = (t) => L + (t - T0) / (T1 - T0) * (W - L - R), svg = sv("svg", { width: W, height: H, role: "group", "aria-label": "Steps per chat over the day" });
    const mins = T1 - T0, every = [1, 2, 5, 10, 15, 30, 60, 120, 180, 240].find((m) => mins / m <= (W - L) / 58) || 240; for (let t = Math.ceil(T0 / every) * every; t <= T1; t += every) { svg.append(sv("line", { class: "gl", x1: X(t), x2: X(t), y1: 18, y2: H })); if (X(t) < W - 22) { const l = sv("text", { x: X(t), y: 11, "text-anchor": "middle" }); l.textContent = clock(t); svg.append(l); } }
    cs.forEach((c, i) => {
      const y = 24 + i * row, clip = el("button", "lname"); clip.append(el("span", "tr blk", c.name), el("small", "tr blk", c.p.name)); clip.style.top = y - 4 + "px"; clip.style.width = L - 14 + "px"; clip.onclick = () => openChatPage(c); clip.title = c.name; box.append(clip); svg.append(sv("rect", { class: "lane", x: L, y, width: W - L - R, height: 24, rx: 4 }));
      for (const s of vis) if (s.c === c) { const q = sv("rect", { class: "tk k-" + kindOf(s) + (s.fail ? " bad" : ""), x: X(s.t) - 1, y: s.sub ? y + 13 : y + 3, width: 2, height: s.sub ? 8 : 18 }); q.append(sv("title", {})); q.firstChild.textContent = clock(s.t) + "  " + placeOf(s); svg.append(q); }
    });
    const band = sv("rect", { class: "band", y: 18, height: H - 18, visibility: "hidden" }); svg.append(band); let from = null; const px = (e) => clamp(e.clientX - svg.getBoundingClientRect().left, L, W - R);
    svg.onpointerdown = (e) => { from = px(e); svg.setPointerCapture(e.pointerId); }; svg.onpointermove = (e) => { if (from == null) return; const a = Math.min(from, px(e)), w = Math.abs(from - px(e)); band.setAttribute("x", a); band.setAttribute("width", w); band.setAttribute("visibility", w > 4 ? "visible" : "hidden"); };
    svg.onpointerup = (e) => { if (from == null) return; const a = Math.min(from, px(e)), b = Math.max(from, px(e)), back = (x) => T0 + (x - L) / (W - L - R) * (T1 - T0); from = null; if (b - a > 6 && back(b) - back(a) > 2) { const y = $("other").scrollTop; tZoom = [back(a), back(b)]; route(); $("other").scrollTop = y; } };
    svg.onpointercancel = () => { from = null; band.setAttribute("visibility", "hidden"); }; box.replaceChildren(svg, ...box.querySelectorAll(".lname")); while (box.querySelectorAll(".lname").length > cs.length) box.querySelector(".lname").remove();
  };
  let zoomBtn = null; if (tZoom) { zoomBtn = el("button", "btn", "Show the whole day"); zoomBtn.onclick = () => { tZoom = null; route(); }; }
  g.append(pane(label, [box, leg], { note: tZoom ? clock(T0) + " to " + clock(T1) : "Drag across the lanes to zoom in", side: zoomBtn, mt: true })); new ResizeObserver(draw).observe(box);
  const rows = bundle(vis.slice().sort((a, b) => b.t - a.t)).map((l) => { const r = stepRow(l), who = el("button", "mu tr whom", l[0].c.name); who.onclick = () => openChatPage(l[0].c); r.append(who); return r; });
  g.append(pane("Steps", limited("t" + day, rows, 25, "rows"), { cls: "list", note: `${plural(vis.length, "step")}, newest first`, mt: true }));
}

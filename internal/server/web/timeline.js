"use strict";
// The Timeline view: one day as a lane per session, a tick per event. Drag across the lanes to
// zoom. A click on a tick selects the event in the list below, which holds its raw payload.
// Every value from the database is put into the page with textContent or SVG attributes.

(function () {
  const G = window.Garret;
  const el = G.el;
  const root = () => G.$("view-timeline");
  const HOUR = 3600000;
  const LISTED = new Set(["file_read", "file_write", "shell", "web_fetch", "web_search", "mcp_call", "subagent", "file_change", "prompt", "cowork_session"]);
  const LEGEND = [["read", "Read"], ["write", "Write"], ["shell", "Shell"], ["web", "Web"], ["mcp", "MCP"], ["agent", "Subagent"], ["other", "Other"]];

  let date = G.localDate(new Date());
  let day = null;      // the /api/day reply
  let zoom = null;     // [from, to] in ms, or null for the whole day
  let selected = 0;    // the selected event id
  let expanded = false;
  let seq = 0;
  let ticks = new Map();
  let rows = new Map();

  const startOf = (s) => {
    const p = s.split("-").map(Number);
    return new Date(p[0], p[1] - 1, p[2]).getTime();
  };

  function events() {
    const out = [];
    for (const s of day.sessions) {
      for (const ev of s.events) {
        if (!LISTED.has(ev.kind) || (ev.kind === "subagent" && !ev.tool_name)) continue;
        out.push({ ev, session: s, t: Date.parse(ev.ts) });
      }
    }
    return out;
  }

  function span() {
    const d0 = startOf(date);
    const d1 = new Date(d0);
    d1.setDate(d1.getDate() + 1);
    return zoom || [d0, d1.getTime()];
  }

  function controls() {
    const box = el("div", "left");
    const input = el("input");
    input.type = "date";
    input.value = date;
    input.max = G.localDate(new Date());
    input.setAttribute("aria-label", "Day");
    input.addEventListener("change", () => {
      if (input.value) go(input.value);
    });
    const today = el("button", "btn", "Today");
    today.type = "button";
    today.addEventListener("click", () => go(G.localDate(new Date())));
    box.append(input, today);
    return box;
  }

  function go(d) {
    date = d;
    zoom = null;
    selected = 0;
    expanded = false;
    load();
  }

  function laneLabel(s) {
    return G.folder(s.cwd) + " " + G.hhmm(s.start);
  }

  function chart(evs) {
    const [t0, t1] = span();
    const W = Math.max(280, (root().clientWidth || 800) - 26); // the card's padding and border
    const L = W < 520 ? 84 : 150, R = 16, TOP = 18, LANE = 22, GAP = 6;
    const sessions = day.sessions.slice().sort((a, b) => (a.start < b.start ? -1 : 1));
    const H = TOP + sessions.length * (LANE + GAP) + 4;
    const x = (t) => L + ((t - t0) / (t1 - t0)) * (W - L - R);
    const svg = G.svg("svg", { viewBox: "0 0 " + W + " " + H, class: "chart", role: "group", "aria-label": "Events per session over the day" });
    svg.style.height = H + "px";

    // Gridlines: an hour apart, or finer when zoomed in.
    const w = t1 - t0;
    const step = w > 8 * HOUR ? HOUR * (w > 16 * HOUR ? 2 : 1) : w > 2 * HOUR ? HOUR / 2 : w > 30 * 60000 ? 600000 : 60000;
    // A label every gridline, or every few on a narrow chart so they stay about 40px apart.
    const every = Math.max(1, Math.ceil(40 / ((step / w) * (W - L - R))));
    for (let t = Math.ceil(t0 / step) * step, n = 0; t <= t1; t += step, n++) {
      svg.append(G.svg("line", { x1: x(t).toFixed(1), x2: x(t).toFixed(1), y1: TOP - 4, y2: H - 4, class: "grid" }));
      if (n % every) continue;
      const d = new Date(t);
      const lab = G.svg("text", { x: x(t).toFixed(1), y: 11, "text-anchor": "middle", class: "axis" });
      lab.textContent = String(d.getHours()).padStart(2, "0") + ":" + String(d.getMinutes()).padStart(2, "0");
      svg.append(lab);
    }

    ticks = new Map();
    sessions.forEach((s, i) => {
      const y = TOP + i * (LANE + GAP);
      svg.append(G.svg("rect", { x: L, y, width: W - L - R, height: LANE, rx: 3, class: "lane-bg" }));
      const lab = G.svg("text", { x: 4, y: y + LANE / 2 + 4, class: "lane-label" });
      let text = laneLabel(s);
      const max = Math.floor((L - 8) / 6.5);
      if (text.length > max) text = text.slice(0, Math.max(1, max - 1)) + "…";
      lab.textContent = text;
      svg.append(lab);
      for (const e of evs) {
        if (e.session !== s || e.t < t0 || e.t > t1) continue;
        const tick = G.svg("rect", { x: (x(e.t) - 1).toFixed(1), y: y + 2, width: 2, height: LANE - 4, class: "tick fill-" + G.group(e.ev.kind) + (e.ev.id === selected ? " on" : ""), tabindex: "0", role: "button", "aria-label": G.clock(e.ev.ts) + " " + e.ev.kind });
        const tt = G.svg("title");
        tt.textContent = G.clock(e.ev.ts) + "  " + G.chip(e.ev.kind).textContent + "  " + G.target(e.ev);
        tick.append(tt);
        tick.addEventListener("click", () => select(e.ev.id, true));
        tick.addEventListener("keydown", (k) => { if (k.key === "Enter" || k.key === " ") { k.preventDefault(); select(e.ev.id, true); } });
        ticks.set(e.ev.id, tick);
        svg.append(tick);
      }
    });

    const now = Date.now();
    if (now >= t0 && now <= t1) svg.append(G.svg("line", { x1: x(now).toFixed(1), x2: x(now).toFixed(1), y1: TOP - 4, y2: H - 4, class: "now-line" }));

    // Drag across the lanes to zoom.
    const sel = G.svg("rect", { y: TOP - 4, height: H - TOP, class: "sel", visibility: "hidden" });
    svg.append(sel);
    const at = (ev) => {
      const r = svg.getBoundingClientRect();
      return ((ev.clientX - r.left) / r.width) * W;
    };
    svg.addEventListener("pointerdown", (down) => {
      if (down.button !== 0) return;
      const x0 = Math.min(Math.max(at(down), L), W - R);
      const move = (ev) => {
        const x1 = Math.min(Math.max(at(ev), L), W - R);
        sel.setAttribute("x", Math.min(x0, x1));
        sel.setAttribute("width", Math.abs(x1 - x0));
        sel.setAttribute("visibility", Math.abs(x1 - x0) > 4 ? "visible" : "hidden");
      };
      const up = (ev) => {
        window.removeEventListener("pointermove", move);
        window.removeEventListener("pointerup", up);
        const x1 = Math.min(Math.max(at(ev), L), W - R);
        sel.setAttribute("visibility", "hidden");
        if (Math.abs(x1 - x0) < 6) return;
        const a = t0 + ((Math.min(x0, x1) - L) / (W - L - R)) * (t1 - t0);
        const b = t0 + ((Math.max(x0, x1) - L) / (W - L - R)) * (t1 - t0);
        if (b - a < 60000) return;
        zoom = [a, b];
        render();
      };
      window.addEventListener("pointermove", move);
      window.addEventListener("pointerup", up);
    });
    return svg;
  }

  function legend() {
    const box = el("div", "legend mu");
    for (const [g, label] of LEGEND) {
      const s = el("span");
      s.append(el("i", "swatch bg-" + g), label);
      box.append(s);
    }
    return box;
  }

  function listRow(e) {
    const row = el("div", "ln" + (e.ev.phase === "failed" ? " failed" : "") + (e.ev.id === selected ? " hit" : ""));
    const btn = el("button", "rawbtn");
    btn.type = "button";
    const text = el("span", "mono tr", G.target(e.ev));
    text.style.display = "block";
    btn.append(text);
    G.rawToggle(btn, row, e.ev);
    row.append(el("span", "mono mu", G.clock(e.ev.ts)), G.chip(e.ev.kind), el("span", "mu tr", G.folder(e.session.cwd)), btn);
    rows.set(e.ev.id, row);
    return row;
  }

  function list(evs) {
    const [t0, t1] = span();
    const shown = evs.filter((e) => e.t >= t0 && e.t <= t1).sort((a, b) => b.t - a.t || b.ev.id - a.ev.id);
    const box = el("div");
    rows = new Map();
    if (!shown.length) {
      box.append(G.empty("No events in this window."));
      return box;
    }
    const limit = expanded ? shown.length : 50;
    for (const e of shown.slice(0, limit)) box.append(listRow(e));
    if (shown.length > limit) {
      const b = el("button", "btn more", "Show all " + shown.length);
      b.type = "button";
      b.addEventListener("click", () => {
        expanded = true;
        render();
      });
      box.append(b);
    }
    return box;
  }

  function select(id, scroll) {
    const prev = ticks.get(selected);
    if (prev) prev.classList.remove("on");
    const prevRow = rows.get(selected);
    if (prevRow) prevRow.classList.remove("hit");
    selected = id;
    if (!rows.has(id)) {
      expanded = true;
      render();
    }
    const t = ticks.get(id), r = rows.get(id);
    if (t) t.classList.add("on");
    if (r) {
      r.classList.add("hit");
      if (scroll) r.scrollIntoView({ block: "nearest" });
    }
  }

  function render() {
    if (!day) return;
    const box = root();
    box.replaceChildren();
    const when = new Date(startOf(date)).toLocaleDateString(undefined, { weekday: "long", day: "numeric", month: "long" });
    box.append(G.pageHead("Timeline", when, controls()));
    const evs = events();
    if (!day.sessions.length || !evs.length) {
      box.append(G.empty(date === G.localDate(new Date()) ? "Nothing recorded yet today. Pick another day, or start Claude Code." : "Nothing recorded on this day. Pick another one."));
      return;
    }
    box.append(el("p", "note", "One lane per session, one tick per event. Drag across the lanes to zoom, click a tick to see the event."));
    const card = el("div", "card");
    card.append(chart(evs), legend());
    box.append(card);
    if (zoom) {
      const z = el("div", "zoomrow");
      const reset = el("button", "btn", "Reset zoom");
      reset.type = "button";
      reset.addEventListener("click", () => {
        zoom = null;
        render();
      });
      z.append(reset, el("span", "mu", G.hhmm(zoom[0]) + " to " + G.hhmm(zoom[1])));
      box.append(z);
    }
    const [t0, t1] = span();
    const n = evs.filter((e) => e.t >= t0 && e.t <= t1).length;
    box.append(el("div", "h", "Events"), el("p", "mu", n + (n === 1 ? " event" : " events")));
    box.append(list(evs));
  }

  async function load() {
    const my = ++seq;
    root().replaceChildren(G.empty("Loading..."));
    try {
      const d = await G.api("/api/day?date=" + encodeURIComponent(date));
      if (my !== seq) return;
      day = d;
      render();
    } catch (e) {
      if (my !== seq) return;
      root().replaceChildren(G.empty("Could not load the day: " + e.message));
    }
  }

  let resizeTimer = 0;
  window.addEventListener("resize", () => {
    if (G.current !== "timeline") return;
    clearTimeout(resizeTimer);
    resizeTimer = setTimeout(render, 150);
  });

  G.views.timeline = {
    show() {
      date = G.localDate(new Date());
      zoom = null;
      selected = 0;
      expanded = false;
      load();
    },
    hide() { seq++; },
    rerender: render,
  };
})();

"use strict";
// The Models view: what the models cost per day and in total, from Claude Code telemetry.
// Every value from the database is put into the page with textContent or SVG attributes.

(function () {
  const G = window.Garret;
  const el = G.el;
  const root = () => G.$("view-models");
  let data = null;
  let seq = 0;

  const FAMS = [["opus", "Opus"], ["sonnet", "Sonnet"], ["haiku", "Haiku"], ["other", "Other"]];

  const dayOf = (s) => {
    const p = s.split("-").map(Number);
    return new Date(p[0], p[1] - 1, p[2]);
  };

  function tiles() {
    const t = data.total;
    const has = t.requests > 0;
    const tokens = t.input_tokens + t.output_tokens + t.cache_read_tokens + t.cache_creation_tokens;
    return G.tiles([
      ["Cost (API prices)", has ? G.money(t.cost_usd) : "–", G.rangeName()],
      ["Requests", String(t.requests), has ? G.money(t.cost_usd / t.requests) + " per request" : "no telemetry"],
      ["Tokens", has ? G.kfmt(tokens) : "–", has ? G.kfmt(t.output_tokens) + " output" : ""],
      ["Cache hit", has ? G.cacheHit(t) + "%" : "–", "of input tokens"],
    ]);
  }

  // Stacked bars: one per day, a segment per model, sized by cost.
  function chart() {
    const W = 640, H = 200, L = 46, B = 22, T = 8, R = 6;
    const days = data.days;
    let max = 0;
    for (const d of days) max = Math.max(max, d.models.reduce((n, m) => n + m.cost_usd, 0));
    const svg = G.svg("svg", { viewBox: "0 0 " + W + " " + H, class: "chart", role: "img", "aria-label": "Cost per day by model" });
    const plotH = H - B - T;
    for (const frac of [0, 0.5, 1]) {
      const y = T + plotH - plotH * frac;
      svg.append(G.svg("line", { x1: L, x2: W - R, y1: y, y2: y, class: "grid" }));
      const lab = G.svg("text", { x: L - 6, y: y + 4, "text-anchor": "end", class: "axis" });
      lab.textContent = G.money(max * frac);
      svg.append(lab);
    }
    const slot = (W - L - R) / days.length;
    const bw = Math.max(2, Math.min(34, slot * 0.7));
    const every = Math.max(1, Math.ceil(days.length / 8));
    days.forEach((d, i) => {
      const x = L + slot * i + (slot - bw) / 2;
      let y = T + plotH;
      for (const m of d.models) {
        if (m.cost_usd <= 0 || max <= 0) continue;
        const h = (m.cost_usd / max) * plotH;
        y -= h;
        const r = G.svg("rect", { x: x.toFixed(1), y: y.toFixed(1), width: bw.toFixed(1), height: Math.max(h, 0.5).toFixed(1), class: "fill-" + G.family(m.model) });
        const tt = G.svg("title");
        tt.textContent = G.modelShort(m.model) + " · " + G.shortDate(dayOf(d.date)) + " · " + G.money(m.cost_usd);
        r.append(tt);
        svg.append(r);
      }
      if (i % every === 0 || i === days.length - 1) {
        const lab = G.svg("text", { x: (x + bw / 2).toFixed(1), y: H - 6, "text-anchor": "middle", class: "axis" });
        lab.textContent = G.shortDate(dayOf(d.date));
        svg.append(lab);
      }
    });
    return svg;
  }

  function legend() {
    const used = new Set();
    for (const d of data.days) for (const m of d.models) used.add(G.family(m.model));
    const box = el("div", "legend mu");
    for (const [f, label] of FAMS) {
      if (!used.has(f)) continue;
      const s = el("span");
      s.append(el("i", "swatch fam-" + f), label);
      box.append(s);
    }
    return box;
  }

  // Main loop against subagents, from the telemetry's agent name.
  function split() {
    let main = 0, sub = 0;
    for (const a of data.by_agent) {
      if (a.agent_name) sub += a.cost_usd;
      else main += a.cost_usd;
    }
    const total = main + sub;
    if (total <= 0) return null;
    const card = el("div", "card");
    const bar = el("div", "bar");
    const a = el("span", "bg-read");
    a.style.width = (main / total) * 100 + "%";
    const b = el("span", "bg-agent");
    b.style.width = (sub / total) * 100 + "%";
    bar.append(a, b);
    const row = el("div", "row");
    row.append(el("span", "lb", "Main loop " + G.money(main) + " (" + Math.round((main / total) * 100) + "%)"), el("span", "lb", "Subagents " + G.money(sub) + " (" + Math.round((sub / total) * 100) + "%)"));
    card.append(row, bar);
    return card;
  }

  function perModel() {
    const by = new Map();
    const rows = [];
    for (const a of data.by_agent) {
      let r = by.get(a.model);
      if (!r) {
        r = { model: a.model, requests: 0, cost_usd: 0, input_tokens: 0, output_tokens: 0, cache_read_tokens: 0, cache_creation_tokens: 0 };
        by.set(a.model, r);
        rows.push(r);
      }
      for (const k of ["requests", "cost_usd", "input_tokens", "output_tokens", "cache_read_tokens", "cache_creation_tokens"]) r[k] += a[k];
    }
    return G.table([
      { label: "Model", key: (r) => G.modelShort(r.model), cell: (r) => G.modelBadge(r.model || "unknown") },
      { label: "Requests", key: (r) => r.requests, cell: (r) => r.requests, num: true },
      { label: "Input", key: (r) => r.input_tokens, cell: (r) => G.kfmt(r.input_tokens), num: true },
      { label: "Output", key: (r) => r.output_tokens, cell: (r) => G.kfmt(r.output_tokens), num: true },
      { label: "Cache hit", key: (r) => G.cacheHit(r), cell: (r) => G.cacheHit(r) + "%", num: true },
      { label: "Cost", key: (r) => r.cost_usd, cell: (r) => G.money(r.cost_usd), num: true },
    ], rows, { sort: 5 });
  }

  function render() {
    if (!data) return;
    const box = root();
    box.replaceChildren();
    box.append(G.pageHead("Models", G.rangeName(), G.rangeBar()));
    if (!data.total.requests) {
      box.append(G.empty("No usage in this range. Cost and tokens come from Claude Code telemetry, which Garret receives once it is on: run garret install claude-code --telemetry."));
      box.append(el("p", "note", "Figures from Claude Code telemetry. Cowork does not report its model."));
      return;
    }
    box.append(tiles());
    const c = el("div", "card");
    c.append(el("div", "h first", "Cost per day"), chart(), legend());
    box.append(c);
    const s = split();
    if (s) box.append(el("div", "h", "Main loop and subagents"), s);
    box.append(el("div", "h", "Each model"), perModel());
    box.append(el("p", "note", "Figures from Claude Code telemetry. Cowork does not report its model."));
  }

  async function load() {
    const my = ++seq;
    root().replaceChildren(G.empty("Loading..."));
    try {
      const q = await G.rangeQuery();
      const d = await G.api("/api/models?" + q);
      if (my !== seq) return;
      data = d;
      render();
    } catch (e) {
      if (my !== seq) return;
      root().replaceChildren(G.empty("Could not load the models: " + e.message));
    }
  }

  G.views.models = {
    show: load,
    hide() { seq++; },
    rerender: render,
  };
})();

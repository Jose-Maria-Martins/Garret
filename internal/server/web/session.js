"use strict";
// One session: header, figures, model share, and tabs for prompts, files, sites, commands
// and subagents. Every value from the database is put into the page with textContent.

(function () {
  const G = window.Garret;
  const el = G.el;
  const root = () => G.$("view-session");
  let d = null;
  let tab = "prompts";
  let seq = 0;

  function header() {
    const card = el("div", "card");
    const row = el("div", "row");
    const left = el("div", "left");
    left.append(G.icon("folder", 16), el("b", "fold tr", G.folder(d.cwd)), G.surfaceBadge(d.surface, d.cowork));
    if (d.cowork) left.append(el("span", "bd", "model not reported"));
    else if (d.model) left.append(G.modelBadge(d.model));
    const facts = [G.when(d.start), G.dur(Date.parse(d.end) - Date.parse(d.start))];
    if (d.usage && d.usage.requests > 0) facts.push(G.money(d.usage.cost_usd));
    row.append(left, el("span", "mono", facts.join(" · ")));
    card.append(row);
    if (!G.pres && d.title) card.append(el("div", "mu tr", d.title));
    return card;
  }

  function figures() {
    const u = d.usage;
    const has = u && u.requests > 0;
    return G.tiles([
      ["Length", G.dur(Date.parse(d.end) - Date.parse(d.start)), G.when(d.start) + " to " + G.hhmm(d.end)],
      ["Cost (API prices)", has ? G.money(u.cost_usd) : "–", has ? u.requests + " requests" : "no telemetry"],
      ["Tool calls", String(d.tools), d.prompts.filter((p) => p.ts).length + " prompts"],
      ["Files", String(d.files.length), "read, written or changed"],
      ["Sites", String(d.sites.length), "fetched or named"],
    ], "c5");
  }

  function share() {
    const u = d.usage;
    if (!u || !u.models.length) return null;
    const total = u.models.reduce((n, m) => n + m.cost_usd, 0);
    if (total <= 0) return null;
    const box = el("div", "card");
    const row = el("div", "row");
    row.append(el("span", "lb", "Model share"));
    const bar = el("div", "bar grow");
    const parts = [];
    for (const m of u.models) {
      const pct = (m.cost_usd / total) * 100;
      const seg = el("span", "fam-" + G.family(m.model));
      seg.style.width = pct + "%";
      seg.title = G.modelShort(m.model) + " " + Math.round(pct) + "%";
      bar.append(seg);
      parts.push(G.modelShort(m.model).split(" ")[0] + " " + Math.round(pct) + "%");
    }
    row.append(bar, el("span", "mu", parts.join(" · ")));
    box.append(row);
    return box;
  }

  function eventRow(ev) {
    const row = el("div", "st" + (ev.phase === "failed" ? " failed" : ""));
    const text = el("span", "tr");
    text.append(el("span", "mono", G.target(ev)));
    if (ev.tool_name && !G.pres && ev.kind !== "file_change") text.append(el("span", "mu", "  " + ev.tool_name));
    const raw = el("button", "rawbtn", "raw");
    raw.type = "button";
    G.rawToggle(raw, row, ev);
    row.append(el("span", "mono mu", G.clock(ev.ts)), G.chip(ev.kind), text, raw);
    return row;
  }

  function prompts() {
    const box = el("div");
    if (G.pres) box.append(el("p", "note", "Prompt text is hidden in presentation mode."));
    if (!d.prompts.length) {
      box.append(G.empty("No tool calls recorded for this session."));
      return box;
    }
    let n = 0;
    for (const p of d.prompts) {
      const card = el("div", "pr");
      const head = el("div", "row");
      let label;
      if (p.ts) {
        n++;
        label = G.pres ? "Prompt " + n : p.text || "(empty prompt)";
      } else {
        label = "Before the first prompt";
      }
      const t = el("span", p.ts ? "fold tr" : "mu", label);
      if (!G.pres && p.ts) t.title = p.text;
      head.append(t, el("span", "mu", p.ts ? G.hhmm(p.ts) + " · " + p.events.length + " events" : p.events.length + " events"));
      card.append(head);
      G.showAll(card, p.events, eventRow);
      box.append(card);
    }
    return box;
  }

  function files() {
    if (!d.files.length) return G.empty("No files read, written or changed.");
    return G.table([
      { label: "File", key: (f) => G.path(f.name).toLowerCase(), cell: (f) => {
        const s = el("span", "mono tr", G.path(f.name));
        if (!G.pres) s.title = f.name;
        return s;
      }, cls: "name" },
      { label: "Read", key: (f) => f.reads, cell: (f) => f.reads || "", num: true },
      { label: "Written", key: (f) => f.writes, cell: (f) => f.writes || "", num: true },
      { label: "Changed", key: (f) => f.changes, cell: (f) => f.changes || "", num: true },
    ], d.files, { sort: 1 });
  }

  function sites() {
    if (!d.sites.length) return G.empty("No sites fetched or named in commands.");
    return G.table([
      { label: "Site", key: (s) => s.name, cell: (s) => s.name, cls: "mono" },
      { label: "Calls", key: (s) => s.count, cell: (s) => s.count, num: true },
    ], d.sites, { sort: 1 });
  }

  function commands() {
    if (G.pres) return el("p", "note", "Commands are hidden in presentation mode.");
    if (!d.commands.length) return G.empty("No commands run.");
    const box = el("div");
    G.showAll(box, d.commands, (c) => {
      const row = el("div", "row line");
      row.append(el("span", "mono tr", c.name), el("span", "mu num", c.count > 1 ? c.count + "x" : ""));
      return row;
    });
    return box;
  }

  function subagents() {
    if (!d.subagents.length) return G.empty("No subagents ran in this session.");
    return G.table([
      { label: "Type", key: (r) => r.type, cell: (r) => r.type },
      { label: "Model", key: (r) => r.model || "", cell: (r) => (r.model ? G.modelBadge(r.model) : "") },
      { label: "What for", key: (r) => r.description || "", cell: (r) => (G.pres ? "" : r.description || ""), cls: "name" },
      { label: "Started", key: (r) => r.start, cell: (r) => G.when(r.start), cls: "mono" },
      { label: "Length", key: (r) => (r.end ? Date.parse(r.end) - Date.parse(r.start) : Infinity), cell: (r) => (r.running ? "running" : r.end ? G.dur(Date.parse(r.end) - Date.parse(r.start), true) : ""), num: true },
    ], d.subagents, { sort: 3 });
  }

  function tabs() {
    const list = [
      ["prompts", "Prompts", d.prompts.filter((p) => p.ts).length],
      ["files", "Files", d.files.length],
      ["sites", "Sites", d.sites.length],
      ["commands", "Commands", d.commands.length],
      ["subagents", "Subagents", d.subagents.length],
    ];
    const bar = el("div", "tabs");
    bar.setAttribute("role", "tablist");
    for (const [key, label, n] of list) {
      const b = el("button", "", label + " " + n);
      b.type = "button";
      b.setAttribute("role", "tab");
      b.setAttribute("aria-selected", key === tab ? "true" : "false");
      b.addEventListener("click", () => {
        tab = key;
        render();
      });
      bar.append(b);
    }
    return bar;
  }

  function render() {
    const box = root();
    if (!d) return;
    box.replaceChildren();
    const back = el("a", "back", "← Sessions");
    back.href = "#sessions";
    box.append(back, header(), figures());
    const s = share();
    if (s) box.append(s);
    box.append(tabs());
    const panel = { prompts, files, sites, commands, subagents }[tab]();
    panel.setAttribute("role", "tabpanel");
    box.append(panel);
  }

  async function load(id) {
    const my = ++seq;
    d = null;
    tab = "prompts";
    root().replaceChildren(G.empty("Loading..."));
    try {
      const r = await fetch("/api/session/" + encodeURIComponent(id), { cache: "no-store" });
      if (my !== seq) return;
      if (r.status === 404) {
        const box = root();
        box.replaceChildren();
        const back = el("a", "back", "← Sessions");
        back.href = "#sessions";
        box.append(back, G.empty("This session is not in the database."));
        return;
      }
      if (!r.ok) throw new Error(String(r.status));
      const j = await r.json();
      if (my !== seq) return;
      d = j;
      render();
    } catch (e) {
      if (my !== seq) return;
      root().replaceChildren(G.empty("Could not load the session: " + e.message));
    }
  }

  G.views.session = {
    show: load,
    hide() { seq++; },
    rerender: render,
  };
})();

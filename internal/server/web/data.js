"use strict";
// The Data view: what Garret listens to, how much it keeps, and what the agents have installed.
// Every value from the database is put into the page with textContent, never innerHTML.

(function () {
  const G = window.Garret;
  const el = G.el;
  const root = () => G.$("view-data");
  let data = null;
  let seq = 0;

  // A source row: a dot (green when working, amber when not), what it is, a detail and its state.
  function source(name, on, detail, state, warn) {
    const row = el("div", "dline");
    row.append(el("span", "dot " + (on ? "on" : warn ? "warn" : "")), el("span", "tr", name), el("span", "mu tr", detail || ""), el("span", "mu", state));
    return row;
  }

  function sources() {
    const s = data.sources;
    const box = el("div");
    for (const h of s.hooks) {
      const name = "Hooks, " + (h.agent === "claude-code" ? "Claude Code" : h.agent);
      // The detail names the settings file, so presentation mode leaves it out.
      const detail = G.pres ? "" : h.error || h.detail;
      if (h.error) box.append(source(name, false, detail, "error", true));
      else box.append(source(name, h.installed, detail, h.installed ? "installed" : "not installed", !h.installed));
    }
    box.append(source("Usage telemetry", s.telemetry.on, s.telemetry.last ? "last " + G.when(s.telemetry.last) : "nothing received yet", s.telemetry.on ? "on" : "off", !s.telemetry.on));
    box.append(source("File watcher", s.watcher.running, s.watcher.last ? "last change " + G.when(s.watcher.last) : "no changes seen yet", s.watcher.running ? "watching" : "not watching", !s.watcher.running));
    const c = s.cowork;
    box.append(source("Cowork", c.running, c.sessions > 0 ? c.sessions + " sessions seen, last " + G.when(c.last) : c.file_found ? "no sessions seen" : "session file not found", c.running ? "looking" : "not looking", !c.running));
    box.append(source("Last event", !!s.last_event, s.last_event ? G.when(s.last_event) : "none yet", s.last_event ? G.ago(s.last_event) : "", !s.last_event));
    return box;
  }

  function keeping() {
    const d = data.data, p = data.prune;
    const card = el("div", "card");
    const line = (label, value) => {
      const row = el("div", "row line");
      row.append(el("span", "lb", label), el("span", "mono", value));
      return row;
    };
    card.append(
      line("Database", G.bytes(d.db_bytes)),
      line("Write-ahead log", G.bytes(d.wal_bytes)),
      line("Full detail since", d.full_since ? G.when(d.full_since) : "no events yet"),
      line("Events since", d.events_since ? G.when(d.events_since) : "no events yet"),
    );
    const plan = el("p", "note", "Pruning is not running yet. This is a preview of what it would do with full detail for 30 days and daily totals for 365 days: it would free about " + G.bytes(p.freed) + " (" + G.bytes(p.db_before) + " now, about " + G.bytes(p.db_after) + " after), rolling up " + p.days + " days.");
    card.append(plan);
    return card;
  }

  function list(title, items, draw) {
    const card = el("div", "card");
    card.append(el("div", "lb", title));
    if (!items.length) {
      card.append(el("span", "mu", "none"));
      return card;
    }
    G.showAll(card, items, draw);
    return card;
  }

  function inventory() {
    const inv = data.inventory;
    const box = el("div", "two");
    box.append(
      list("MCP servers", inv.mcp, (m) => {
        const row = el("div", "row line");
        const left = el("span", "left");
        left.append(el("span", "tr", m.name), el("span", "bd", m.type));
        row.append(left, el("span", "mu", m.scope));
        return row;
      }),
      list("Skills", inv.skills, (s) => {
        const row = el("div", "row line");
        row.append(el("span", "tr", s.name), el("span", "mu", s.scope));
        return row;
      }),
      list("Plugins", inv.plugins, (p) => el("div", "line tr", p)),
      list("Hook events", inv.hook_events, (h) => el("div", "line tr", h)),
      list("Subagent types seen", inv.agents, (a) => el("div", "line tr", a)),
    );
    return box;
  }

  function render() {
    if (!data) return;
    const box = root();
    box.replaceChildren();
    box.append(G.pageHead("Data", "Everything stays on this computer"));
    const c = data.counts;
    box.append(G.tiles([
      ["Database", G.bytes(data.data.db_bytes), "on this computer only"],
      ["Events", String(c.events), String(c.raw_events) + " raw"],
      ["Recording since", c.first_event ? G.shortDate(c.first_event) : "–", c.last_event ? "last " + G.ago(c.last_event) : "nothing yet"],
    ], "c3"));
    box.append(el("p", "note", "Garret only listens. It never blocks or changes what an agent does, and it sends nothing off this computer."));
    box.append(el("div", "h", "Sources"), sources());
    box.append(el("div", "h", "Keeping"), keeping());
    box.append(el("div", "h", "Installed for agents"), inventory());
  }

  async function load() {
    const my = ++seq;
    root().replaceChildren(G.empty("Loading..."));
    try {
      const d = await G.api("/api/data");
      if (my !== seq) return;
      data = d;
      render();
    } catch (e) {
      if (my !== seq) return;
      root().replaceChildren(G.empty("Could not load the data page: " + e.message));
    }
  }

  G.views.data = {
    show: load,
    hide() { seq++; },
    rerender: render,
  };
})();

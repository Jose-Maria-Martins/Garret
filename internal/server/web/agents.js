"use strict";
// The Agents view: where sessions ran, which subagents were used and which MCP servers were called.
// Every value from the database is put into the page with textContent, never innerHTML.

(function () {
  const G = window.Garret;
  const el = G.el;
  const root = () => G.$("view-agents");
  let data = null;
  let seq = 0;

  const SURFACES = {
    "code-tab": ["Code tab", "terminal"],
    cli: ["CLI", "terminal"],
    cowork: ["Cowork", "briefcase"],
    "": ["Claude Code, no telemetry", "terminal"],
  };

  function surfaces() {
    const box = el("div", "three");
    for (const s of data.surfaces) {
      const [name, icon] = SURFACES[s.surface] || SURFACES[""];
      const card = el("div", "card");
      const left = el("div", "left");
      left.append(G.icon(icon, 16), el("span", "", name));
      card.append(left, el("div", "fold num", String(s.sessions) + (s.sessions === 1 ? " session" : " sessions")));
      box.append(card);
    }
    return box;
  }

  function subagents() {
    return G.table([
      { label: "Type", key: (r) => r.type, cell: (r) => r.type, cls: "name" },
      { label: "Model", key: (r) => r.model, cell: (r) => (r.model ? G.modelBadge(r.model) : "") },
      { label: "Runs", key: (r) => r.runs, cell: (r) => r.runs, num: true },
      { label: "Time", key: (r) => r.seconds, cell: (r) => (r.seconds ? G.dur(r.seconds * 1000) : ""), num: true },
      { label: "Last run", key: (r) => r.last, cell: (r) => G.when(r.last), cls: "mono" },
    ], data.subagents, { sort: 2 });
  }

  function mcp() {
    const box = el("div");
    G.showAll(box, data.mcp, (m) => {
      const card = el("div", "card");
      const row = el("div", "row");
      const left = el("div", "left");
      left.append(el("b", "fold tr", m.server), el("span", "bd", "mcp"));
      row.append(left, el("span", "mono", m.calls + (m.calls === 1 ? " call" : " calls")));
      card.append(row);
      const tools = m.tools.map((t) => t.name + (t.count > 1 ? " " + t.count : "")).join(" · ");
      card.append(el("div", "mu tr", "last " + G.when(m.last) + (tools ? " · " + tools : "")));
      return card;
    });
    return box;
  }

  function render() {
    if (!data) return;
    const box = root();
    box.replaceChildren();
    box.append(G.pageHead("Agents", G.rangeName(), G.rangeBar()));
    const sessions = data.surfaces.reduce((n, s) => n + s.sessions, 0);
    const runs = data.subagents.reduce((n, r) => n + r.runs, 0);
    const calls = data.mcp.reduce((n, m) => n + m.calls, 0);
    box.append(G.tiles([
      ["Sessions", String(sessions), G.rangeName()],
      ["Subagent runs", String(runs), data.subagents.length + " types"],
      ["MCP servers", String(data.mcp.length), "called"],
      ["MCP calls", String(calls), ""],
    ]));
    if (!sessions) {
      box.append(G.empty("No agent activity in this range. Install the hooks with garret install claude-code, then use Claude Code."));
      return;
    }
    box.append(surfaces());
    box.append(el("div", "h", "Subagents"));
    box.append(data.subagents.length ? subagents() : G.empty("No subagents ran in this range."));
    box.append(el("div", "h", "MCP servers"));
    box.append(data.mcp.length ? mcp() : G.empty("No MCP calls in this range."));
  }

  async function load() {
    const my = ++seq;
    root().replaceChildren(G.empty("Loading..."));
    try {
      const q = await G.rangeQuery();
      const d = await G.api("/api/agents?" + q);
      if (my !== seq) return;
      data = d;
      render();
    } catch (e) {
      if (my !== seq) return;
      root().replaceChildren(G.empty("Could not load the agents: " + e.message));
    }
  }

  G.views.agents = {
    show: load,
    hide() { seq++; },
    rerender: render,
  };
})();

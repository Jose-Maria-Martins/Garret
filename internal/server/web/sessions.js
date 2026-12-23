"use strict";
// The Sessions view: every session in the range, newest first. A click opens the session.
// Every value from the database is put into the page with textContent, never innerHTML.

(function () {
  const G = window.Garret;
  const el = G.el;
  const root = () => G.$("view-sessions");
  let data = null;
  let filter = "all";
  let seq = 0;

  const FILTERS = [
    ["all", "All", () => true],
    ["today", "Today", (s) => G.localDate(new Date(s.start)) === G.localDate(new Date())],
    ["code", "Code tab", (s) => !s.cowork && s.surface === "code-tab"],
    ["cli", "CLI", (s) => !s.cowork && s.surface === "cli"],
    ["cowork", "Cowork", (s) => s.cowork],
    ["sub", "With subagents", (s) => s.subagents > 0],
    ["cost", "Over US$10", (s) => s.cost_usd > 10],
  ];

  const LEGEND = [["read", "Read"], ["write", "Write"], ["shell", "Shell"], ["web", "Web"], ["mcp", "MCP"], ["agent", "Subagent"]];

  const length = (s) => Math.max(0, Date.parse(s.end) - Date.parse(s.start));

  function agentCell(s) {
    const box = el("span", "left");
    box.append(G.surfaceBadge(s.surface, s.cowork));
    if (s.cowork) box.append(el("span", "bd", "model not reported"));
    else if (s.model) box.append(G.modelBadge(s.model));
    return box;
  }

  function folderCell(s) {
    const box = el("div");
    box.append(el("div", "fold tr", G.folder(s.cwd)));
    if (!G.pres && s.title) box.append(el("div", "mu tr", s.title));
    return box;
  }

  function didCell(s) {
    const box = el("div");
    box.append(G.mixStrip(s.mix));
    box.append(el("span", "mu", s.tools + " tools · " + s.files + " files · " + s.sites + " sites"));
    return box;
  }

  function filters() {
    const box = el("div", "flt");
    box.setAttribute("role", "group");
    box.setAttribute("aria-label", "Filter sessions");
    for (const [key, label] of FILTERS) {
      const b = el("button", "fchip", label);
      b.type = "button";
      b.setAttribute("aria-pressed", key === filter ? "true" : "false");
      b.addEventListener("click", () => {
        filter = key;
        render();
      });
      box.append(b);
    }
    return box;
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

  function render() {
    if (!data) return;
    const f = FILTERS.find((x) => x[0] === filter) || FILTERS[0];
    const rows = data.filter(f[2]);
    const box = root();
    box.replaceChildren();
    box.append(G.pageHead(data.length + (data.length === 1 ? " session" : " sessions"), G.rangeName(), G.rangeBar()));
    if (!data.length) {
      box.append(G.empty("No sessions in this range. Sessions show up here once Claude Code has run with the hooks installed; Data says whether they are."));
      return;
    }
    box.append(filters(), legend());
    if (!rows.length) {
      box.append(G.empty("No session matches this filter."));
      return;
    }
    box.append(G.pane(null, { flush: true }, G.table([
      { label: "Folder", key: (s) => G.folder(s.cwd).toLowerCase(), cell: folderCell, cls: "name" },
      { label: "Agent · model", key: (s) => (s.cowork ? "cowork" : s.surface) + s.model, cell: agentCell },
      { label: "Started", key: (s) => s.start, cell: (s) => G.when(s.start), cls: "mono" },
      { label: "What it did", key: (s) => s.tools, cell: didCell },
      { label: "Length", key: length, cell: (s) => G.dur(length(s)), num: true },
      { label: "Cost", key: (s) => s.cost_usd, cell: (s) => (s.requests > 0 ? G.money(s.cost_usd) : "–"), num: true },
    ], rows, {
      sort: 2,
      onRow: (s) => { window.location.hash = "#session/" + encodeURIComponent(s.id); },
    })));
  }

  async function load() {
    const my = ++seq;
    root().replaceChildren(G.empty("Loading..."));
    try {
      const q = await G.rangeQuery();
      const d = await G.api("/api/sessions?" + q);
      if (my !== seq) return;
      data = d;
      render();
    } catch (e) {
      if (my !== seq) return;
      root().replaceChildren(G.empty("Could not load the sessions: " + e.message));
    }
  }

  G.views.sessions = {
    show: load,
    hide() { seq++; },
    rerender: render,
  };
})();

"use strict";
// The Sites view: the domains agents fetched pages from, and the searches they ran.
// Every value from the database is put into the page with textContent, never innerHTML.

(function () {
  const G = window.Garret;
  const el = G.el;
  const root = () => G.$("view-sites");
  let data = null;
  let seq = 0;

  function siteCell(s) {
    const box = el("span", "left");
    box.append(el("span", "mono tr", s.domain));
    if (s.new) box.append(el("span", "bd k-web", "New this week"));
    return box;
  }

  function visitsCell(s, max) {
    const box = el("div", "left");
    const bar = el("div", "bar grow");
    const seg = el("span", "bg-one");
    seg.style.width = (max > 0 ? (s.visits / max) * 100 : 0) + "%";
    bar.append(seg);
    box.append(bar, el("span", "mono", String(s.visits)));
    return box;
  }

  function sitesTable() {
    const max = data.sites.reduce((n, s) => Math.max(n, s.visits), 0);
    const cols = [
      { label: "Site", key: (s) => s.domain, cell: siteCell, cls: "name" },
      { label: "Visits", key: (s) => s.visits, cell: (s) => visitsCell(s, max), cls: "bars" },
      { label: "Sessions", key: (s) => s.sessions, cell: (s) => s.sessions, num: true },
    ];
    if (!G.pres) cols.push({ label: "Searches", key: (s) => s.searches, cell: (s) => s.searches || "", num: true });
    cols.push({ label: "Last", key: (s) => s.last, cell: (s) => G.when(s.last), cls: "mono" });
    return G.table(cols, data.sites, { sort: 1 });
  }

  function searches() {
    const box = el("div");
    G.showAll(box, data.searches, (q) => {
      const row = el("div", "row line");
      row.append(el("span", "tr", q.query), el("span", "mu num", (q.count > 1 ? q.count + "x · " : "") + G.when(q.last)));
      return row;
    });
    return box;
  }

  function render() {
    if (!data) return;
    const box = root();
    box.replaceChildren();
    box.append(G.pageHead("Sites", G.rangeName(), G.rangeBar()));
    box.append(el("p", "note", "Pages agents fetched and searches they ran. Only the site name is shown in presentation mode."));
    if (!data.sites.length && !data.searches.length) {
      box.append(G.empty("No sites in this range. Pages an agent fetches, and sites named in its commands, appear here."));
      return;
    }
    const fresh = data.sites.filter((s) => s.new).length;
    box.append(G.tiles([
      ["Sites", String(data.sites.length), "fetched or named in commands"],
      ["Visits", String(data.sites.reduce((n, s) => n + s.visits, 0)), ""],
      ["New this week", String(fresh), "first seen in the last 7 days"],
    ], "Totals"));
    if (data.sites.length) box.append(G.pane("Sites", { flush: true }, sitesTable()));
    if (!G.pres) {
      box.append(G.pane("Searches", {}, data.searches.length ? searches() : G.empty("No web searches in this range.")));
    }
  }

  async function load() {
    const my = ++seq;
    root().replaceChildren(G.empty("Loading..."));
    try {
      const q = await G.rangeQuery();
      const d = await G.api("/api/sites?" + q);
      if (my !== seq) return;
      data = d;
      render();
    } catch (e) {
      if (my !== seq) return;
      root().replaceChildren(G.empty("Could not load the sites: " + e.message));
    }
  }

  G.views.sites = {
    show: load,
    hide() { seq++; },
    rerender: render,
  };
})();

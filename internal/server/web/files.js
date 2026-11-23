"use strict";
// The Files view: files agents read, wrote or changed, grouped by folder, and the programs
// their commands ran. Every value from the database is put into the page with textContent.

(function () {
  const G = window.Garret;
  const el = G.el;
  const root = () => G.$("view-files");
  let data = null;
  let seq = 0;
  let sort = "used";
  const closed = new Set();

  const SORTS = [["used", "Most used"], ["name", "Name"], ["last", "Latest"]];
  const touched = (f) => f.reads + f.writes + f.changes;

  const SORT_FN = {
    used: (a, b) => touched(b) - touched(a) || (a.path < b.path ? -1 : 1),
    name: (a, b) => (G.lastSeg(a.path).toLowerCase() < G.lastSeg(b.path).toLowerCase() ? -1 : 1),
    last: (a, b) => (a.last < b.last ? 1 : a.last > b.last ? -1 : 0),
  };

  function groups() {
    const by = new Map();
    for (const f of data.files) {
      const dir = G.dirOf(f.path) || "(no folder)";
      if (!by.has(dir)) by.set(dir, []);
      by.get(dir).push(f);
    }
    const list = [...by].map(([dir, files]) => ({ dir, files: files.sort(SORT_FN[sort]) }));
    list.sort((a, b) => b.files.reduce((n, f) => n + touched(f), 0) - a.files.reduce((n, f) => n + touched(f), 0) || (a.dir < b.dir ? -1 : 1));
    return list;
  }

  function fileRow(f) {
    const row = el("div", "row line");
    const left = el("span", "left");
    const name = el("span", "mono tr", G.lastSeg(f.path));
    if (!G.pres) name.title = f.path;
    left.append(name);
    if (f.writes) left.append(el("span", "bd k-write", "Written"));
    if (f.reads) left.append(el("span", "bd k-read", "Read"));
    if (f.changes) left.append(el("span", "bd k-other", "Changed by commands"));
    if (f.new) left.append(el("span", "bd k-web", "New this week"));
    row.append(left, el("span", "mu num", touched(f) + "x · " + G.when(f.last)));
    return row;
  }

  function group(g) {
    const box = el("div");
    const head = el("button", "folder-head");
    head.type = "button";
    const shut = closed.has(g.dir);
    head.setAttribute("aria-expanded", shut ? "false" : "true");
    head.append(el("span", "caret", shut ? "▸" : "▾"), G.icon("folder", 14), el("span", "tr", G.pres ? G.lastSeg(g.dir) : g.dir), el("span", "mu", " " + g.files.length));
    head.title = G.pres ? "" : g.dir;
    const body = el("div");
    body.hidden = shut;
    G.showAll(body, g.files, fileRow);
    head.addEventListener("click", () => {
      if (closed.has(g.dir)) closed.delete(g.dir);
      else closed.add(g.dir);
      render();
    });
    box.append(head, body);
    return box;
  }

  function sorter() {
    const box = el("div", "seg");
    box.setAttribute("role", "group");
    box.setAttribute("aria-label", "Sort files");
    for (const [key, label] of SORTS) {
      const b = el("button", "", label);
      b.type = "button";
      b.setAttribute("aria-pressed", key === sort ? "true" : "false");
      b.addEventListener("click", () => {
        sort = key;
        render();
      });
      box.append(b);
    }
    return box;
  }

  function commands() {
    const box = el("div");
    G.showAll(box, data.commands, (c) => {
      const row = el("div", "row line");
      row.append(el("span", "mono", c.name), el("span", "mu num", c.count + "x"));
      return row;
    });
    return box;
  }

  function render() {
    if (!data) return;
    const box = root();
    box.replaceChildren();
    box.append(G.pageHead("Files", G.rangeName(), G.rangeBar()));
    box.append(el("p", "note", "Files agents read or wrote, and files that changed on disk with no agent write behind them (changed by commands). Only the file name is shown in presentation mode."));
    if (!data.files.length) {
      box.append(G.empty("No files in this range. Files an agent reads or writes appear here, grouped by folder."));
      return;
    }
    const w = data.files.filter((f) => f.writes).length;
    const r = data.files.filter((f) => f.reads).length;
    const c = data.files.filter((f) => f.changes).length;
    box.append(G.tiles([
      ["Files", String(data.files.length), "touched"],
      ["Written", String(w), "by an agent"],
      ["Read", String(r), "by an agent"],
      ["Changed by commands", String(c), "no agent write"],
    ]));
    const head = el("div", "row");
    head.append(el("span", "mu", "Grouped by folder"), sorter());
    box.append(head);
    const list = el("div");
    for (const g of groups()) list.append(group(g));
    box.append(list);
    if (!G.pres) {
      box.append(el("div", "h", "Commands"));
      box.append(data.commands.length ? commands() : G.empty("No commands run in this range."));
    }
  }

  async function load() {
    const my = ++seq;
    root().replaceChildren(G.empty("Loading..."));
    try {
      const q = await G.rangeQuery();
      const d = await G.api("/api/files?" + q);
      if (my !== seq) return;
      data = d;
      render();
    } catch (e) {
      if (my !== seq) return;
      root().replaceChildren(G.empty("Could not load the files: " + e.message));
    }
  }

  G.views.files = {
    show: load,
    hide() { seq++; },
    rerender: render,
  };
})();

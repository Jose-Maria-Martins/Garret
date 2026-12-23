"use strict";
// Shared helpers, the sidebar with Recents and Search, the recording line, presentation mode,
// the range control and the router.
// Every value from the database is put into the page with textContent, never innerHTML.

(function () {
  const G = (window.Garret = { views: {}, current: "", param: "", lastEvent: "", firstEvent: "", pres: false, range: "7d" });

  G.$ = (id) => document.getElementById(id);

  G.el = (tag, cls, text) => {
    const e = document.createElement(tag);
    if (cls) e.className = cls;
    if (text !== undefined) e.textContent = text;
    return e;
  };

  G.svg = (tag, attrs) => {
    const e = document.createElementNS("http://www.w3.org/2000/svg", tag);
    for (const k in attrs || {}) e.setAttribute(k, attrs[k]);
    return e;
  };

  const el = G.el;
  const pad = (n) => String(n).padStart(2, "0");

  G.localDate = (d) => d.getFullYear() + "-" + pad(d.getMonth() + 1) + "-" + pad(d.getDate());

  // HH:MM:SS in local time, 24 hours.
  G.clock = (ts) => {
    const d = new Date(ts);
    return isNaN(d) ? ts : pad(d.getHours()) + ":" + pad(d.getMinutes()) + ":" + pad(d.getSeconds());
  };

  G.hhmm = (ts) => {
    const d = new Date(ts);
    return isNaN(d) ? ts : pad(d.getHours()) + ":" + pad(d.getMinutes());
  };

  const MONTHS = ["Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"];

  // "09:12" today, "yesterday 23:10", "10 Nov 14:30" before that.
  G.when = (ts) => {
    const d = new Date(ts);
    if (isNaN(d)) return String(ts || "");
    const day = new Date(d.getFullYear(), d.getMonth(), d.getDate());
    const t = new Date();
    const today = new Date(t.getFullYear(), t.getMonth(), t.getDate());
    const diff = Math.round((today - day) / 86400000);
    const hm = pad(d.getHours()) + ":" + pad(d.getMinutes());
    if (diff === 0) return hm;
    if (diff === 1) return "yesterday " + hm;
    return d.getDate() + " " + MONTHS[d.getMonth()] + " " + hm;
  };

  G.shortDate = (ts) => {
    const d = new Date(ts);
    return isNaN(d) ? "" : d.getDate() + " " + MONTHS[d.getMonth()];
  };

  G.ago = (ts) => {
    const t = new Date(ts);
    if (isNaN(t)) return "";
    const sec = Math.max(0, Math.floor((Date.now() - t.getTime()) / 1000));
    if (sec < 60) return sec + " s ago";
    const min = Math.floor(sec / 60);
    if (min < 60) return min + " min ago";
    if (min < 1440) return Math.floor(min / 60) + " h ago";
    return Math.floor(min / 1440) + " d ago";
  };

  // "2h 14m", "6m", "4m 55s" (seconds only when asked), "40s".
  G.dur = (ms, withSeconds) => {
    const s = Math.max(0, Math.round(ms / 1000));
    const h = Math.floor(s / 3600), m = Math.floor((s % 3600) / 60), sec = s % 60;
    if (h > 0) return h + "h " + m + "m";
    if (m > 0) return m + "m" + (withSeconds && sec ? " " + sec + "s" : "");
    return sec + "s";
  };

  G.money = (n) => "US$" + n.toFixed(2);

  // Token counts: 950, 1.2k, 340k, 4.82M.
  G.kfmt = (n) => {
    if (n < 1000) return String(n);
    if (n < 10000) return (n / 1000).toFixed(1) + "k";
    if (n < 1000000) return Math.round(n / 1000) + "k";
    return (n / 1000000).toFixed(2) + "M";
  };

  G.bytes = (n) => {
    if (n < 1024) return n + " B";
    let f = n, s = "";
    for (const u of ["KB", "MB", "GB", "TB"]) {
      f /= 1024;
      s = u;
      if (f < 1024) break;
    }
    return f.toFixed(1) + " " + s;
  };

  // claude-opus-5-5 becomes "Opus 5.5". Anything that does not fit stays as it is.
  G.modelShort = (id) => {
    if (!id) return "";
    const parts = id.replace(/^claude-/, "").replace(/-\d{8}$/, "").split("-");
    const fam = parts[0], ver = parts.slice(1);
    if (!/^[a-z]+$/.test(fam) || !ver.length || !ver.every((p) => /^\d+$/.test(p))) return id;
    return fam.charAt(0).toUpperCase() + fam.slice(1) + " " + ver.join(".");
  };

  G.family = (id) => {
    const m = /opus|sonnet|haiku/.exec(String(id || "").toLowerCase());
    return m ? m[0] : "other";
  };

  // Cache hit: the share of input that came from the cache.
  G.cacheHit = (t) => {
    const den = t.input_tokens + t.cache_read_tokens + t.cache_creation_tokens;
    return den > 0 ? Math.round((t.cache_read_tokens / den) * 100) : 0;
  };

  // Presentation mode, for screenshots. localStorage may be missing or throw.
  try {
    G.pres = window.localStorage.getItem("garret.presentation") === "1";
  } catch (e) { /* the page works without it */ }
  try {
    const r = window.localStorage.getItem("garret.range");
    if (["today", "7d", "30d", "all"].includes(r)) G.range = r;
  } catch (e) { /* the page works without it */ }

  G.lastSeg = (p) => {
    const s = String(p || "").replace(/[\\/]+$/, "");
    const i = Math.max(s.lastIndexOf("/"), s.lastIndexOf("\\"));
    return i >= 0 && i < s.length - 1 ? s.slice(i + 1) : s || String(p || "");
  };

  G.path = (p) => (G.pres ? G.lastSeg(p) : p || "");

  G.dirOf = (p) => {
    const s = String(p || "");
    const i = Math.max(s.lastIndexOf("/"), s.lastIndexOf("\\"));
    return i > 0 ? s.slice(0, i) : i === 0 ? s.slice(0, 1) : "";
  };

  G.folder = (cwd) => (cwd ? G.lastSeg(cwd) : "(unknown folder)");

  G.title = (session) => (G.pres ? "" : session.title || "");

  // What to show for an event's target. In presentation mode nothing that could
  // identify a project or a person is shown: paths shrink to their last segment,
  // prompts and commands are replaced by their kind.
  G.target = (ev) => {
    const t = ev.target || "";
    if (!G.pres) return t;
    switch (ev.kind) {
      case "prompt": return "prompt";
      case "shell": return "command";
      case "web_search": return "search";
      case "file_write": return G.lastSeg(t);
      case "file_read": {
        const i = t.lastIndexOf(" in ");
        return i >= 0 ? t.slice(0, i) + " in " + G.lastSeg(t.slice(i + 4)) : G.lastSeg(t);
      }
      case "file_change": return t.split(" -> ").map(G.lastSeg).join(" -> ");
      case "cowork_session": return t.split("; ").map(G.lastSeg).join("; ");
      case "subagent": return t.split(": ")[0];
      default: return t;
    }
  };

  const KIND = {
    file_read: ["read", "read"], file_write: ["write", "write"], shell: ["shell", "shell"],
    web_fetch: ["web", "fetch"], web_search: ["web", "search"], mcp_call: ["mcp", "mcp"],
    subagent: ["agent", "subagent"], file_change: ["other", "change"], prompt: ["other", "prompt"],
    session_start: ["other", "start"], session_end: ["other", "end"],
  };

  G.group = (kind) => (KIND[kind] || ["other"])[0];

  // A coloured chip for an event kind. The colours are the same in every view.
  G.chip = (kind, label) => {
    const k = KIND[kind] || ["other", kind];
    return el("span", "chip k-" + k[0], label || k[1]);
  };

  // Surface badge: Code tab, CLI, Cowork, or plain "Claude Code" when unknown.
  G.surfaceName = (surface, cowork) => (cowork ? "Cowork" : { "code-tab": "Code tab", cli: "CLI", cowork: "Cowork" }[surface] || "Claude Code");

  G.surfaceBadge = (surface, cowork) => el("span", "bd", G.surfaceName(surface, cowork));

  // Model badge: the family is shown by a small coloured mark, unless neutral.
  G.modelBadge = (id, extra, neutral) =>
    el("span", "bd" + (neutral ? "" : " m-" + G.family(id)), G.modelShort(id) + (extra ? " · " + extra : ""));

  G.icon = (name, size) => {
    const paths = {
      folder: "M5 4h4l3 3h7a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2",
      corner: "M5 5v6a3 3 0 0 0 3 3h10M14 10l4 4-4 4",
      terminal: "M5 7l5 5-5 5M12 19h7",
      briefcase: "M5 7h14a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V9a2 2 0 0 1 2-2zM8 7V5a2 2 0 0 1 2-2h4a2 2 0 0 1 2 2v2M3 13h18",
      now: "M3 12h4l3 8l4-16l3 8h4",
      timeline: "M4 18l6-8l5 4l5-8",
      sessions: "M13 6h8M13 18h8M3 4h6v5H3zM3 15h6v5H3z",
      agents: "M5 8h14v11H5zM12 8V4M9 13h.01M15 13h.01",
      models: "M6 6h12v12H6zM10 10h4v4h-4zM3 10h3M3 14h3M18 10h3M18 14h3M10 3v3M14 3v3M10 18v3M14 18v3",
      sites: "M12 3a9 9 0 1 0 0 18a9 9 0 0 0 0-18M3 12h18M12 3c-5 5-5 13 0 18M12 3c5 5 5 13 0 18",
      files: "M14 3H7a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2V8zM14 3v5h5",
      wrapped: "M12 3a9 9 0 1 0 0 18a9 9 0 0 0 0-18M10 8.5v7l6-3.5z",
      data: "M4 6c0-4 16-4 16 0s-16 4-16 0v12c0 4 16 4 16 0V6M4 12c0 4 16 4 16 0",
      chat: "M4 5h16v11H10l-5 4v-4H4z",
      search: "M11 4.5a6.5 6.5 0 1 0 0 13a6.5 6.5 0 0 0 0-13M16 16l4.5 4.5",
      sidebar: "M5 4h14a2 2 0 0 1 2 2v12a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2M9 4v16",
      menu: "M4 7h16M4 12h16M4 17h16",
      eye: "M3 12c4-7 14-7 18 0c-4 7-14 7-18 0M12 9.4a2.6 2.6 0 1 0 0 5.2a2.6 2.6 0 0 0 0-5.2",
    };
    const s = G.svg("svg", { viewBox: "0 0 24 24", width: String(size || 16), height: String(size || 16), fill: "none", stroke: "currentColor", "stroke-width": "1.6", "stroke-linecap": "round", "stroke-linejoin": "round", "aria-hidden": "true", class: "ico" });
    s.append(G.svg("path", { d: paths[name] }));
    return s;
  };

  // A thin strip of segments sized by count. mix is {kind: calls}.
  const MIX_ORDER = ["read", "write", "shell", "web", "mcp", "agent", "other"];
  G.mixStrip = (mix) => {
    const by = {};
    for (const k in mix || {}) by[G.group(k)] = (by[G.group(k)] || 0) + mix[k];
    const strip = el("div", "strip");
    for (const g of MIX_ORDER) {
      if (!by[g]) continue;
      const s = el("span", "bg-" + g);
      s.style.flex = String(by[g]);
      strip.append(s);
    }
    return strip;
  };

  G.api = async (url) => {
    const r = await fetch(url, { cache: "no-store" });
    if (!r.ok) throw new Error(r.status + " " + (await r.text()).trim());
    return r.json();
  };

  // A page heading: title on the left, a muted line, and extra (the range control) at the right.
  G.pageHead = (title, sub, extra) => {
    const h = el("div", "phead");
    h.append(el("h1", "ptitle", title));
    if (sub) h.append(el("span", "mu", sub));
    if (extra) {
      const end = el("div", "side-end");
      end.append(extra);
      h.append(end);
    }
    return h;
  };

  // A panel with a header bar. title is text, a list of nodes, or null for no bar.
  // opts: {note: muted text, side: node at the right of the bar, flush: no body padding}.
  G.pane = (title, opts, ...nodes) => {
    opts = opts || {};
    const pane = el("section", "pane");
    if (title !== null && title !== undefined) {
      const bar = el("div", "ph"), h = el("h2");
      h.append(...[].concat(title));
      bar.append(h);
      if (opts.note) bar.append(el("span", "mu", opts.note));
      if (opts.side) {
        opts.side.classList.add("side-end");
        bar.append(opts.side);
      }
      pane.append(bar);
    }
    if (nodes.length) {
      const body = el("div", "pb" + (opts.flush ? " flush" : ""));
      body.append(...nodes);
      pane.append(body);
    }
    return pane;
  };

  // Metric tiles, [label, big, muted] each, as the cells of one pane.
  G.tiles = (list, title) => {
    const box = el("div", "cells");
    for (const [label, big, muted] of list) {
      const t = el("div", "cell");
      t.append(el("h3", "", label), el("b", "", big));
      if (muted !== undefined) t.append(el("span", "mu", muted));
      box.append(t);
    }
    return G.pane(title, { flush: true }, box);
  };

  G.empty = (text) => el("p", "empty", text);

  // ---- the range control ----

  const RANGES = [["today", "Today"], ["7d", "7 days"], ["30d", "30 days"], ["all", "All"]];

  G.rangeName = () => ({ today: "Today", "7d": "Last 7 days", "30d": "Last 30 days", all: "All time" }[G.range]);

  G.rangeBar = () => {
    const box = el("div", "seg");
    box.setAttribute("role", "group");
    box.setAttribute("aria-label", "Range");
    for (const [key, label] of RANGES) {
      const b = el("button", "", label);
      b.type = "button";
      b.setAttribute("aria-pressed", key === G.range ? "true" : "false");
      b.addEventListener("click", () => {
        if (G.range === key) return;
        G.range = key;
        try { window.localStorage.setItem("garret.range", key); } catch (e) { /* not remembered */ }
        const v = G.views[G.current];
        if (v) v.show(G.param);
      });
      box.append(b);
    }
    return box;
  };

  // from and to as local dates, both inclusive. "All" starts at the oldest event, at most 400 days back.
  G.rangeDates = async () => {
    await G.statusReady;
    const t = new Date();
    const today = new Date(t.getFullYear(), t.getMonth(), t.getDate());
    let from = today;
    if (G.range === "7d") from = new Date(today.getFullYear(), today.getMonth(), today.getDate() - 6);
    else if (G.range === "30d") from = new Date(today.getFullYear(), today.getMonth(), today.getDate() - 29);
    else if (G.range === "all") {
      const f = G.firstEvent ? new Date(G.firstEvent) : today;
      from = new Date(f.getFullYear(), f.getMonth(), f.getDate());
      const min = new Date(today.getFullYear(), today.getMonth(), today.getDate() - 399);
      if (from < min) from = min;
      if (from > today) from = today;
    }
    return { from: G.localDate(from), to: G.localDate(today) };
  };

  G.rangeQuery = async () => {
    const r = await G.rangeDates();
    return "from=" + encodeURIComponent(r.from) + "&to=" + encodeURIComponent(r.to);
  };

  // ---- long lists ----

  const SHOW_FIRST = 50;

  // Draws items into box through draw(item); more than 50 show the first 50 and a "Show all N" button.
  G.showAll = (box, items, draw) => {
    const first = items.slice(0, SHOW_FIRST);
    for (const it of first) box.append(draw(it));
    if (items.length > first.length) {
      const b = el("button", "btn more", "Show all " + items.length);
      b.type = "button";
      b.addEventListener("click", () => {
        b.remove();
        for (const it of items.slice(SHOW_FIRST)) box.append(draw(it));
      });
      box.append(b);
    }
  };

  // A sortable table. cols: [{label, key(row) -> sort value, cell(row) -> Node or text, num}]
  // opts: {sort: column index, desc, onRow(row), rowClass(row)}. A click on a header sorts by it.
  G.table = (cols, rows, opts) => {
    opts = opts || {};
    const st = { sort: opts.sort || 0, desc: opts.desc !== false, all: false };
    const wrap = el("div", "tw");
    const table = el("table");
    const thead = el("thead"), tr = el("tr");
    const ths = cols.map((c, i) => {
      const th = el("th", c.num ? "r" : "");
      th.scope = "col";
      const b = el("button", "", c.label);
      b.type = "button";
      b.addEventListener("click", () => {
        if (st.sort === i) st.desc = !st.desc;
        else { st.sort = i; st.desc = !!c.num; }
        draw();
      });
      th.append(b);
      tr.append(th);
      return th;
    });
    thead.append(tr);
    const tbody = el("tbody");
    table.append(thead, tbody);
    const more = el("div");
    wrap.append(table, more);

    function draw() {
      const c = cols[st.sort];
      const sorted = rows.slice().sort((a, b) => {
        const x = c.key(a), y = c.key(b);
        const d = x < y ? -1 : x > y ? 1 : 0;
        return st.desc ? -d : d;
      });
      ths.forEach((th, i) => {
        const b = th.firstChild;
        b.textContent = cols[i].label + (i === st.sort ? (st.desc ? " ↓" : " ↑") : "");
        if (i === st.sort) th.setAttribute("aria-sort", st.desc ? "descending" : "ascending");
        else th.removeAttribute("aria-sort");
      });
      tbody.replaceChildren();
      more.replaceChildren();
      const shown = st.all ? sorted : sorted.slice(0, SHOW_FIRST);
      for (const row of shown) {
        const r = el("tr", opts.onRow ? "go" : "");
        if (opts.onRow) {
          r.addEventListener("click", () => opts.onRow(row));
          r.tabIndex = 0;
          r.addEventListener("keydown", (e) => { if (e.key === "Enter") opts.onRow(row); });
        }
        for (const cdef of cols) {
          const td = el("td", cdef.num ? "n" : cdef.cls || "");
          const v = cdef.cell(row);
          if (v instanceof Node) td.append(v);
          else td.textContent = v === undefined || v === null ? "" : String(v);
          r.append(td);
        }
        tbody.append(r);
      }
      if (!st.all && sorted.length > shown.length) {
        const b = el("button", "btn more", "Show all " + sorted.length);
        b.type = "button";
        b.addEventListener("click", () => { st.all = true; draw(); });
        more.append(b);
      }
    }
    draw();
    return wrap;
  };

  // The raw payload of an event, shown under host when the button is pressed. Not in presentation mode.
  G.rawToggle = (btn, host, ev) => {
    btn.disabled = G.pres;
    if (G.pres) btn.title = "Raw payload is hidden in presentation mode";
    btn.addEventListener("click", async () => {
      const open = host.querySelector(":scope > pre.raw");
      if (open) { open.remove(); return; }
      const pre = el("pre", "raw", "loading...");
      host.append(pre);
      try {
        const r = await fetch("/api/raw/" + encodeURIComponent(ev.raw_id));
        const text = await r.text();
        let out = text;
        try { out = JSON.stringify(JSON.parse(text), null, 2); } catch (e) { /* show as received */ }
        pre.textContent = out;
      } catch (e) {
        pre.textContent = "could not load the raw payload";
      }
    });
  };

  // ---- Recents ----

  const RUNNING_MS = 10 * 60 * 1000; // the rule the Now page uses
  let recentList = [];
  let recentKey = "";

  async function chatsOfLast(days) {
    const t = new Date();
    const from = new Date(t.getFullYear(), t.getMonth(), t.getDate() - (days - 1));
    const list = await G.api("/api/sessions?from=" + G.localDate(from) + "&to=" + G.localDate(t));
    return list.sort((a, b) => (a.end < b.end ? 1 : a.end > b.end ? -1 : 0));
  }

  // The chat's title, or its folder when there is none or in presentation mode.
  const chatName = (s) => G.title(s) || G.folder(s.cwd);

  const chatHref = (s) => "#session/" + encodeURIComponent(s.id);

  function drawRecents() {
    const now = Date.now();
    const rows = recentList.map((s) => [s.id, chatName(s), !s.ended && now - Date.parse(s.end) < RUNNING_MS, chatHref(s)]);
    const key = JSON.stringify(rows);
    if (key === recentKey) return;
    recentKey = key;
    const box = G.$("recentList");
    box.replaceChildren();
    for (const [id, name, running, href] of rows) {
      const a = el("a");
      a.href = href;
      a.title = name;
      a.dataset.id = id;
      a.append(G.icon("chat"), el("span", "tr", name));
      if (running) {
        const dot = el("i", "livedot");
        dot.title = "Running";
        a.append(dot);
      }
      box.append(a);
    }
    G.$("recents").hidden = !rows.length;
    markCurrent();
  }

  G.recent = async () => {
    try {
      // A chat that was opened and closed without doing anything is left out.
      recentList = (await chatsOfLast(7)).filter((s) => s.tools > 0 || s.requests > 0).slice(0, 3);
    } catch (e) {
      recentList = [];
    }
    drawRecents();
  };

  // On a session page the chat in Recents is current when listed there, otherwise Sessions is.
  function markCurrent() {
    let listed = false;
    for (const a of G.$("recentList").children) {
      const on = G.current === "session" && a.dataset.id === G.param;
      if (on) a.setAttribute("aria-current", "page");
      else a.removeAttribute("aria-current");
      listed = listed || on;
    }
    const navName = G.current !== "session" ? G.current : listed ? "" : "sessions";
    for (const n of NAMES) {
      const a = G.$("nav-" + n);
      if (n === navName) a.setAttribute("aria-current", "page");
      else a.removeAttribute("aria-current");
    }
  }

  // ---- search ----

  const RESULTS = 12;
  const CHATS_MS = 60000;
  let chats = [];
  let chatsAt = 0;
  let found = []; // {icon, text, note, href}
  let at = 0;

  function search() {
    const q = G.$("palq").value.trim().toLowerCase();
    let all = [...document.querySelectorAll(".navs a[data-icon]")].map((a) => (
      { icon: a.dataset.icon, text: a.title, note: "Page", href: a.hash, hay: a.title }));
    if (q) {
      all = all.concat(chats.map((s) => {
        const folder = G.folder(s.cwd);
        return { icon: "chat", text: chatName(s), note: G.title(s) ? folder : G.when(s.start), href: chatHref(s), hay: G.title(s) + " " + folder };
      })).filter((x) => x.hay.toLowerCase().includes(q));
    }
    found = all.slice(0, RESULTS);
    at = 0;
    const box = G.$("pall");
    box.replaceChildren();
    found.forEach((x, i) => {
      const li = el("li");
      li.id = "pal-" + i;
      li.setAttribute("role", "option");
      li.append(G.icon(x.icon), el("span", "tr", x.text), el("span", "n", x.note));
      li.addEventListener("click", () => pick(i));
      li.addEventListener("pointermove", () => {
        if (at === i) return;
        at = i;
        markResult();
      });
      box.append(li);
    });
    G.$("palNone").hidden = found.length > 0;
    markResult();
  }

  function markResult() {
    [...G.$("pall").children].forEach((li, i) => li.setAttribute("aria-selected", i === at ? "true" : "false"));
    const cur = G.$("pall").children[at];
    if (cur) {
      G.$("palq").setAttribute("aria-activedescendant", cur.id);
      cur.scrollIntoView({ block: "nearest" });
    } else G.$("palq").removeAttribute("aria-activedescendant");
  }

  function pick(i) {
    if (!found[i]) return;
    G.$("pal").close();
    window.location.hash = found[i].href;
  }

  async function openSearch() {
    const pal = G.$("pal");
    // The story covers the page and has keys of its own.
    if (pal.open || document.body.classList.contains("wr-open")) return;
    closeMenu();
    G.$("palq").value = "";
    search();
    pal.showModal();
    if (Date.now() - chatsAt < CHATS_MS) return;
    try {
      chats = await chatsOfLast(30);
      chatsAt = Date.now();
      if (pal.open) search();
    } catch (e) { /* the pages can still be found */ }
  }

  // ---- the sidebar ----

  const menuOpen = () => G.$("shell").classList.contains("menu");

  // The drawer of narrow screens.
  function setMenu(open) {
    G.$("shell").classList.toggle("menu", open);
    G.$("burger").setAttribute("aria-expanded", open ? "true" : "false");
  }

  function closeMenu() {
    if (menuOpen()) setMenu(false);
  }

  // Folded to icons. The group titles are hidden then, so every group is opened.
  function setSlim(slim) {
    G.$("shell").classList.toggle("slim", slim);
    const label = (slim ? "Expand" : "Collapse") + " sidebar";
    G.$("fold").title = label;
    G.$("fold").setAttribute("aria-label", label);
    if (slim) for (const d of document.querySelectorAll(".grp")) d.open = true;
  }

  function sidebar() {
    for (const e of document.querySelectorAll("[data-icon]")) e.prepend(G.icon(e.dataset.icon));
    let slim = false;
    try { slim = window.localStorage.getItem("garret.sidebar") === "slim"; } catch (e) { /* the page works without it */ }
    setSlim(slim);
    G.$("fold").addEventListener("click", () => {
      const next = !G.$("shell").classList.contains("slim");
      setSlim(next);
      try { window.localStorage.setItem("garret.sidebar", next ? "slim" : "wide"); } catch (e) { /* not remembered */ }
      // The timeline draws to the width it has.
      window.dispatchEvent(new Event("resize"));
    });

    G.$("burger").addEventListener("click", () => setMenu(!menuOpen()));
    G.$("side").addEventListener("click", (e) => { if (e.target.closest("a")) closeMenu(); });
    // A click outside only closes the drawer; it does not reach what is under the shade.
    document.addEventListener("click", (e) => {
      if (!menuOpen() || G.$("side").contains(e.target) || G.$("burger").contains(e.target)) return;
      e.preventDefault();
      e.stopPropagation();
      closeMenu();
    }, true);

    G.$("find").addEventListener("click", openSearch);
    G.$("palq").addEventListener("input", search);
    G.$("palq").addEventListener("keydown", (e) => {
      if (e.key === "ArrowDown" || e.key === "ArrowUp") {
        e.preventDefault();
        if (!found.length) return;
        at = (at + (e.key === "ArrowDown" ? 1 : found.length - 1)) % found.length;
        markResult();
      } else if (e.key === "Enter") {
        e.preventDefault();
        pick(at);
      }
    });
    // The dialog has no padding, so a click that hits it is on the backdrop.
    G.$("pal").addEventListener("click", (e) => { if (e.target === G.$("pal")) G.$("pal").close(); });
    document.addEventListener("keydown", (e) => {
      if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === "k") {
        e.preventDefault();
        openSearch();
      } else if (e.key === "Escape" && menuOpen()) {
        closeMenu();
        G.$("burger").focus();
      }
    });
  }

  // "Recording" line: green dot while /api/status answers, grey otherwise.
  G.renderRec = (answering) => {
    if (answering !== undefined) G.answering = answering;
    G.$("dot").className = G.answering ? "on" : "";
    G.$("recLabel").textContent = G.answering ? "Recording" : "Not recording";
    G.$("recText").textContent = !G.answering ? "the recorder does not answer"
      : G.lastEvent ? "last event " + G.ago(G.lastEvent) : "no events yet";
  };

  async function pollStatus() {
    try {
      const r = await fetch("/api/status", { cache: "no-store" });
      if (!r.ok) throw new Error(String(r.status));
      const s = await r.json();
      G.lastEvent = s.last_event || "";
      G.firstEvent = s.first_event || "";
      G.renderRec(true);
    } catch (e) {
      G.renderRec(false);
    }
  }

  const NAMES = ["now", "sessions", "models", "agents", "timeline", "sites", "files", "wrapped", "data"];

  function parseHash() {
    const h = window.location.hash.replace(/^#/, "");
    if (h.startsWith("session/") && h.length > 8) {
      let id = h.slice(8);
      try { id = decodeURIComponent(id); } catch (e) { /* use as typed */ }
      return { name: "session", param: id };
    }
    if (NAMES.includes(h)) return { name: h, param: "" };
    return null;
  }

  function route() {
    const p = parseHash();
    if (!p) {
      // An unknown hash goes to the Now page.
      window.history.replaceState(null, "", "#now");
      return route();
    }
    if (p.name === G.current && p.param === G.param) return;
    if (G.current && G.views[G.current]) G.views[G.current].hide();
    G.current = p.name;
    G.param = p.param;
    for (const n of NAMES.concat(["session"])) {
      G.$("view-" + n).hidden = n !== p.name;
    }
    markCurrent();
    window.scrollTo(0, 0);
    if (G.views[p.name]) G.views[p.name].show(p.param);
  }

  document.addEventListener("DOMContentLoaded", () => {
    sidebar();
    const box = G.$("pres");
    const showPres = () => {
      box.setAttribute("aria-pressed", G.pres ? "true" : "false");
      document.body.classList.toggle("presenting", G.pres);
    };
    showPres();
    box.addEventListener("click", () => {
      G.pres = !G.pres;
      showPres();
      try {
        window.localStorage.setItem("garret.presentation", G.pres ? "1" : "0");
      } catch (e) { /* not remembered */ }
      drawRecents();
      const v = G.views[G.current];
      if (v) v.rerender();
    });
    G.statusReady = pollStatus();
    setInterval(pollStatus, 10000);
    setInterval(() => G.renderRec(), 5000);
    window.addEventListener("hashchange", route);
    route();
    G.recent();
    setInterval(() => { if (!document.hidden) G.recent(); }, 60000);
  });
})();

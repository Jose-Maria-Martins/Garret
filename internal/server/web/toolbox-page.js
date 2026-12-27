"use strict";
// The Toolbox page: four tabs, the picture of which project uses what, the verdicts, the safety
// checks, the tables and the panels of one item or one project. What it knows is in toolbox.js.
const toolboxPage = (() => {
  const T = Toolbox, { V, KC, NONE } = T;
  Object.assign(ICON, {
    out: "M9 6h9v9M18 6L6 18", bang: "M12 3.5a8.5 8.5 0 1 0 0 17a8.5 8.5 0 0 0 0-17M12 7.5v6M12 15.4v1.6", ok: "M5 12.5l4.5 4.5L19 7.5", dash: "M8 12h8",
    net: "M12 4a8 8 0 1 0 0 16a8 8 0 0 0 0-16M4 12h16", code: "M9 8l-4 4 4 4M15 8l4 4-4 4", key: "M5 19l1-4L15.5 5.5l3 3L9 18zM13.5 7.5l3 3",
  });
  // What is chosen on the page. open: the item or project whose panel is out. back: where focus returns.
  let tab = "all", open = "", back = "", fresh = true, failed = "", loading = false, rehot = null, watch = null, want = "";
  const filter = { skills: "All", mcp: "All", graph: "Everything", sort: "Busiest" }, shown = {};
  let M, Q, IDEAS;

  /* ---------- small parts ---------- */
  // "Everything" is only the whole record when the record is no older than what the page reads.
  const when = () => period().key === "all" ? T.since() : PERIOD(), tail = () => period().key === "all" && !REPLY.older ? "" : " " + when();
  const periodName = () => { const { key } = period(); return PRESETS[key] ? PRESETS[key][0] : when().replace(/^./, (x) => x.toUpperCase()); };
  const svt = (t, a, text) => { const n = sv(t, a); if (text != null) n.textContent = text; return n; };
  const clip = (s, n) => s.length > n ? s.slice(0, n - 1) + "…" : s;
  const day = (d) => dm(stamp(d * 24)), date = (ms) => dm(new Date(ms));
  const badge = (v) => el("span", "vb v-" + v, V[v]);
  const button = (cls, text) => { const b = el("button", cls, text); b.type = "button"; return b; };

  let toastTimer;
  function toast(text, label, fn) {
    document.querySelector(".toast")?.remove();
    const d = el("div", "toast"); d.setAttribute("role", "status"); d.append(text);
    if (label) { const b = button("", label); b.onclick = fn; d.append(b); }
    document.body.append(d); clearTimeout(toastTimer); toastTimer = setTimeout(() => d.remove(), label ? 9000 : 2600);
  }

  // The "Ask Claude" menu sits in the top layer, like the period menu.
  const askm = el("div", "askm"); askm.popover = "auto"; askm.setAttribute("aria-label", "Ask Claude"); document.body.append(askm);
  const shutAsks = () => { if (askm.matches(":popover-open")) askm.hidePopover(); };
  addEventListener("resize", shutAsks);
  addEventListener("scroll", (e) => { if (e.target.classList && e.target.classList.contains("view")) shutAsks(); }, true);

  // Every question is a link that opens the Claude app with the text typed in. Claude gets it
  // only when you press send there.
  function askLink(cls, a, ...kids) {
    const n = el("a", cls); n.href = T.link(a.q, a.folder); n.title = a.q; n.append(...kids);
    n.addEventListener("click", (e) => {
      e.stopPropagation(); shutAsks();
      toast("Opening Claude. You can change the question there before you send it.", "Copy it instead", async () => {
        try { await navigator.clipboard.writeText(a.q); toast("Copied. Paste it into a Claude chat."); } catch (x) { toast("Could not copy."); }
      });
    });
    return n;
  }
  const askBtn = (label, a, cls) => askLink("btn " + (cls || ""), a, icon("chat"), label);
  const askRow = (label, a) => askLink("askrow", a, icon("chat"), el("span", "", label), icon("out"));
  const chips = (...l) => { const d = el("div", "chips"); for (const [label, a] of l) d.append(askLink("chip", a, icon("chat"), label)); return d; };

  const spark = (w, k) => {
    const s = el("span", "wk " + k); if (!w) return s; const mx = Math.max(...w, 1); s.title = "Over the dates you picked: " + w.join(", ");
    for (const v of w) { const i = el("i", v ? "" : "z"); i.style.height = (v ? Math.max(4, v / mx * 18) : 2) + "px"; s.append(i); }
    return s;
  };
  // A list of bars: rows are [name, number, what a press does, the number as text].
  function bars(box, rows, k) {
    const max = Math.max(1, ...rows.map((r) => r[1]));
    for (const [name, n, fn, text] of rows) { const i = item(box, "", name, n, fn, max); if (text) i.lastChild.textContent = text; if (fn) i.type = "button"; i.querySelector(".b").className = "b " + k; }
  }
  const barPane = (title, rows, k) => { const w = el("div"); bars(w, rows, k); return pane(title, rows.length ? [...w.children] : [el("p", "mu", "Nothing yet.")], { cls: "list" }); };
  const nameCell = (o) => { const s = el("span"); s.append(el("b", "", o.name)); if (o.fresh && !o.gone) s.append(tag("New")); s.append(el("small", "", o.what)); return s; };

  // A table of items, with the verdict and the main question at the end of each row.
  function table(cols, list) {
    if (!list.length) return el("p", "mu pad", "Nothing here.");
    const w = grid([...cols,
      ["Verdict", "vcol", (o) => { const b = badge(o.v); b.title = `${o.vt}. ${o.vw}`; return b; }],
      ["", "acol", (o) => { const a = T.asks(o)[0], n = askLink("rowask", a, icon("chat"), el("span", "", a.label)); n.setAttribute("aria-label", `Ask Claude about ${o.name}: ${a.label}`); return n; }],
    ], list, (o) => openItem(o.id));
    w.classList.add("tb");
    w.querySelectorAll("tbody tr").forEach((r, i) => { r.dataset.id = list[i].id; r.setAttribute("aria-selected", String(open === list[i].id)); });
    return w;
  }
  const numCell = (o, fmt) => {
    const n = el("span", "bn end"); if (o.n) n.append(spark(o.wk, KC[o.k]));
    n.append(el("span", o.n ? "num" : "num zero", fmt ? fmt(o.n) : whole(o.n))); return n;
  };
  const lastUsed = (o) => o.lastT != null ? el("span", "", ago(stepAgo({ t: o.lastT }))) : el("span", "zero", o.fresh ? "New to Garret" : "Not " + T.since());
  const lookCards = (l) => {
    if (!l.length) return [el("p", "mu", "Nothing here needs you.")];
    const d = el("div", "lkc");
    for (const o of l) { const c = el("div", "lk"), b = button("lookrow"), a = T.asks(o)[0]; b.append(el("b", "", o.name), el("small", "", o.vw)); b.onclick = () => openItem(o.id); c.append(b, askLink("chip", a, icon("chat"), a.label)); d.append(c); }
    return [d];
  };
  const needs = (l) => l.filter((o) => o.v === "look" || o.v === "block");
  const lookPane = (l) => pane("Worth a look", lookCards(needs(l)), { note: String(needs(l).length) });

  // "All", where it came from, then the verdicts. Block only when there is one.
  const FILTERS = [["All", () => true], ["Added by you", (o) => o.added], ["From elsewhere", (o) => !o.added], ...["keep", "look", "off", "block"].map((v) => [V[v], (o) => o.v === v])];
  function filtered(key, list, name) {
    const opts = FILTERS.filter(([n, f]) => n !== V.block || list.some(f));
    if (!opts.some((x) => x[0] === filter[key])) filter[key] = "All";
    return { seg: pickSeg(name, opts.map(([n, f]) => [n, n + " " + list.filter(f).length]), filter[key], (v) => { filter[key] = v; }), list: list.filter(opts.find((x) => x[0] === filter[key])[1]) };
  }

  const hero = (h, p, qs, pic) => { const s = el("section", "pane"), d = el("div", "hero"), l = el("div"); l.append(el("h2", "", h), el("p", "", p), chips(...qs)); d.append(l, pic); s.append(d); return s; };
  function split(main, ...side) { const s = el("div", "split"), a = el("div", "stack"), b = el("div", "stack"); a.append(...[main].flat()); b.append(...side); s.append(a, b); return s; }

  /* ---------- which project uses what. Lines are as thick as the use. ---------- */
  const ROWS = 8;
  // The projects in the picture: the first ones, then "more", then chats without a folder.
  function places(all) {
    const m = new Map();
    for (const o of all) for (const r of o.rows) { const x = m.get(r.p) || { p: r.p, n: 0, last: -Infinity }; x.n++; x.last = Math.max(x.last, r.t); m.set(r.p, x); }
    const none = m.get(NONE); m.delete(NONE);
    const l = [...m.values()].sort((a, b) => filter.sort === "Latest" ? b.last - a.last || b.n - a.n : b.n - a.n || a.p.localeCompare(b.p));
    const cut = l.length > ROWS && !shown.graph, to = new Map(), out = cut ? l.slice(0, ROWS - 1) : l;
    for (const x of out) { x.key = "p:" + x.p; to.set(x.p, x.key); }
    if (cut) { const r = l.slice(ROWS - 1); for (const x of r) to.set(x.p, "more"); out.push({ p: `${r.length} more`, key: "more", n: T.sum(r, (x) => x.n), more: true, last: Math.max(...r.map((x) => x.last)) }); }
    if (none) { out.push({ ...none, key: "p:" + NONE, none: true }); to.set(NONE, "p:" + NONE); }
    return { out, to, total: l.length };
  }
  function graph() {
    const box = $("gbox"); if (!box) return;
    const mine = filter.graph !== "Everything", keep = (o) => o.n && (!mine || o.added), by = (a, b) => b.n - a.n || a.name.localeCompare(b.name);
    const [sk, ag, mc] = ["skill", "agent", "mcp"].map((k) => M.of(k).filter(keep).sort(by)), all = [...sk, ...ag, ...mc];
    const un = M.of("skill").filter((o) => !o.n && !o.gone && (!mine || o.added)), say = $("gsay"), cut = $("gcut");
    const held = box.contains(document.activeElement) || cut.contains(document.activeElement) ? document.activeElement.dataset.t || "" : null;
    const refocus = () => { if (held != null) ([...box.querySelectorAll("g[data-t][role]")].find((g) => g.dataset.t === held) || cut.querySelector("button") || box.querySelector("g[role]"))?.focus({ preventScroll: true }); };
    cut.replaceChildren();
    if (!all.length) { rehot = null; say.textContent = ""; say.parentElement.hidden = true; box.classList.add("none"); box.replaceChildren(el("p", "mu", M.here.length ? `None of these were used ${when()}.` : "Nothing to draw yet. Your projects appear here once a skill, an agent or an MCP server is used.")); return; }
    box.classList.remove("none"); say.parentElement.hidden = false;
    const { out: P, to, total } = places(all), ls = mine ? 27 : 21, per = 11;
    const left = 14 + (sk.length ? 35 + sk.length * ls : 0) + (ag.length ? 35 + ag.length * ls : 0) + (un.length ? 24 + Math.ceil(un.length / per) * 19.6 : 0), H = Math.max(300, left + 6, 34 + mc.length * 21, 50 + P.length * 34);
    const W = Math.max(640, box.clientWidth - 44), L = 216, R = W - 226, cx = W / 2, hw = 56, svg = sv("svg", { width: W, height: H, role: "group", "aria-label": "Which project uses which tool" }), pos = new Map(), ps = new Map(), lines = sv("g", { class: "lns" }), nodes = sv("g", {});
    const rest = "Point at a project or a tool to follow its lines. Press it to open it.", step = Math.min(58, (H - 60) / P.length), top = (H + 10 - step * (P.length - 1)) / 2;
    P.forEach((x, i) => ps.set(x.key, { ...x, y: top + i * step, tools: new Set() }));
    const edges = [];
    for (const o of all) {
      const m = new Map(); for (const [p, n] of o.pj) m.set(to.get(p), (m.get(to.get(p)) || 0) + n);
      for (const [key, n] of m) { edges.push([o, key, n]); ps.get(key).tools.add(o.id); }
    }
    const ends = (e) => (e.dataset.t || "").split("\n");
    const hot = (key, text) => {
      key = key || (pos.has(open) || ps.has(open) ? open : "");
      svg.classList.toggle("dim", !!key);
      svg.querySelectorAll("[data-t]").forEach((e) => e.classList.toggle("hot", !!key && ends(e).includes(key)));
      if (key) { const near = new Set([key]); svg.querySelectorAll("path.hot").forEach((e) => ends(e).forEach((t) => near.add(t))); svg.querySelectorAll("g[data-t]").forEach((e) => e.classList.toggle("hot", near.has(e.dataset.t))); }
      say.textContent = text || rest;
    };
    const act = (g, key, text, fn) => {
      g.setAttribute("tabindex", 0); g.setAttribute("role", "button"); g.setAttribute("aria-label", text);
      g.onmouseenter = g.onfocus = () => hot(key, text); g.onmouseleave = g.onblur = () => hot(); g.onclick = fn;
      g.onkeydown = (e) => { if (e.key === "Enter" || e.key === " ") { e.preventDefault(); fn(); } };
      nodes.append(g);
    };
    const node = (o, y, onLeft) => {
      pos.set(o.id, y); const g = sv("g", { class: "gn1 " + KC[o.k], "data-t": o.id }), x = onLeft ? L : R;
      g.append(sv("rect", { x: onLeft ? 0 : R - 8, y: y - 10, width: onLeft ? L + 8 : 234, height: 20, class: "hit" }), sv("circle", { cx: x, cy: y, r: 4.5 }),
        svt("text", { x: onLeft ? L - 12 : R + 12, y: y + 4, "text-anchor": onLeft ? "end" : "start" }, clip(o.name, onLeft ? 26 : 25)),
        svt("text", { x: onLeft ? 0 : W - 2, y: y + 4, "text-anchor": onLeft ? "start" : "end", class: "c" }, whole(o.n)));
      act(g, o.id, `${o.name}: ${plural(o.n, T.unit(o))}. ${V[o.v]}: ${o.vt.toLowerCase()}. ${o.what}`, () => openItem(o.id));
    };
    const head = (text, x, y, anchor) => nodes.append(svt("text", { x, y, class: "h", "text-anchor": anchor || "start" }, text));
    let y = 14;
    if (sk.length) { head("Skills that ran", 0, y); y += 21; for (const o of sk) { node(o, y, true); y += ls; } y += 14; }
    if (ag.length) { head(mine ? "Your agents" : "Agents", 0, y); y += 21; for (const o of ag) { node(o, y, true); y += ls; } y += 14; }
    if (un.length) {
      head(period().key === "all" && !REPLY.older ? `${plural(un.length, "skill")} never used` : `${plural(un.length, "skill")} not used`, 0, y); y += 10;
      un.forEach((s, i) => { const g = sv("g", { class: "gn1 un" + (s.v === "look" || s.v === "block" ? " fl" : ""), "data-t": s.id }); g.append(sv("rect", { x: (i % per) * 19.6 + 1, y: y + Math.floor(i / per) * 19.6, width: 15, height: 15, rx: 4 })); act(g, s.id, `${s.name}: not used ${when()}. ${s.what}`, () => openItem(s.id)); });
    }
    const rs = Math.min(36, (H - 34) / Math.max(1, mc.length));
    if (mc.length) head(mine ? "Servers you added" : "MCP servers", R - 5, 14);
    mc.forEach((o, i) => node(o, 35 + i * rs, false));
    head("Projects", cx, 14, "middle");
    const max = Math.max(...edges.map((e) => e[2]));
    for (const [o, key, n] of edges) {
      const q = ps.get(key), onLeft = o.k !== "mcp", a = onLeft ? L + 6 : cx + hw, b = onLeft ? cx - hw : R - 6, y1 = onLeft ? pos.get(o.id) : q.y, y2 = onLeft ? q.y : pos.get(o.id), m = (a + b) / 2;
      lines.append(sv("path", { d: `M${a} ${y1}C${m} ${y1} ${m} ${y2} ${b} ${y2}`, class: KC[o.k], "stroke-width": Math.max(1.1, Math.sqrt(n / max) * 13).toFixed(1), "data-t": o.id + "\n" + key, pathLength: 1 }));
    }
    for (const [key, q] of ps) {
      const g = sv("g", { class: "gp" + (q.none ? " nof" : q.more ? " mor" : ""), "data-t": key }), last = dayOf(q.last);
      g.append(sv("rect", { x: cx - hw, y: q.y - 12, width: hw * 2, height: 24, rx: 12 }), svt("text", { x: cx, y: q.y + 4, "text-anchor": "middle" }, clip(q.p, 15)));
      act(g, key, `${q.none ? "Chats without a folder" : q.p}: ${plural(q.n, "use")} of ${plural(q.tools.size, "tool")}, last ${last === LASTDAY ? "today" : "on " + day(last)}.${q.more ? " Press to show them all." : ""}`, () => { if (q.more) { shown.graph = true; graph(); mark(); } else openProject(q.p); });
    }
    svg.append(lines, nodes); box.replaceChildren(svg); rehot = hot; hot();
    if (total > ROWS) { const b = button("lnk", shown.graph ? `Show only ${ROWS - 1}` : `Show all ${total} projects`); b.onclick = () => { shown.graph = !shown.graph; graph(); mark(); cut.querySelector("button")?.focus({ preventScroll: true }); }; cut.append(b); }
    refocus();
  }
  // Drawn again when its width changes, as when the panel opens.
  function watchGraph() {
    watch?.disconnect(); const g = $("gbox"); if (!g) return;
    let w = g.clientWidth, z;
    watch = new ResizeObserver(() => { if (Math.abs(g.clientWidth - w) < 2) return; w = g.clientWidth; clearTimeout(z); z = setTimeout(() => { if (g.isConnected) { graph(); mark(); } }, 60); });
    watch.observe(g);
  }

  /* ---------- keep, look, turn off: the whole toolbox sorted into what to do with it ---------- */
  function verdicts() {
    const d = el("div", "vd");
    const cols = [["keep", "Used, and nothing odd about it.", Q.best, "Get more out of these"], ["look", "Something here needs a decision from you.", Q.look, "Go through these with me"], ["off", "Never used, or replaced by something newer.", Q.tidy, "Help me turn these off"]];
    if (M.red.length) { cols.unshift(["block", "Something in its files looks dangerous.", T.asks(M.red[0])[0], "Ask Claude to block it"]); d.classList.add("four"); }
    for (const [v, say, a, label] of cols) {
      // Skills, then agents, then servers, the busiest first.
      const rank = { skill: 0, agent: 1, mcp: 2 }, l = M.items.filter((o) => o.v === v).sort((x, y) => rank[x.k] - rank[y.k] || y.tn - x.tn || x.name.localeCompare(y.name)), c = el("div", "vc v-" + v), h = el("div", "vh"), w = el("div", "vl"), cap = 12, cut = l.length > cap + 2 && !shown[v];
      h.append(el("span", "num", l.length), el("b", "", V[v])); c.append(h, el("p", "", say));
      for (const o of cut ? l.slice(0, cap) : l) { const b = button("vi"); b.dataset.id = o.id; b.title = o.vw; b.append(el("i", "dotk " + KC[o.k]), el("span", "tr", o.name)); b.onclick = () => openItem(o.id); w.append(b); }
      if (!l.length) w.append(el("span", "mu", "Nothing here."));
      if (l.length > cap + 2) { const b = button("vi mo", cut ? `${l.length - cap} more` : "Show fewer"); b.onclick = () => { shown[v] = cut; keepY(draw); $("other").querySelector(`.vc.v-${v} .vi.mo`)?.focus({ preventScroll: true }); }; w.append(b); }
      c.append(w); if (l.length) c.append(askBtn(label, a, v === "look" ? "go" : "")); d.append(c);
    }
    return d;
  }

  /* ---------- is anything malicious? ---------- */
  const scannedItems = () => M.here.filter((o) => o.file);
  function safety() {
    const d = el("div", "sf"), l = el("div", "sfl"), g = el("ul", "sfg"), read = scannedItems(), red = M.red;
    const know = read.filter((o) => !o.red.length && !o.fine && o.signs.length).length, partly = read.filter((o) => o.partly).length;
    const unread = M.here.filter((o) => o.k !== "mcp" && !o.file && o.src !== "code").length;
    const [title, text] = red.length ? [red.length === 1 ? "One thing has warning signs" : `${red.length} things have warning signs`, `${T.listed(red.slice(0, 4).map((o) => o.name))}${red.length > 4 ? " and others" : ""}. Look at ${red.length === 1 ? "it" : "them"} before the next chat.`]
      : !read.length ? ["Nothing has been checked yet", "Garret found no skill or agent files on this computer to read."]
      : ["Nothing looks malicious", `No warning sign for hidden text, downloading and running code, or reading your keys in the ${plural(read.length, "skill and agent", "skills and agents")} Garret read.${know ? ` ${know === 1 ? "One has" : know + " have"} something to know about.` : ""}`];
    l.append(el("h3", "", title), el("p", "", text + (partly ? ` ${partly === 1 ? "One was" : partly + " were"} only partly checked.` : "") + (unread ? ` ${unread === 1 ? "One from a plugin or the app isn't" : unread + " from plugins or the app aren't"} checked yet.` : "")),
      chips(["Read them all more closely", Q.safe]), el("p", "foot", "This finds known tricks, not every trick, so it isn't a promise. Garret can't read the code of an MCP server, only what it was called for."));
    for (const [sign, name, what] of T.SIGNS) {
      const who = M.here.filter((o) => !o.fine && o.signs.some((s) => s.sign === sign)), bad = who.filter((o) => o.red.some((s) => s.sign === sign));
      const r = el("li", bad.length ? "hit" : who.length ? "som" : ""), x = el("span"), w = el("span", "sfw"); x.append(el("b", "", name), el("small", "", what));
      for (const o of who) { const b = button("vi" + (bad.includes(o) ? " bad" : ""), o.name); b.dataset.id = o.id; b.onclick = () => openItem(o.id); w.append(b); }
      if (!who.length) w.append(el("span", "mu", read.length ? "None" : "Not checked"));
      r.append(icon(bad.length ? "bang" : who.length ? "dash" : read.length ? "ok" : "dash"), x, w); g.append(r);
    }
    d.append(l, g); return d;
  }
  function safetyNote() {
    const items = (T.reply?.items || []).filter((e) => !e.removed);
    if (!items.length) return "Garret checks each skill and agent when it arrives or changes";
    return `Garret read ${plural(T.sum(items, (e) => e.files), "file")}, last on ${date(Math.max(...items.map((e) => e.checked)))}. Each is checked again when it changes`;
  }
  // A red sign shows on every tab until it is marked fine or the files change.
  function alarm() {
    const red = M.red, o = red[0], d = el("section", "alarm"), l = el("div"), w = el("div", "alb"), b = button("btn", "See why");
    d.setAttribute("role", "alert"); b.onclick = () => openItem(o.id);
    const signs = T.redSigns(o);
    l.append(el("b", "", red.length === 1 ? `${o.name} looks dangerous` : `${red.length} skills and agents look dangerous`),
      el("p", "", `${red.length === 1 ? "It has" : o.name + " has"} ${plural(o.red.length, "warning sign")}: ${signs}. ${o.tn ? `It has run ${o.tn === 1 ? "once" : o.tn + " times"}.` : "Garret has not seen it run."}`));
    w.append(b, askBtn("Ask Claude to block it", T.asks(o)[0], "go")); d.append(icon("bang"), l, w); return d;
  }

  const ideaGrid = (l) => { const d = el("div", "ideas"); for (const x of l) { const n = el("span"); n.append(el("b", "", x.title), el("small", "", x.why)); d.append(askLink("idea", x, el("i", "dotk " + x.k), n, icon("out"))); } return d; };

  /* ---------- the tabs ---------- */
  function allPage() {
    const g = el("section", "pane"), top = el("div", "gh"), l = el("div"), box = el("div", "gbox"), say = el("p", "gsay"), cut = el("div", "gcut"), sg = el("div", "segs"), foot = el("div", "gfoot");
    say.id = "gsay"; say.setAttribute("aria-live", "polite"); box.id = "gbox"; cut.id = "gcut";
    const used = M.here.filter((o) => o.n), idle = M.here.filter((o) => !o.n), uses = T.sum(M.items, (o) => o.n);
    const left = [["skill", "skill"], ["agent", "agent"], ["mcp", "MCP server"]].map(([k, w]) => [idle.filter((o) => o.k === k).length, w]).filter((x) => x[0]).map(([n, w]) => plural(n, w));
    const most = M.items.filter((o) => o.n).sort((a, b) => b.n - a.n).slice(0, 3), share = Math.round(T.sum(most, (o) => o.n) / uses * 100);
    const h = !M.here.length ? "Nothing in your toolbox yet" : !uses ? `Nothing in your toolbox ran ${when()}` : M.here.length === 1 ? `You used your one tool${tail()}` : `You used ${used.length} of your ${plural(M.here.length, "tool")}${tail()}`;
    const p = !M.here.length ? "Skills and agents show up once Garret finds their files, MCP servers once one is configured or called."
      : !uses ? `${plural(M.here.length, "tool")} ${M.here.length === 1 ? "is" : "are"} installed or known. Pick other dates to see what ran before.`
      : (left.length ? `Left alone: ${T.listed(left)}. ` : "Nothing was left alone. ") + (M.items.filter((o) => o.n).length === 1 ? uses === 1 ? `${most[0].name} had the only use.` : `${most[0].name} did all ${whole(uses)} uses.` : `${T.listed(most.map((o) => o.name))} did ${share}% of the ${plural(uses, "use")}.`);
    const qs = []; if (M.here.some((o) => o.v === "off")) qs.push([Q.tidy.label, Q.tidy]); qs.push([Q.miss.label, Q.miss], [Q.check.label, Q.check]);
    l.append(el("h2", "", h), el("p", "", p), chips(...qs));
    sg.append(pickSeg("Show", [["Everything", "Everything"], ["Only what you added", "Only what you added"]], filter.graph, (v) => { filter.graph = v; }),
      pickSeg("Order of projects", [["Busiest", "Busiest first"], ["Latest", "Latest first"]], filter.sort, (v) => { filter.sort = v; }));
    top.append(l, sg); foot.append(say, cut); g.append(top, box, foot);
    const out = [g, pane("What to do with each one", [verdicts()], { cls: "flush", note: `Judged on everything ${T.since()}, whatever dates you pick` }),
      pane("Is anything malicious?", [safety()], { cls: "flush", note: safetyNote() }),
      pane("Ask Claude", [ideaGrid(IDEAS.filter((i) => i.q !== Q.tidy.q && i.q !== Q.best.q))], { cls: "flush", note: "Press one and Claude opens with the question typed" })];
    if (M.days > 1) out.push(pane("When you used them", [punch()], { note: "Each row has its own scale" }));
    out.slice(1).forEach((n) => n.classList.add("mt"));
    return out;
  }
  function punch() {
    const d = el("div", "punch"), n = M.days; d.style.setProperty("--n", n);
    for (const [title, kind, k, word] of [["Skills", "skill", "sk", "run"], ["Agents", "agent", "ag", "run"], ["MCP servers", "mcp", "mc", "call"]]) {
      const v = new Array(n).fill(0); for (const o of M.of(kind)) o.days.forEach((x, i) => { v[i] += x; });
      const m = Math.max(...v), r = el("div", "prow"), c = el("div", "pdots");
      v.forEach((x, i) => { const s = el("span"), dot = el("i", x ? k : "z"), z = x ? Math.max(5, Math.sqrt(x / m) * 19) : 3; dot.style.width = z + "px"; s.title = `${day(M.d0 + i)}: ${x ? plural(x, word) : "nothing"}`; s.append(dot); c.append(s); });
      r.append(el("b", "", title), c); d.append(r);
    }
    const ax = el("div", "prow pax"), a = el("div", "pdots"), every = n <= 10 ? 1 : n <= 35 ? 5 : Math.ceil(n / 6);
    for (let i = 0; i < n; i++) a.append(el("span", "", i % every === 0 ? day(M.d0 + i) : ""));
    ax.append(el("b"), a); d.append(ax); return d;
  }

  function skillsPage() {
    const all = M.of("skill"), mine = M.here.filter((o) => o.k === "skill" && (o.src === "you" || o.src === "project")), plugged = M.here.filter((o) => o.k === "skill" && !mine.includes(o));
    const used = mine.filter((s) => s.n), idle = mine.filter((s) => !s.n && !s.onlyYou), you = mine.filter((s) => !s.n && s.onlyYou);
    const board = el("div", "board"), say = el("div", "saysq", mine.length ? "Point at a square to see the skill." : "");
    const group = (title, l, c) => {
      const g = el("div"), n = el("div", "gn"), q = el("div", "sqs"); n.append(el("b", "", title), el("span", "num", l.length));
      for (const s of l) { const b = button(`sq ${c}${s.v === "look" || s.v === "block" ? " flag" : ""}`); b.dataset.id = s.id; b.setAttribute("aria-label", s.name); b.setAttribute("aria-current", String(open === s.id)); b.onmouseenter = b.onfocus = () => say.replaceChildren(el("b", "", s.name), "  " + s.what); b.onclick = () => openItem(s.id); q.append(b); }
      g.append(n, q); return g;
    };
    if (used.length) board.append(group("Used", used, "on"));
    if (mine.length) board.append(group("Claude can start these, and didn't", idle, "idle"), group("Only you can start these, and you didn't", you, "you"), say);
    else board.append(el("p", "mu", "No skill of your own yet."));
    const auto = mine.filter((s) => !s.onlyYou).length, typed = mine.length - auto, ran = plugged.filter((s) => s.n).length;
    const h = mine.length ? period().key === "all" ? `You use ${used.length} of the ${plural(mine.length, "skill")} you installed${tail()}` : `${used.length || "None"} of your ${plural(mine.length, "skill")} ran ${when()}`
      : ran ? `${plural(ran, "plugin skill")} ran ${when()}` : "No skill of your own yet";
    const p = mine.length ? [auto ? `Claude reads the description${auto === 1 ? " of 1 of them" : `s of ${auto} of them`} at the start of every chat.` : "", typed ? `${!auto && typed === mine.length ? "All " : "The other "}${typed} wait${typed === 1 ? "s" : ""} for you to type ${typed === 1 ? "its" : "their"} name.` : ""].filter(Boolean).join(" ")
      : "Skills in your skills folder or a project's show up here.";
    const qs = []; if (mine.some((s) => s.v === "off")) qs.push(["Tidy these up", Q.tidy]); qs.push(["Find one I'm missing", Q.miss]);
    const f = filtered("skills", all, "Show");
    const main = pane("Skills", [table([["Skill", "what", nameCell], ["Who can start it", "o2 o3", (s) => {
      if (!s.file) return el("span", "zero", "Not recorded");
      const w = el("span", "", s.onlyYou ? "Only you" : "Claude or you"); if (s.onlyYou) w.append(el("small", "", "Type /" + s.key)); return w;
    }], ["Runs", "r", (o) => numCell(o)], ["Last used", "r o2", lastUsed]], f.list.sort((a, b) => b.n - a.n || a.name.localeCompare(b.name)))], { cls: "flush", side: f.seg });
    return [hero(h, p, qs, board), split(main, lookPane(all), barPane("Where they came from", T.count(all.filter((o) => !o.gone), (o) => o.origin), "sk"))];
  }

  function agentsPage() {
    const all = M.of("agent").sort((a, b) => (b.cost || 0) - (a.cost || 0) || b.n - a.n || a.name.localeCompare(b.name));
    const runs = T.sum(all, (a) => a.n), cost = T.sum(all, (a) => a.cost || 0), dear = all.find((a) => a.cost > 0), often = [...all].sort((a, b) => b.n - a.n)[0];
    const d = el("div", "share board"), ran = all.filter((a) => a.n);
    const shade = new Map(ran.map((a, i) => [a, "c" + (i % 4 + 1)]));
    const row = (title, total, get, fmt) => {
      const w = el("div"), n = el("div", "gn"), b = el("div", "bar"); n.append(el("b", "", title), el("span", "num", total));
      for (const a of ran.filter((x) => get(x) > 0)) { const i = button(shade.get(a)); i.style.flex = get(a) + " 1 0"; i.title = `${a.name}: ${fmt(a)}`; i.setAttribute("aria-label", i.title); i.dataset.id = a.id; i.onclick = () => openItem(a.id); b.append(i); }
      w.append(n, b); return w;
    };
    if (runs) {
      d.append(row("Runs", plural(runs, "run"), (a) => a.n, (a) => plural(a.n, "run")));
      if (cost) d.append(row("Cost", money(cost), (a) => a.cost || 0, (a) => money(a.cost)));
      const lg = el("div", "leg"); for (const a of ran) { const s = el("span"); s.append(el("i", shade.get(a)), a.name); lg.append(s); } d.append(lg);
    } else d.append(el("p", "mu", "No runs to show."));
    let h, p;
    const here = all.filter((a) => !a.gone).length;
    if (!runs) { h = here ? `No agent ran ${when()}` : "No agent yet"; p = here ? `You have ${plural(here, "agent")}. Claude starts one when a job fits, or you ask for it by name.` : "Garret lists an agent once it finds its file or sees it run."; }
    else if (dear) {
      h = ran.length === 1 ? `Only ${dear.name} ran ${when()}` : `${dear.name} is ${Math.round(dear.cost / cost * 100)}% of what agents cost${tail()}`;
      p = `It did ${whole(dear.n)} of ${plural(runs, "run")} and cost ${money(dear.cost)} of ${money(cost)}.`;
      if (often !== dear && often.n > dear.n) p += ` ${often.name} ran more often, ${plural(often.n, "time")}, for ${money(often.cost)}${often.models[0] && often.models[0][0] !== "Not recorded" ? ", mostly on " + often.models[0][0] : ""}.`;
    } else { h = `${often.name} ran most${tail()}`; p = `It did ${whole(often.n)} of ${plural(runs, "run")}. Their cost was not recorded.`; }
    const qs = IDEAS.filter((i) => i.k === "ag").map((i) => [i.title, i]); if (!qs.length) qs.push([Q.miss.label, Q.miss]);
    const main = pane("Agents", [table([["Agent", "what", nameCell], ["Model used most", "o2 o3", (a) => a.models[0] ? a.models[0][0] : el("span", "zero", "None")], ["Runs", "r", (o) => numCell(o)],
      ["Cost", "r", (a) => a.cost == null ? el("span", "zero", "Not recorded") : money(a.cost)], ["Typical run", "r o2 o3", (a) => a.mid == null ? el("span", "zero", a.n ? "Not recorded" : "None") : money(a.mid)], ["Last run", "r o2", lastUsed]], all)], { cls: "flush", note: "Helpers your chats start for one job" });
    const note = el("p", "foot", "Costs are API prices, as Claude Code reports them. On a subscription you pay with your usage limit instead. Typical run: half cost less, half cost more.");
    return [hero(h, p, qs, d), split([main, note], lookPane(all), barPane("Who made them", T.count(all.filter((o) => !o.gone), (o) => o.origin), "ag"))];
  }

  function mcpPage() {
    const all = M.of("mcp").sort((a, b) => b.n - a.n || a.name.localeCompare(b.name)), here = all.filter((o) => !o.gone), calls = T.sum(all, (m) => m.n);
    const dup = M.dups[0], bad = all.filter((m) => m.fail).sort((a, b) => b.fail - a.fail)[0], top = all[0];
    let h, p, pictured = [];
    if (dup) { h = `${dup[0].name} is connected ${dup.length} times`; p = "These look like the same server under different names. One is enough."; pictured = dup; }
    else if (bad) { const tool = T.count(bad.rows.filter((r) => r.fail && r.call), (r) => r.call)[0]; h = `${bad.name} failed ${whole(bad.fail)} of ${plural(bad.n, "call")}${tail()}`; p = `${tool ? `${tool[0]} failed most, ${plural(tool[1], "time")}. ` : ""}${whole(T.sum(all, (m) => m.fail))} of all ${plural(calls, "call")} failed.`; pictured = all.filter((m) => m.n).sort((a, b) => b.fail - a.fail || b.n - a.n).slice(0, 4); }
    else if (calls) { const used = all.filter((m) => m.n); h = used.length === 1 ? `${top.name} is the only server used${tail()}` : `${top.name} gets the most calls${tail()}`; p = `${plural(used.length, "server")} took ${plural(calls, "call")}. None failed.`; pictured = used.slice(0, 4); }
    else { h = here.length ? `No MCP server was called ${when()}` : "No MCP server yet"; p = here.length ? `${plural(here.length, "server")} ${here.length === 1 ? "is" : "are"} configured or known.` : "A server shows up here once it is configured or called."; }
    // The picture holds a few; the table below has them all.
    const extra = pictured.length - 4; if (extra > 0) pictured = pictured.slice(0, 4);
    const wire = el("div", "wire"), most = Math.max(1, ...pictured.map((m) => m.n));
    for (const m of pictured) {
      const b = button(m.gone ? "gone" : ""), t = el("span"), bar = el("span", "hbar"), i = el("i", "mc"); b.dataset.id = m.id;
      t.append(el("b", "", m.name), el("small", "", m.gone ? "No longer installed" : m.origin)); i.style.width = m.n / most * 100 + "%"; bar.append(i);
      b.append(t, bar, el("span", "num", plural(m.n, "call"))); b.onclick = () => openItem(m.id); wire.append(b);
    }
    if (!pictured.length) wire.append(el("p", "mu", "No calls to show."));
    if (extra > 0) wire.append(el("p", "mu", `and ${extra} more`));
    const qs = []; if (dup) qs.push(["Which one should I keep?", IDEAS.find((i) => i.title === "Keep one of each server")]);
    const why = IDEAS.find((i) => i.title.startsWith("Find out why")); if (why) qs.push([why.title.replace("Find out why", "Why does").replace(/ fails$/, " fail?"), why]);
    if (!qs.length) qs.push([Q.check.label, Q.check]);
    const f = filtered("mcp", all, "Show");
    const main = pane("MCP servers", [table([["Server", "what", nameCell], ["Added by", "o2 o3", (m) => m.origin], ["Calls", "r", (o) => numCell(o)], ["Failed", "r o2", (m) => el("span", m.fail ? "" : "zero", whole(m.fail))], ["Last used", "r o2", lastUsed]], f.list)], { cls: "flush", side: f.seg });
    const note = el("p", "foot", "A connector shows up here once it has been used. Garret can't see one that never was.");
    return [hero(h, p, qs, wire), split([main, note], lookPane(all), barPane("Who added them", T.count(here, (o) => o.origin), "mc"))];
  }

  /* ---------- the open item ---------- */
  const h3 = (b, t) => b.append(el("h3", "", t));
  function panel(id, title, sub, fill) {
    if (!open) { const a = document.activeElement, e = a && a.closest && a.closest("[data-id], g[data-t]"), key = e ? keyOf(e) : id; back = { key, at: Math.max(0, marked(key).indexOf(e)) }; }
    openPanel(title, [sub], (b) => { b.classList.add("tbp"); fill(b); });
    open = id; opener = null; mark(); $("panel").querySelector("header button").focus({ preventScroll: true });
  }
  const keyOf = (e) => e.dataset.id || e.dataset.t;
  const marked = (key) => [...$("other").querySelectorAll("[data-id], g[data-t]")].filter((e) => keyOf(e) === key);
  function verdictBox(o) {
    const box = el("div", "vbox v-" + o.v), h = el("div", "vbh"), l = el("ul", "cks"), a = T.asks(o)[0]; h.append(el("b", "", o.vt), badge(o.v)); box.append(h);
    if (T.newer(o) && o.note.theirs && !o.gone && !o.red.length) {
      const d = el("dl", "vers");
      for (const [n, v, s] of [["Yours", o.file ? date(o.file.changed) : "Not recorded", "Read from the file on this computer"], ["Theirs", o.note.theirs, "Found by Claude's check" + (M.notes.checked ? " on " + T.noteDay(M.notes.checked) : "")]]) { const r = el("div"), w = el("dd"); w.append(el("b", "", v), el("small", "", s)); r.append(el("dt", "", n), w); d.append(r); }
      box.append(d);
    } else box.append(el("p", "", o.vw));
    for (const [c, x] of o.ck) { const i = el("li", "ck-" + c); i.append(icon({ ok: "ok", no: "bang", na: "dash" }[c]), el("span", "", x)); l.append(i); }
    box.append(l, askBtn(a.label, a, o.v === "look" || o.v === "off" || o.v === "block" ? "go" : ""));
    // Red signs are marked as fine here or on Worth a look, until the files change.
    const mine = o.gone ? "" : o.redId || o.fineIds[0];
    if (mine) { const b = button("btn", o.redId ? "Looks fine" : "Put it back"); b.onclick = () => markFine({ id: mine }, !!o.redId, b); box.append(b); }
    return box;
  }
  const signName = (s) => T.SIGNS.find((x) => x[0] === s)[1];
  const signAt = (s) => `${s.file}${s.line ? ", line " + s.line : ""}`;
  function strip(o) {
    const s = el("div", "strip35"), mx = Math.max(...o.days, 1);
    o.days.forEach((v, i) => { const b = el("i", v ? KC[o.k] : "z"); b.style.height = v ? Math.max(5, Math.sqrt(v / mx) * 40) + "px" : "2px"; b.title = `${day(M.d0 + i)}: ${v ? plural(v, T.unit(o)) : "nothing"}`; s.append(b); });
    const n = el("div", "runsn"); n.append(el("span", "", day(M.d0)), el("span", "", day(M.d1))); const w = el("div"); w.append(s, n); return w;
  }
  // What came after a skill started, in the same message.
  function ledTo(o) {
    const later = new Set();
    for (const r of o.rows) for (const s of r.s.a ? r.s.a.steps : []) if (s.t > r.s.t && s !== r.s) later.add(s);
    const names = { shell: "Commands", r: "Files", w: "Files", mcp: "MCP calls", web: "Web pages" };
    return { n: later.size, rows: T.count([...later], (s) => names[s.k] || "Other") };
  }
  function history(o) {
    const out = [], here = o.file;
    if (o.note && o.note.status === "newer" && o.note.theirs) out.push([o.note.theirs, "A newer version was published", "new", "Found by Claude's check" + (M.notes.checked ? " on " + T.noteDay(M.notes.checked) : "")]);
    if (o.gone) out.push([here ? date(here.checked) : "", "No longer installed", "now"]);
    if (o.k === "mcp") out.push(["", o.src === "app" ? "Updates with the Claude app" : o.src === "plugin" ? "Updates with its plugin" : o.src === "connector" ? "Runs on the company's own server, so it updates by itself" : "Garret can't see its version", o.gone ? "" : "now"]);
    else if (here) { out.push([date(here.changed), "Its " + (o.k === "agent" ? "file" : "files") + " last changed", o.gone ? "" : "now"]); out.push([date(here.first), "Garret first looked at it"]); }
    else out.push(["", o.src === "plugin" ? "Updates with its plugin" : o.src === "code" ? "Comes with Claude Code and updates with it" : "Updates by itself", "now"]);
    if (o.tn) out.push([date(msAt(o.all[0].t)), `First ${T.unit(o)} Garret saw`]);
    return out;
  }
  function safetyLines(o) {
    const s = el("ul", "safe"), line = (i, text, warn) => { const n = el("li", warn ? "warn" : ""); n.append(icon(i), el("span", "", text)); s.append(n); };
    const found = new Map(); for (const x of o.signs) if (!found.has(x.sign)) found.set(x.sign, x);
    const marks = () => { for (const [sign, x] of found) line(sign === "sending" || sign === "remote_rules" ? "net" : sign === "settings" || sign === "secrets" ? "key" : "code", `${o.red.some((r) => r.sign === sign) ? signName(sign) : T.KNOW[sign]}, ${signAt(x)}`, true); };
    if (o.k === "mcp") { line("ok", "Garret can't read a server's code, only what it was called for"); if (o.src === "app") line("key", "Built into the Claude app"); }
    else if (!o.file) line("dash", o.src === "code" ? "Built in, so there is no file to check" : "Its files aren't checked yet");
    else {
      if (o.k === "skill") line(o.file.scripts ? "code" : "ok", o.file.scripts ? `Comes with ${plural(o.file.scripts, "script")} it can run` : o.partly ? "No script among the files Garret read" : "No scripts, only written instructions");
      else {
        const t = o.file.tools;
        line("key", !t ? "Can use every tool, so it can change files and run commands" : `Its tools: ${t.join(", ") || "none"}`);
        if (o.file.effort) line("dash", `Its file sets the effort to ${o.file.effort}`);
      }
      marks();
      const none = (...l) => !l.some((x) => found.has(x));
      if (o.partly) line("dash", "Partly checked: some of it was too big or could not be read", true);
      else if (o.k === "agent") { if (!found.size) line("ok", "No warning signs in its file"); }
      else {
        if (none("hidden", "scrambled", "orders")) line("ok", "No hidden text, scrambled code or orders against you");
        if (none("download_run", "secrets")) line("ok", "Doesn't download and run code, or read your keys");
        if (none("on_load")) line("ok", "Runs no command when it loads");
      }
    }
    return s;
  }
  function openItem(id) {
    const o = M.by.get(id); if (!o) return;
    const np = o.pj.length, k = KC[o.k];
    panel(id, o.name, o.kindSay, (b) => {
      b.append(el("p", "tblead", o.what), verdictBox(o));
      if (o.red.length) {
        h3(b, "What was found");
        for (const x of o.red.slice(0, 20)) { const e = el("div", "ev1"); e.append(el("small", "", signAt(x)), el("p", "", `${signName(x.sign)}: ${T.SIGNS.find((s) => s[0] === x.sign)[2].toLowerCase()}.`)); b.append(e); }
        h3(b, "What blocking does");
        b.append(el("p", "quiet", o.k === "skill" && o.src !== "plugin" ? "Claude Code refuses to run it, even if a chat asks for it by name. Its files stay, so it can still be looked into. Garret never blocks by itself: you ask, Claude changes the setting."
          : "It stops Claude from running it. Garret never blocks by itself: you ask, and Claude makes the change."));
      }
      if (o.after.length) {
        h3(b, "After it ran");
        for (const f of o.after.slice(0, 8)) { const r = button("lookrow"); r.append(el("b", "", RULES[f.rule][1]), el("small", "", `${f.c.name}, ${day(dayOf(f.t))} at ${clock(f.t)}`)); r.onclick = () => { closePanel(); foundPanel(f); }; b.append(r); }
        rest(b, o.after.length - 8);
      }
      const more = T.asks(o).slice(1);
      if (more.length) { h3(b, "More to ask Claude"); const l = el("div", "asks"); for (const a of more) l.append(askRow(a.label, a)); b.append(l); }
      if (period().key !== "all") h3(b, periodName());
      if (o.k === "agent") facts(b, [[whole(o.n), "Runs"], [money(o.cost), "Cost"], [o.mid == null ? o.n ? "Not recorded" : "None" : money(o.mid), "Typical run"]]);
      else if (o.k === "mcp") facts(b, [[whole(o.n), "Calls"], [whole(o.fail), "Failed"], [np, np === 1 ? "Project" : "Projects"]]);
      else facts(b, [[whole(o.n), "Runs"], [np, np === 1 ? "Project" : "Projects"], [o.lastT == null ? REPLY.older ? "Not lately" : "Never" : ago(stepAgo({ t: o.lastT })), "Last used"]]);
      if (o.n && M.days > 1) { h3(b, o.k === "mcp" ? "When it was called" : "When it ran"); b.append(strip(o)); }
      if (o.k === "skill" && !o.gone && !o.red.length) {
        h3(b, o.tn ? "Say this to use it again" : "Say this to try it");
        const text = o.onlyYou ? "/" + T.safe(o.key) : `Use the ${T.safe(o.key)} skill for this.`;
        b.append(askLink("trybox", { label: "", q: text, folder: "" }, el("span", "", o.onlyYou ? text : `"${text}"`), icon("out")));
      }
      if (o.k === "skill") { const led = ledTo(o); if (led.n) { h3(b, `What it led to: ${plural(led.n, "more step")}`); bars(b, led.rows, k); } }
      const runs = o.k === "agent" ? o.rows.map((r, i) => o.runs[i]) : [];
      if (runs.length > 1 && o.top > 0) {
        h3(b, "What each run cost"); const r = el("div", "runs");
        runs.forEach((v, i) => { const e = el("i", v == null ? "no" : ""); e.style.height = v == null ? "2px" : v / o.top * 100 + "%"; e.title = `Run ${i + 1}: ${v == null ? "not recorded" : money(v)}`; r.append(e); });
        const n = el("div", "runsn"); n.append(el("span", "", "First"), el("span", "", "Highest " + money(o.top)), el("span", "", "Latest")); b.append(r, n);
      }
      if (np) { h3(b, "Where it ran" + tail()); bars(b, o.pj.slice(0, 6).map(([p, n]) => [p === NONE ? "Chats without a folder" : p, n, () => openProject(p)]), k); rest(b, np - 6); }
      if (o.tools.length) { h3(b, `Tools it used most, ${T.since()}`); bars(b, o.tools.slice(0, 8), k); rest(b, o.tools.length - 8); }
      if (o.k === "agent" && o.models.length) {
        h3(b, "Models it ran on"); bars(b, o.models, k);
        if (o.file) b.append(el("p", "note", !o.file.model || o.file.model === "inherit" ? "Same as the chat that starts it." : `Its file asks for ${window.Garret.modelShort(o.file.model)}.`));
      }
      h3(b, o.k === "mcp" ? "When it is used" : "Who can start it");
      b.append(el("p", "quiet", o.gone ? "Not any more." : o.k === "mcp" ? "Claude calls it when a job needs it." : o.k === "agent" ? "Claude, when a job fits, or you by asking for it by name."
        : !o.file ? "Claude, when a job fits, or you by typing its name after a slash." : o.onlyYou ? `Only you, by typing /${o.key}. Claude never starts it.` : `Claude, when a job fits, or you by typing /${o.key}.`));
      h3(b, "Updates"); const u = el("ul", "hist");
      for (const [d, text, c, note] of history(o)) { const i = el("li", c || ""); if (d) i.append(el("time", "", d)); i.append(text); if (note) i.append(el("small", "", note)); u.append(i); }
      b.append(u);
      if (o.note && (o.note.note || o.note.url)) { h3(b, "From Claude's check"); if (o.note.note) b.append(el("p", "quiet", o.note.note)); if (o.note.url) b.append(el("p", "quiet url", o.note.url)); }
      h3(b, o.k === "mcp" || !o.file ? "What it can do" : "Safety check"); b.append(safetyLines(o));
    });
  }
  function openProject(p) {
    const l = M.items.map((o) => [o, (o.pj.find((x) => x[0] === p) || [0, 0])[1]]).filter((x) => x[1]).sort((a, b) => b[1] - a[1]), n = T.sum(l, (x) => x[1]), tot = T.sum(M.items, (o) => o.n), none = p === NONE;
    const found = PROJ.find((x) => !x.scratch && x.name === p);
    panel("p:" + p, none ? "Chats without a folder" : p, none ? "Each one is a single chat, so they share one row" : "Project", (b) => {
      facts(b, [[whole(n), "Uses"], [l.length, "Tools"], [tot ? Math.round(n / tot * 100) + "%" : "0%", "Of all use"]]);
      h3(b, "Ask Claude"); const a = el("div", "asks");
      a.append(none ? askRow("Should any of these be a project?", { q: "Look at my chats that have no project folder. Tell me which ones should become a project of their own and why." + T.SAFE, folder: "" })
        : askRow("What could this project use better?", { q: `Look at how I work in this project and at the skills, agents and MCP servers I have. This project used ${l.length} of them ${tail() ? when() : T.since()}. Suggest at most two I'm not using here that would really help, each with a real example.` + T.SAFE, folder: found ? found.path : "" }));
      b.append(a);
      if (none) {
        const m = new Map(); for (const o of M.items) for (const r of o.rows) if (r.p === NONE) m.set(r.c, (m.get(r.c) || 0) + 1);
        h3(b, "The chats"); const all = [...m].sort((x, y) => y[1] - x[1]); bars(b, all.slice(0, 12).map(([c, v]) => [c.name, v, () => openChatPage(c)]), "ag"); rest(b, all.length - 12);
      }
      for (const [title, kind] of [["Skills", "skill"], ["Agents", "agent"], ["MCP servers", "mcp"]]) {
        const r = l.filter(([o]) => o.k === kind); if (!r.length) continue;
        h3(b, title); bars(b, r.slice(0, 8).map(([o, v]) => [o.name, v, () => openItem(o.id)]), KC[kind]); rest(b, r.length - 8);
      }
    });
  }

  // What the open panel is about is marked wherever it shows.
  function mark() {
    const box = $("other");
    if ($("gbox") && rehot) rehot();
    box.querySelectorAll("tr[data-id]").forEach((r) => r.setAttribute("aria-selected", String(r.dataset.id === open)));
    box.querySelectorAll(".sq, .vi[data-id]").forEach((r) => r.setAttribute("aria-current", String(r.dataset.id === open)));
    box.querySelectorAll("g[data-t]").forEach((r) => r.classList.toggle("sel", r.dataset.t === open));
  }
  // However the panel is closed, focus goes back to where it was opened from.
  new MutationObserver(() => {
    if (!$("panel").hidden || !open) return;
    const { key, at } = back; open = ""; if (here !== "toolbox") return;
    mark();
    const a = document.activeElement;
    if (a && a !== document.body && !$("panel").contains(a)) return;
    const found = marked(key), e = found[at] || found[0];
    (e && e.tagName === "TR" ? e.querySelector("button") : e)?.focus({ preventScroll: true });
  }).observe($("panel"), { attributes: true, attributeFilter: ["hidden"] });

  /* ---------- the page ---------- */
  // Each part says its own news before you press it.
  function tiles() {
    const t = el("div", "sw"); t.setAttribute("role", "tablist"); t.setAttribute("aria-label", "Toolbox");
    const bar = (rows) => { const b = el("span", "mini"); for (const [n, c] of rows) if (n) { const i = el("i", c); i.style.flex = n + " 1 0"; b.append(i); } return b; };
    const of = (k) => M.here.filter((o) => o.k === k), sk = of("skill"), ag = of("agent"), mc = of("mcp"), used = (l) => l.filter((o) => o.n).length;
    const dots = el("span", "mini dots"); [...sk].sort((a, b) => !!b.n - !!a.n).forEach((s) => dots.append(el("i", s.n ? "sk" : "off")));
    const agents = M.of("agent").filter((a) => a.n), cost = T.sum(agents, (a) => a.cost || 0), runs = T.sum(agents, (a) => a.n), dear = [...agents].sort((a, b) => (b.cost || 0) - (a.cost || 0));
    const servers = M.of("mcp"), calls = T.sum(servers, (m) => m.n), failedCalls = T.sum(servers, (m) => m.fail);
    const sum = []; for (const m of servers) (m.wk || [m.n]).forEach((v, i) => { sum[i] = (sum[i] || 0) + v; });
    const col = el("span", "mini col"); for (const v of sum) { const i = el("i", "mc"); i.style.height = v / Math.max(1, ...sum) * 100 + "%"; col.append(i); }
    const rows = [
      ["all", "Everything", M.here.length, !M.here.length ? "Nothing yet" : M.here.length === used(M.here) ? "All used" : `${M.here.length - used(M.here)} not used`, bar([[used(sk), "sk"], [used(ag), "ag"], [used(mc), "mc"], [M.here.length - used(M.here), "off"]])],
      ["skills", "Skills", sk.length, sk.length ? `${used(sk)} used, ${sk.length - used(sk)} not` : "None yet", dots],
      ["agents", "Agents", ag.length, !runs ? ag.length ? "No runs" : "None yet" : cost ? `${money(cost)}, ${Math.round(dear[0].cost / cost * 100)}% on one` : `${plural(runs, "run")}, cost not recorded`, bar(dear.map((a, i) => [cost ? a.cost || 0 : a.n, "c" + (i % 4 + 1)]))],
      ["mcp", "MCP servers", mc.length, mc.length || calls ? `${plural(calls, "call")}, ${whole(failedCalls)} failed` : "None yet", col],
    ];
    rows.forEach(([k, name, n, say, pic], at) => {
      const x = button("swt"), l = el("span", "swl"); x.id = "tbt-" + k; x.setAttribute("role", "tab"); x.setAttribute("aria-selected", String(k === tab)); x.setAttribute("aria-controls", "tbpanel"); x.tabIndex = k === tab ? 0 : -1;
      l.append(el("b", "", name), el("span", "num", n)); x.append(l, pic, el("small", "", say)); x.onclick = () => choose(k);
      x.onkeydown = (e) => { const d = { ArrowRight: 1, ArrowLeft: -1 }[e.key]; if (d) { e.preventDefault(); choose(rows[(at + d + rows.length) % rows.length][0]); } };
      t.append(x);
    });
    return t;
  }
  function choose(k) {
    if (tab === k) return;
    closePanel(); tab = k; fresh = true; draw(); $("other").scrollTop = 0; $("tbt-" + k).focus({ preventScroll: true });
  }
  const keepY = (fn) => { const v = $("other"), y = v.scrollTop; fn(); v.scrollTop = y; };

  // list gives the questions about the page at the moment the menu opens.
  function askMenu(list) {
    const b = button("btn go askb"); b.append(icon("chat"), "Ask Claude", icon("down")); b.setAttribute("aria-haspopup", "dialog"); b.popoverTargetElement = askm;
    b.onclick = (e) => {
      e.preventDefault(); if (askm.matches(":popover-open")) return shutAsks();
      askm.replaceChildren(el("p", "mu", "About this page. Claude opens with the question typed."));
      for (const i of list()) askm.append(askRow(i.title, i));
      askm.showPopover();
      const r = b.getBoundingClientRect(), w = askm.offsetWidth, h = askm.offsetHeight;
      askm.style.left = clamp(r.right - w, 8, Math.max(8, innerWidth - w - 8)) + "px"; askm.style.top = clamp(r.bottom + 6, 8, Math.max(8, innerHeight - h - 8)) + "px";
      askm.querySelector("a")?.focus({ preventScroll: true });
    };
    return b;
  }

  function draw() {
    const v = $("other");
    if (!T.reply) {
      const g = pageTop("Toolbox"); g.classList.add("tbx");
      g.append(el("p", "foot", failed ? `Could not load the toolbox: ${failed}. Trying again.` : "Loading…"));
      return;
    }
    M = T.build(); Q = T.questions(M, T.reply.file); IDEAS = T.ideas(M, Q);
    const tl = el("div", "tl"); tl.append(askMenu(() => {
      const kinds = { all: ["sk", "ag", "mc"], skills: ["sk"], agents: ["ag"], mcp: ["mc"] }[tab], l = IDEAS.filter((i) => kinds.includes(i.k));
      return l.length ? l : [{ ...Q.miss, title: Q.miss.label }];
    }), periodPick());
    const g = pageTop("Toolbox", tl); g.classList.add("tbx"); g.classList.toggle("come", fresh);
    const c = el("div"); c.id = "tbpanel"; c.setAttribute("role", "tabpanel"); c.setAttribute("aria-labelledby", "tbt-" + tab);
    const t = tiles(); g.append(...(M.red.length ? [alarm()] : []), t, c);
    c.append(...{ all: allPage, skills: skillsPage, agents: agentsPage, mcp: mcpPage }[tab]());
    const f = el("p", "foot endn");
    f.append(`Garret never goes online. ${M.notes.checked ? `Descriptions, newer versions and connector names come from Claude's last check, on ${T.noteDay(M.notes.checked)}.` : "Claude hasn't checked these yet, so each description is the item's own."} `, askLink("lnk", Q.check, "Ask for a new check"));
    g.append(f);
    v.setAttribute("aria-label", "Toolbox"); graph(); watchGraph(); mark(); fresh = false;
    if (g.classList.contains("come")) setTimeout(() => g.classList.remove("come"), 900);
    // Asked for from another page, or before the list of files had arrived.
    if (want) { const id = want; want = ""; openItem(id); }
  }

  // The list of files changes rarely: the page shows what it has and draws again if it moved.
  async function refresh() {
    if (loading) return;
    loading = true;
    try {
      const changed = await T.load();
      const was = failed; failed = "";
      if (changed) toolboxArrived();
      // With the panel open the page is left as it is; the next reload draws it.
      if ((changed || was) && here === "toolbox" && $("panel").hidden) keepPlace(draw);
    } catch (e) {
      failed = e.message; if (here === "toolbox" && !T.reply) { draw(); setTimeout(() => { if (here === "toolbox") refresh(); }, 5000); }
    }
    loading = false;
  }

  function page() {
    if ($("tbpanel") == null) fresh = true;
    draw(); refresh();
  }
  // For the other pages: the panel of one item, or a tab, on this page. And the question links.
  page.open = (id) => { if (here === "toolbox" && T.reply) return openItem(id); want = id; location.hash = "toolbox"; };
  page.tab = (k) => { tab = k; fresh = true; };
  return Object.assign(page, { askLink, askMenu });
})();

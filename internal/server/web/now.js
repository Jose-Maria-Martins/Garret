"use strict";
// The Now view: today's sessions, subagents, models and a small live stream.
// Every value from the database is put into the page with textContent, never innerHTML.

(function () {
  const G = window.Garret;
  const $ = G.$, el = G.el;

  const TOOL_KINDS = new Set(["file_read", "file_write", "shell", "web_fetch", "web_search", "mcp_call", "subagent"]);
  const ACTIVE_MS = 10 * 60 * 1000; // a session with a newer event than this is active
  const GAP_MS = 5 * 60 * 1000;     // gaps up to this count as active time
  const LIVE_ROWS = 4;
  const REFETCH_MS = 2000;
  const FALLBACK_MS = 15000;

  const state = {
    day: null,
    live: [],        // newest first, at most LIVE_ROWS rows
    fresh: new Set(), // ids of rows that arrived through the stream and are not drawn yet
    es: null,
    refetch: 0,      // timer of a pending refetch
    poll: 0,
    tick: 0,
    reconnect: 0,
    visible: false,
  };

  // ---- data ----

  function derive(day) {
    const cowork = new Set((day.cowork || []).map((c) => c.id));
    const now = Date.now();
    const items = day.sessions.map((s) => {
      const evs = s.events;
      const domains = new Set(evs.map((e) => e.domain).filter(Boolean));
      const last = evs.length ? evs[0] : null;
      return {
        s,
        cowork: cowork.has(s.id),
        // A typed SubagentStart/Stop row (no tool name) is the same run as its Agent call.
        tools: evs.filter((e) => TOOL_KINDS.has(e.kind) && !(e.kind === "subagent" && !e.tool_name)).length,
        sites: domains.size,
        last,
        active: !!last && last.kind !== "session_end" && now - Date.parse(last.ts) < ACTIVE_MS,
      };
    });
    const times = [];
    for (const s of day.sessions) for (const e of s.events) times.push(Date.parse(e.ts));
    times.sort((a, b) => a - b);
    let activeMs = 0;
    for (let i = 1; i < times.length; i++) {
      if (times[i] - times[i - 1] <= GAP_MS) activeMs += times[i] - times[i - 1];
    }
    const runs = [];
    for (const s of day.sessions) for (const r of s.subagents || []) runs.push(r);
    return { items, runs, activeMs, tools: items.reduce((n, x) => n + x.tools, 0) };
  }

  function newestEvents(day) {
    const all = [];
    for (const s of day.sessions) for (const e of s.events) all.push(e);
    all.sort((a, b) => (a.ts < b.ts ? 1 : a.ts > b.ts ? -1 : b.id - a.id));
    return all.slice(0, LIVE_ROWS);
  }

  async function fetchDay() {
    try {
      const r = await fetch("/api/day?date=" + encodeURIComponent(G.localDate(new Date())), { cache: "no-store" });
      if (!r.ok) throw new Error(r.status + " " + (await r.text()));
      state.day = await r.json();
      state.live = newestEvents(state.day);
      $("nowMsg").textContent = "";
      render();
    } catch (e) {
      $("nowMsg").textContent = "Could not load: " + e.message;
    }
  }

  // At most one fetch every 2 seconds, however many rows arrive.
  function scheduleRefetch() {
    if (state.refetch) return;
    state.refetch = setTimeout(() => {
      state.refetch = 0;
      fetchDay();
    }, REFETCH_MS);
  }

  function onRow(e) {
    let row;
    try { row = JSON.parse(e.data); } catch (err) { return; }
    G.lastEvent = row.ts;
    G.renderRec();
    // A tool call's "before" row is replaced by its "after" row; do not show both.
    const quiet = row.phase === "before" && row.kind !== "subagent";
    if (!quiet && !state.live.some((r) => r.id === row.id)) {
      state.live.unshift(row);
      state.live.length = Math.min(state.live.length, LIVE_ROWS);
      state.fresh.add(row.id);
      renderLive();
    }
    scheduleRefetch();
  }

  function connect() {
    if (!window.EventSource || !state.visible) return;
    const es = new EventSource("/api/live");
    state.es = es;
    es.addEventListener("row", onRow);
    es.addEventListener("usage", scheduleRefetch);
    // The browser reconnects by itself after a dropped connection; the 15 second
    // fetch covers the gap. After a refusal (too many streams) it gives up, so try later.
    es.onerror = () => {
      if (es.readyState === EventSource.CLOSED && state.es === es) {
        es.close();
        state.es = null;
        clearTimeout(state.reconnect);
        state.reconnect = setTimeout(connect, FALLBACK_MS);
      }
    };
  }

  function disconnect() {
    if (state.es) state.es.close();
    state.es = null;
    for (const k of ["refetch", "poll", "tick", "reconnect"]) {
      clearTimeout(state[k]);
      clearInterval(state[k]);
      state[k] = 0;
    }
  }

  // ---- drawing ----

  function badge(text, cls) {
    return el("span", "pill" + (cls ? " " + cls : ""), text);
  }

  function modelBadge(id) {
    const b = el("span", "pill");
    b.append(el("i", "fam fam-" + G.family(id)), document.createTextNode(G.modelShort(id)));
    return b;
  }

  function surfaceName(x) {
    if (x.cowork) return "Cowork";
    return { "code-tab": "Code tab", cli: "CLI" }[x.s.surface] || "Claude Code";
  }

  function sessionBadges(x) {
    const box = el("div", "badges");
    box.append(badge(surfaceName(x)));
    if (!x.cowork && x.s.model) box.append(modelBadge(x.s.model));
    return box;
  }

  function renderMetrics(d) {
    const box = $("metrics");
    box.replaceChildren();
    const u = state.day.usage;
    const byType = new Map();
    for (const r of d.runs) byType.set(r.type, (byType.get(r.type) || 0) + 1);
    const top = [...byType].sort((a, b) => b[1] - a[1] || (a[0] < b[0] ? -1 : 1)).slice(0, 2);
    const hasUsage = u && u.requests > 0;
    const tiles = [
      ["Sessions today", String(state.day.sessions.length), d.items.filter((x) => x.active).length + " active now"],
      ["Subagents", String(d.runs.length), top.length ? top.map((t) => t[0] + " " + t[1]).join(", ") : "none today"],
      ["Cost at API prices", hasUsage ? G.money(u.cost_usd) : "–", hasUsage ? u.requests + " requests" : "no telemetry"],
      ["Tool calls", String(d.tools), "active " + G.dur(d.activeMs)],
    ];
    for (const [label, big, muted] of tiles) {
      const t = el("div", "tile");
      t.append(el("span", "lb", label), el("b", "num", big), el("span", "mu", muted));
      box.append(t);
    }
  }

  function shareBar(models) {
    const total = models.reduce((n, m) => n + m.cost_usd, 0);
    if (!models.length || total <= 0) return null;
    const wrap = el("div", "share");
    const bar = el("div", "bar");
    const legend = el("div", "legend mu");
    for (const m of models) {
      const pct = (m.cost_usd / total) * 100;
      const seg = el("span", "fam-" + G.family(m.model));
      seg.style.width = pct + "%";
      bar.append(seg);
      const item = el("span", "leg");
      item.append(el("i", "fam fam-" + G.family(m.model)), document.createTextNode(G.modelShort(m.model) + " " + Math.round(pct) + "%"));
      legend.append(item);
    }
    wrap.append(bar, legend);
    return wrap;
  }

  function check() {
    const s = G.svg("svg", { viewBox: "0 0 12 12", width: "12", height: "12", "aria-hidden": "true", class: "check" });
    s.append(G.svg("path", { d: "M2.5 6.5l2.5 2.5 4.5-5.5", fill: "none", stroke: "currentColor", "stroke-width": "1.6", "stroke-linecap": "round", "stroke-linejoin": "round" }));
    return s;
  }

  function subagentRow(r, now) {
    const row = el("div", "sub");
    const mark = el("span", "mark-cell");
    mark.append(r.running ? el("i", "pulse") : check());
    const name = el("span", "ellipsis");
    name.append(el("span", "mono", r.type));
    if (r.description && !G.pres) name.append(el("span", "mu", "  " + r.description));
    const t0 = Date.parse(r.start);
    const text = r.running ? "running " + G.dur(now - t0) : G.dur(Date.parse(r.end) - t0, true);
    row.append(mark, name, el("span", "mu", r.model ? G.modelShort(r.model) : ""), el("span", "mu num", text));
    return row;
  }

  function subagentRows(list, now) {
    const running = list.filter((r) => r.running).sort((a, b) => (a.start < b.start ? 1 : -1));
    const done = list.filter((r) => !r.running).sort((a, b) => (a.end < b.end ? 1 : -1));
    const shown = running.concat(done.slice(0, 3));
    const box = el("div", "subs");
    for (const r of shown) box.append(subagentRow(r, now));
    if (list.length > shown.length) box.append(el("div", "mu sub-more", "+" + (list.length - shown.length) + " earlier"));
    return box;
  }

  function activeCard(x, now) {
    const s = x.s;
    const card = el("div", "card");
    const head = el("div", "row");
    const left = el("div", "head-left");
    left.append(el("b", "mono folder", G.folder(s.cwd)));
    const title = G.title(s);
    if (title) left.append(el("span", "mu ellipsis", title));
    head.append(left, sessionBadges(x));
    card.append(head);

    const facts = ["started " + G.hhmm(s.start), G.dur(Date.parse(s.end) - Date.parse(s.start))];
    if (s.usage && s.usage.requests > 0) facts.push(G.money(s.usage.cost_usd));
    facts.push(x.tools + " tool calls", x.sites + " sites");
    card.append(el("div", "mu facts", facts.join(", ")));

    if (s.usage) {
      const bar = shareBar(s.usage.models);
      if (bar) card.append(bar);
    }
    if ((s.subagents || []).length) card.append(subagentRows(s.subagents, now));
    if (x.last) {
      const n = el("div", "nowline");
      n.append(el("span", "mu", "Now:"), G.chip(x.last.kind), el("span", "mono ellipsis", G.target(x.last)), el("span", "mu", G.ago(x.last.ts)));
      card.append(n);
    }
    return card;
  }

  function renderActive(d) {
    const box = $("active");
    box.replaceChildren();
    const now = Date.now();
    const act = d.items.filter((x) => x.active);
    if (!act.length) {
      box.append(el("p", "mu", "No session active right now."));
      return;
    }
    for (const x of act) box.append(activeCard(x, now));
  }

  function renderEarlier(d) {
    const rest = d.items.filter((x) => !x.active);
    $("earlierBox").hidden = !rest.length;
    const box = $("earlier");
    box.replaceChildren();
    for (const x of rest) {
      const s = x.s;
      const a = el("a", "erow");
      a.href = "#timeline";
      const cost = s.usage && s.usage.requests > 0 ? G.money(s.usage.cost_usd) : "";
      const parts = [G.hhmm(s.start) + "–" + G.hhmm(s.end), cost, x.tools + " tool calls", (s.subagents || []).length + " subagents"];
      a.append(el("b", "mono folder", G.folder(s.cwd)), sessionBadges(x), el("span", "mu num", parts.filter(Boolean).join(", ")));
      box.append(a);
    }
  }

  function renderModels() {
    const box = $("models");
    box.replaceChildren();
    const u = state.day.usage;
    if (!u || !u.requests) {
      box.append(el("p", "mu", "No telemetry today."));
      return;
    }
    const total = u.models.reduce((n, m) => n + m.cost_usd, 0);
    for (const m of u.models) {
      const row = el("div", "mrow");
      const top = el("div", "row");
      top.append(el("span", "", G.modelShort(m.model) || "unknown"), el("span", "mono num", G.money(m.cost_usd)));
      const bar = el("div", "bar thin");
      const seg = el("span", "fam-" + G.family(m.model));
      seg.style.width = (total > 0 ? (m.cost_usd / total) * 100 : 0) + "%";
      bar.append(seg);
      const cacheDen = m.input_tokens + m.cache_read_tokens + m.cache_creation_tokens;
      const hit = cacheDen > 0 ? Math.round((m.cache_read_tokens / cacheDen) * 100) : 0;
      row.append(top, bar, el("div", "mu num", "in " + G.kfmt(m.input_tokens) + ", out " + G.kfmt(m.output_tokens) + ", cache hit " + hit + "%, " + m.requests + " requests"));
      box.append(row);
    }
  }

  function renderAgents(d) {
    const box = $("agents");
    box.replaceChildren();
    const counts = { "Code tab": 0, "CLI": 0, "Claude Code, no telemetry": 0, Cowork: 0 };
    for (const x of d.items) {
      if (x.cowork) counts.Cowork++;
      else if (x.s.surface === "code-tab") counts["Code tab"]++;
      else if (x.s.surface === "cli") counts["CLI"]++;
      else counts["Claude Code, no telemetry"]++;
    }
    for (const name in counts) {
      if (!counts[name]) continue;
      const row = el("div", "row line");
      row.append(el("span", "", name), el("span", "mono num", String(counts[name])));
      box.append(row);
    }
    const types = new Map();
    for (const r of d.runs) {
      const t = types.get(r.type) || { n: 0, models: new Map() };
      t.n++;
      if (r.model) t.models.set(r.model, (t.models.get(r.model) || 0) + 1);
      types.set(r.type, t);
    }
    if (types.size) {
      box.append(el("div", "lb sub-head", "Subagents"));
      for (const [type, t] of [...types].sort((a, b) => b[1].n - a[1].n || (a[0] < b[0] ? -1 : 1))) {
        const model = [...t.models].sort((a, b) => b[1] - a[1])[0];
        const row = el("div", "row line");
        const left = el("span", "ellipsis");
        left.append(el("span", "mono", type), el("span", "mu", model ? "  " + G.modelShort(model[0]) : ""));
        row.append(left, el("span", "mono num", String(t.n)));
        box.append(row);
      }
    }
  }

  function renderLive() {
    const box = $("liveList");
    box.replaceChildren();
    for (const r of state.live) {
      const row = el("div", "frow");
      row.append(el("span", "mu num", G.clock(r.ts)), G.chip(r.kind), el("span", "mono ellipsis", G.target(r)));
      row.title = G.target(r);
      if (state.fresh.has(r.id)) {
        row.classList.add("new");
        // Two frames later the class goes, and the background fades out.
        requestAnimationFrame(() => requestAnimationFrame(() => row.classList.remove("new")));
      }
      box.append(row);
    }
    state.fresh.clear();
  }

  function render() {
    if (!state.day) return;
    const empty = !state.day.sessions.length;
    $("nowEmpty").hidden = !empty;
    $("nowBody").hidden = empty;
    if (empty) return;
    const d = derive(state.day);
    renderMetrics(d);
    renderActive(d);
    renderEarlier(d);
    renderModels();
    renderAgents(d);
    renderLive();
  }

  // Times in the cards ("12 s ago", "running 3 min") move without any new data.
  function retick() {
    if (!state.day || !state.day.sessions.length) return;
    const d = derive(state.day);
    renderMetrics(d);
    renderActive(d);
  }

  G.views.now = {
    show() {
      state.visible = true;
      fetchDay();
      connect();
      state.poll = setInterval(fetchDay, FALLBACK_MS);
      state.tick = setInterval(retick, 5000);
    },
    hide() {
      state.visible = false;
      disconnect();
    },
    rerender: render,
  };
})();

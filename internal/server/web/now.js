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
      // The newest tool call; a session with none (Cowork) shows its newest file change.
      const action = evs.find((e) => TOOL_KINDS.has(e.kind) && !(e.kind === "subagent" && !e.tool_name)) || evs.find((e) => e.kind === "file_change");
      return {
        s,
        cowork: cowork.has(s.id),
        // A typed SubagentStart/Stop row (no tool name) is the same run as its Agent call.
        tools: evs.filter((e) => TOOL_KINDS.has(e.kind) && !(e.kind === "subagent" && !e.tool_name)).length,
        sites: domains.size,
        last,
        action,
        changes: evs.filter((e) => e.kind === "file_change").length,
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

  function sessionBadges(x) {
    const bs = [G.surfaceBadge(x.s.surface, x.cowork)];
    if (x.cowork) bs.push(el("span", "bd", "model not reported"));
    else if (x.s.model) bs.push(G.modelBadge(x.s.model));
    return bs;
  }

  function folderHead(x) {
    const left = el("div", "left");
    left.append(G.icon("folder", 16), el("b", "fold tr", G.folder(x.s.cwd)));
    left.append(...sessionBadges(x));
    if (!G.pres && G.title(x.s)) left.append(el("span", "mu tr", G.title(x.s)));
    return left;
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
      ["Cost (API prices)", hasUsage ? G.money(u.cost_usd) : "–", hasUsage ? u.requests + " requests" : "no telemetry"],
      ["Tool calls", String(d.tools), G.dur(d.activeMs) + " active"],
    ];
    for (const [label, big, muted] of tiles) {
      const t = el("div", "tile");
      t.append(el("span", "lb", label), el("b", "", big), el("span", "mu", muted));
      box.append(t);
    }
  }

  // A bar of model shares with its legend text on the right.
  function shareRow(models) {
    const total = models.reduce((n, m) => n + m.cost_usd, 0);
    if (!models.length || total <= 0) return null;
    const row = el("div", "row share");
    const bar = el("div", "bar grow");
    const parts = [];
    for (const m of models) {
      const pct = (m.cost_usd / total) * 100;
      const seg = el("span", "fam-" + G.family(m.model));
      seg.style.width = pct + "%";
      bar.append(seg);
      parts.push(G.modelShort(m.model).split(" ")[0] + " " + Math.round(pct) + "%");
    }
    row.append(bar, el("span", "mu", parts.join(" · ")));
    return row;
  }

  function subagentRow(r, now) {
    const row = el("div", "sub");
    const name = el("span", "tr");
    name.append(r.type);
    if (r.description && !G.pres) name.append(el("span", "mu", " · " + r.description));
    const t0 = Date.parse(r.start);
    const text = r.running ? "running " + G.dur(now - t0) : "done";
    const model = r.model ? G.modelBadge(r.model, text, !r.running) : el("span", "bd", text);
    row.append(G.icon("corner", 14), name, model);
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

  // The word before the target: the tool's name for built-in tools ("Edit", "Bash").
  // An MCP call's target already reads "server/tool", and a subagent's "type: task".
  function verb(ev) {
    if (ev.kind === "file_change") return "changed ";
    if (ev.kind === "mcp_call" || ev.kind === "subagent" || !ev.tool_name) return "";
    return ev.tool_name + " ";
  }

  function activeCard(x, now) {
    const s = x.s;
    const card = el("div", "card");
    const head = el("div", "row");
    const facts = [G.dur(Date.parse(s.end) - Date.parse(s.start))];
    if (s.usage && s.usage.requests > 0) facts.push(G.money(s.usage.cost_usd));
    head.append(folderHead(x), el("span", "mono", facts.join(" · ")));
    card.append(head);
    if (s.usage) {
      const bar = shareRow(s.usage.models);
      if (bar) card.append(bar);
    }
    if ((s.subagents || []).length) card.append(subagentRows(s.subagents, now));
    if (x.action) {
      const n = el("div", "row nowrow");
      const facts = x.cowork ? x.changes + " file changes" : x.tools + " tools · " + x.sites + " sites";
      n.append(el("span", "mono tr now-text", "Now: " + verb(x.action) + G.target(x.action)), el("span", "mu", facts));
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
    // Sessions that were opened and closed without doing anything go into one muted line.
    const busy = (x) => x.tools > 0 || x.changes > 0 || (x.s.subagents || []).length > 0 || (x.s.usage && x.s.usage.requests > 0);
    const empty = rest.filter((x) => !busy(x));
    for (const x of rest.filter(busy)) {
      const s = x.s;
      const a = el("a", "erow");
      a.href = "#session/" + encodeURIComponent(s.id);
      const cost = s.usage && s.usage.requests > 0 ? G.money(s.usage.cost_usd) : "";
      const subs = (s.subagents || []).length;
      const parts = [G.hhmm(s.start) + "–" + G.hhmm(s.end), cost, x.tools + " tool calls", subs ? subs + (subs === 1 ? " subagent" : " subagents") : ""];
      a.append(el("b", "fold", G.folder(s.cwd)), ...sessionBadges(x), el("span", "mu num", parts.filter(Boolean).join(" · ")));
      box.append(a);
    }
    if (empty.length) {
      const more = el("a", "mu erow-more", "+" + empty.length + (empty.length === 1 ? " session" : " sessions") + " with no activity");
      more.href = "#sessions";
      box.append(more);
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
    const t = { input: 0, out: 0, read: 0, make: 0 };
    for (const m of u.models) {
      const row = el("div", "mrow");
      const top = el("div", "row");
      top.append(el("span", "", G.modelShort(m.model) || "unknown"), el("span", "mono", G.money(m.cost_usd)));
      const bar = el("div", "bar");
      const seg = el("span", "fam-" + G.family(m.model));
      seg.style.width = (total > 0 ? (m.cost_usd / total) * 100 : 0) + "%";
      bar.append(seg);
      row.append(top, bar);
      box.append(row);
      t.input += m.input_tokens; t.out += m.output_tokens; t.read += m.cache_read_tokens; t.make += m.cache_creation_tokens;
    }
    const den = t.input + t.read + t.make;
    const hit = den > 0 ? Math.round((t.read / den) * 100) : 0;
    box.append(el("span", "mu", G.kfmt(t.input + t.out + t.read + t.make) + " tokens · cache hit " + hit + "%"));
  }

  function renderAgents(d) {
    const box = $("agents");
    box.replaceChildren();
    const counts = [["Code tab", "terminal", 0], ["CLI", "terminal", 0], ["Claude Code, no telemetry", "terminal", 0], ["Cowork", "briefcase", 0]];
    for (const x of d.items) {
      if (x.cowork) counts[3][2]++;
      else if (x.s.surface === "code-tab") counts[0][2]++;
      else if (x.s.surface === "cli") counts[1][2]++;
      else counts[2][2]++;
    }
    for (const [name, icon, n] of counts) {
      if (!n) continue;
      const row = el("div", "row line");
      const left = el("span", "left");
      left.append(G.icon(icon, 14), name);
      row.append(left, el("span", "mono", String(n)));
      box.append(row);
    }
    const types = new Map();
    for (const r of d.runs) types.set(r.type, (types.get(r.type) || 0) + 1);
    if (types.size) {
      const sorted = [...types].sort((a, b) => b[1] - a[1] || (a[0] < b[0] ? -1 : 1));
      const row = el("div", "row line subhead");
      row.append(el("span", "lb", "Subagents"), el("span", "mu tr", sorted.map(([t, n]) => t + " " + n).join(" · ")));
      box.append(row);
    }
  }

  function renderLive() {
    const box = $("liveList");
    box.replaceChildren();
    const folders = new Map();
    if (state.day) for (const s of state.day.sessions) folders.set(s.id, G.folder(s.cwd));
    for (const r of state.live) {
      const row = el("div", "fr");
      const f = folders.get(r.session_id);
      const text = (f ? f + " · " : "") + G.target(r);
      row.append(el("span", "t", G.clock(r.ts)), G.chip(r.kind), el("span", "tr", text));
      row.title = text;
      if (state.fresh.has(r.id)) {
        row.classList.add("nw");
        // Two frames later the class goes, and the background fades out.
        requestAnimationFrame(() => requestAnimationFrame(() => row.classList.remove("nw")));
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

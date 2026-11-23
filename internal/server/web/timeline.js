"use strict";
// The Timeline view: one day, every session, each event with its raw payload.
// Every value from the database is put into the page with textContent, never innerHTML.

(function () {
  const G = window.Garret;
  const $ = G.$, el = G.el;
  let last = null; // the day as last loaded, for redrawing when presentation mode changes

  function renderCounts(c) {
    const box = $("counts");
    box.replaceChildren();
    const items = [
      ["Sessions", c.sessions, ""],
      ["Sites", c.sites, "distinct domains fetched or named in commands"],
      ["Files written", c.files_written, "distinct files"],
      ["Files changed", c.files_changed, "by commands, not by an agent write"],
      ["Commands", c.commands, "shell calls"],
      ["MCP calls", c.mcp_calls, ""],
    ];
    for (const [label, n, note] of items) {
      const d = el("div", "count");
      d.append(el("b", "", String(n)), el("span", "", note ? label + " (" + note + ")" : label));
      box.append(d);
    }
  }

  function tokens(u) {
    const n = (x) => x.toLocaleString();
    return "input " + n(u.input_tokens) + ", output " + n(u.output_tokens) +
      ", cache read " + n(u.cache_read_tokens) + ", cache write " + n(u.cache_creation_tokens) + " tokens";
  }

  function modelsText(u) {
    return u.models.map((m) => m.model + " " + G.money(m.cost_usd)).join(", ");
  }

  // Day total from Claude Code telemetry; hidden when there is none.
  function renderUsage(u) {
    const p = $("usage");
    p.hidden = !u || !u.requests;
    if (p.hidden) return;
    const d = el("div", "count");
    d.append(el("b", "", G.money(u.cost_usd)), el("span", "", "Cost (" + u.requests + " requests)"));
    $("counts").append(d);
    p.textContent = tokens(u) + ". " + modelsText(u);
  }

  function renderList(id, items) {
    const ul = $(id);
    ul.replaceChildren();
    if (!items.length) {
      ul.append(el("li", "empty", "none"));
      return;
    }
    for (const it of items) {
      const li = el("li");
      li.append(el("span", "n", String(it.count)), el("span", "v", it.name));
      ul.append(li);
    }
  }

  // Cowork sessions seen on the day: the count is the file changes recorded under the session.
  function renderCowork(items) {
    $("coworkBox").hidden = !items.length;
    renderList("cowork", items.map((c) => ({ count: c.file_changes, name: c.id + "  " + c.folders.map(G.path).join("; ") })));
  }

  async function showRaw(row, ev, btn) {
    const open = row.querySelector("pre.raw");
    if (open) {
      open.remove();
      return;
    }
    const pre = el("pre", "raw", "loading...");
    btn.after(pre);
    try {
      const r = await fetch("/api/raw/" + encodeURIComponent(ev.raw_id));
      const text = await r.text();
      let out = text;
      try { out = JSON.stringify(JSON.parse(text), null, 2); } catch (e) { /* show as received */ }
      pre.textContent = out;
    } catch (e) {
      pre.textContent = "could not load the raw payload";
    }
  }

  function installed(inv) {
    const box = el("div", "installed");
    const parts = [
      ["MCP", (inv.mcp || []).map((m) => m.name)],
      ["Skills", (inv.skills || []).map((k) => k.name)],
      ["Plugins", inv.plugins || []],
      ["Hooks", inv.hook_events || []],
    ];
    box.append(el("b", "", "Installed "));
    for (const [label, names] of parts) {
      box.append(el("span", "", label + ": " + (names.length ? names.join(", ") : "none") + "   "));
    }
    return box;
  }

  function renderTimeline(sessions) {
    const box = $("timeline");
    box.replaceChildren();
    if (!sessions.length) {
      box.append(el("p", "empty", "No events on this day."));
      return;
    }
    for (const s of sessions) {
      const sec = el("div", "session");
      const h = el("h3", "", s.id || "(no session id)");
      const where = G.pres ? G.folder(s.cwd) : s.cwd;
      const title = G.title(s);
      h.append(el("span", "", "  " + G.clock(s.start) + " to " + G.clock(s.end) + "  " + where + (title ? "  " + title : "")));
      sec.append(h);
      if (s.usage) {
        const u = el("div", "installed");
        u.append(el("b", "", "Usage "), el("span", "", G.money(s.usage.cost_usd) + ", " + s.usage.requests + " requests, " + tokens(s.usage) + ". " + modelsText(s.usage)));
        sec.append(u);
      }
      if (s.inventory) sec.append(installed(s.inventory));
      for (const ev of s.events) {
        const wrap = el("div");
        const btn = el("button", "row" + (ev.phase === "failed" ? " failed" : ""));
        btn.type = "button";
        const suffix = ev.phase === "before" ? " (started)" : ev.phase === "failed" ? " (failed)" : "";
        const target = G.target(ev);
        btn.append(el("span", "time", G.clock(ev.ts)), G.chip(ev.kind, ev.kind + suffix), el("span", "target", target));
        btn.title = G.pres ? "Raw payload is hidden in presentation mode" : target;
        btn.disabled = G.pres;
        btn.addEventListener("click", () => showRaw(wrap, ev, btn));
        wrap.append(btn);
        sec.append(wrap);
      }
      box.append(sec);
    }
  }

  function renderAll(d) {
    renderCounts(d.counts);
    renderUsage(d.usage);
    renderTimeline(d.sessions);
    renderList("domains", d.domains);
    renderList("files", d.files_written.map((f) => ({ count: f.count, name: G.path(f.name) })));
    renderList("changed", d.files_changed.map((f) => ({ count: f.count, name: G.pres ? f.name.split(" -> ").map(G.lastSeg).join(" -> ") : f.name })));
    renderList("mcp", d.mcp);
    renderCowork(d.cowork || []);
  }

  async function load() {
    const date = $("date").value;
    $("msg").textContent = "loading...";
    try {
      const r = await fetch("/api/day?date=" + encodeURIComponent(date));
      if (!r.ok) throw new Error(r.status + " " + (await r.text()));
      last = await r.json();
      renderAll(last);
      $("msg").textContent = "";
    } catch (e) {
      $("msg").textContent = "Could not load: " + e.message;
    }
  }

  document.addEventListener("DOMContentLoaded", () => {
    $("date").addEventListener("change", load);
    $("today").addEventListener("click", () => {
      $("date").value = G.localDate(new Date());
      load();
    });
  });

  G.views.timeline = {
    show() {
      if (!$("date").value) $("date").value = G.localDate(new Date());
      load();
    },
    hide() {},
    rerender() {
      if (last) renderAll(last);
    },
  };
})();

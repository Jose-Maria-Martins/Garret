"use strict";
// Shared helpers, the recording line, presentation mode and the router.
// Every value from the database is put into the page with textContent, never innerHTML.

(function () {
  const G = (window.Garret = { views: {}, current: "", lastEvent: "", pres: false });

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

  // "2 h 14 min", "6 min", "4 min 55 s" (seconds only when asked), "40 s".
  G.dur = (ms, withSeconds) => {
    const s = Math.max(0, Math.round(ms / 1000));
    const h = Math.floor(s / 3600), m = Math.floor((s % 3600) / 60), sec = s % 60;
    if (h > 0) return h + " h " + m + " min";
    if (m > 0) return m + " min" + (withSeconds && sec ? " " + sec + " s" : "");
    return sec + " s";
  };

  G.money = (n) => "US$" + n.toFixed(2);

  // Token counts: 950, 1.2k, 340k, 4.82M.
  G.kfmt = (n) => {
    if (n < 1000) return String(n);
    if (n < 10000) return (n / 1000).toFixed(1) + "k";
    if (n < 1000000) return Math.round(n / 1000) + "k";
    return (n / 1000000).toFixed(2) + "M";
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

  // Presentation mode, for screenshots. localStorage may be missing or throw.
  try {
    G.pres = window.localStorage.getItem("garret.presentation") === "1";
  } catch (e) { /* the page works without it */ }

  G.lastSeg = (p) => {
    const s = String(p || "").replace(/[\\/]+$/, "");
    const i = Math.max(s.lastIndexOf("/"), s.lastIndexOf("\\"));
    return i >= 0 && i < s.length - 1 ? s.slice(i + 1) : s || String(p || "");
  };

  G.path = (p) => (G.pres ? G.lastSeg(p) : p || "");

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
    subagent: ["agent", "agent"], file_change: ["other", "change"], prompt: ["other", "prompt"],
    session_start: ["other", "start"], session_end: ["other", "end"],
  };

  // A coloured chip for an event kind. The colours are the same in every view.
  G.chip = (kind, label) => {
    const k = KIND[kind] || ["other", kind];
    return G.el("span", "chip k-" + k[0], label || k[1]);
  };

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
      G.renderRec(true);
    } catch (e) {
      G.renderRec(false);
    }
  }

  function route() {
    const name = window.location.hash === "#timeline" ? "timeline" : "now";
    if (name === G.current) return;
    if (G.current && G.views[G.current]) G.views[G.current].hide();
    G.current = name;
    for (const n of ["now", "timeline"]) {
      G.$("view-" + n).hidden = n !== name;
      const a = G.$("nav-" + n);
      if (n === name) a.setAttribute("aria-current", "page");
      else a.removeAttribute("aria-current");
    }
    if (G.views[name]) G.views[name].show();
  }

  document.addEventListener("DOMContentLoaded", () => {
    const box = G.$("pres");
    box.checked = G.pres;
    document.body.classList.toggle("presenting", G.pres);
    box.addEventListener("change", () => {
      G.pres = box.checked;
      document.body.classList.toggle("presenting", G.pres);
      try {
        window.localStorage.setItem("garret.presentation", G.pres ? "1" : "0");
      } catch (e) { /* not remembered */ }
      const v = G.views[G.current];
      if (v) v.rerender();
    });
    pollStatus();
    setInterval(pollStatus, 10000);
    setInterval(() => G.renderRec(), 5000);
    window.addEventListener("hashchange", route);
    route();
  });
})();

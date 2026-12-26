"use strict";
// Agents Wrapped: a weekly recap told as full-screen story cards.
// Every value from the API is put into the page with textContent, never innerHTML.
// The one place that builds markup is the SVG export string, and every value in it goes through esc().
// Nothing here talks to any server except this one. The user's own song is only an object URL in memory.

(function () {
  const G = window.Garret;
  const el = G.el;
  const root = () => G.$("view-wrapped");

  const pad = (n) => String(n).padStart(2, "0");
  const num = (n) => Math.round(Number(n) || 0).toLocaleString("en-US");
  const ease = (p) => 1 - Math.pow(1 - p, 3);
  const MON = ["Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"];
  const WEEKDAYS = ["Sunday", "Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday"];

  const FAM = {
    serif: '"Instrument Serif", Georgia, serif',
    sans: 'Geist, system-ui, sans-serif',
    mono: '"Geist Mono", ui-monospace, Consolas, monospace',
  };
  const FONT_FILES = [
    ["Instrument Serif", "/fonts/instrument-serif.woff2", "400"],
    ["Geist", "/fonts/geist.woff2", "100 900"],
    ["Geist Mono", "/fonts/geist-mono.woff2", "100 900"],
  ];

  // Background and text for each card, in order.
  const PAIRS = [
    ["#1D36D6", "#D6F85C"], ["#FF5A2C", "#160A05"], ["#121212", "#F4F4F4"], ["#FFC6E6", "#3D0A52"],
    ["#0B4F49", "#FFE57A"], ["#2B0D3A", "#FF9BD3"], ["#D6F85C", "#10200A"], ["#1D36D6", "#FFFFFF"],
    ["#FFE14D", "#141414"], ["#4C1D95", "#F5D0FE"], ["#0C0C0C", "#FFFFFF"],
  ];

  const TRACKS = {
    night: { file: "/music/night.ogg", name: "Midnight Drive", bpm: 0 },
    builder: { file: "/music/builder.ogg", name: "Slampe", bpm: 114 },
    quirky: { file: "/music/quirky.ogg", name: "Glitch Stairs", bpm: 100 },
  };

  const CARD_NAMES = {
    cover: "Cover", moves: "Moves", genres: "Genres", sites: "Websites", projects: "Projects",
    conversations: "Conversations", languages: "Languages", commands: "Commands", tools: "Tools",
    crew: "Subagents", bill: "Bill", behind: "Behind the scenes", busiest: "Busiest hour",
    night: "After dark", versus: "Vs last week", personality: "Personality", wrap: "Wrap",
  };

  const VIDEO_CARDS = ["cover", "moves", "genres", "bill", "busiest", "personality", "wrap"];
  const VIDEO_TIP = "For a hit song on Instagram, save it silent and add the song with Instagram's music sticker.";
  const CREDITS = "Music: Midnight Drive by congusbongus, Slampe and Glitch Stairs by Fupi. All CC0, from OpenGameArt.";

  const WEEK_DAYS = ["M", "T", "W", "T", "F", "S", "S"];

  // Set to false to draw the PNG straight onto the canvas instead of through an SVG image.
  const PNG_VIA_SVG = true;

  let data = null;
  let week = "";
  let seq = 0;
  let story = null;

  const reduced = () => !!(window.matchMedia && window.matchMedia("(prefers-reduced-motion: reduce)").matches);

  // ---- share settings ----

  const SHARE_KEY = "garret.wrapped.share";
  const SHARE_LABELS = [
    ["projects", "Show project names"],
    ["titles", "Show conversation titles"],
    ["sites", "Show all site names"],
  ];

  function loadShare() {
    const s = { projects: false, titles: false, sites: false };
    try {
      const j = JSON.parse(window.localStorage.getItem(SHARE_KEY) || "{}");
      for (const k in s) s[k] = j[k] === true;
    } catch (e) { /* defaults */ }
    return s;
  }

  function saveShare(s) {
    try { window.localStorage.setItem(SHARE_KEY, JSON.stringify(s)); } catch (e) { /* not remembered */ }
  }

  // The story on screen shows real names unless presentation mode is on. Exports always follow the settings.
  const SHOW_ALL = { projects: true, titles: true, sites: true };
  const screenShare = () => (G.pres ? loadShare() : SHOW_ALL);

  // ---- text helpers ----

  function ymd(s) {
    const p = String(s || "").split("-").map(Number);
    return new Date(p[0], (p[1] || 1) - 1, p[2] || 1);
  }

  function rangeLabel(d, short) {
    const a = ymd(d.from), b = ymd(d.to);
    const sameYear = a.getFullYear() === b.getFullYear();
    if (short && sameYear && a.getMonth() === b.getMonth()) {
      return a.getDate() + " to " + b.getDate() + " " + MON[b.getMonth()] + " " + b.getFullYear();
    }
    return a.getDate() + " " + MON[a.getMonth()] + (sameYear ? "" : " " + a.getFullYear()) + " to " + b.getDate() + " " + MON[b.getMonth()] + " " + b.getFullYear();
  }

  function agentsLine(d) {
    const names = [];
    for (const s of d.surfaces || []) {
      const n = s.name === "Cowork" ? "Cowork" : "Claude Code";
      if (!names.includes(n)) names.push(n);
    }
    const ses = d.sessions === 1 ? "1 session" : num(d.sessions) + " sessions";
    return names.length ? names.join(" and ") + ", " + ses : ses;
  }

  const skillName = (n) => String(n || "").split(":").pop();
  const plural = (n, one, many) => (n === 1 ? one : many);

  // A chat started without a folder goes by its title, so it needs both settings.
  const named = (p, s) => s.projects && (!p.chat || s.titles);

  function projectName(i, s) {
    const p = (data.projects || [])[i];
    if (p && named(p, s)) return p.folder || "(unknown folder)";
    return "Project " + (i < 26 ? String.fromCharCode(65 + i) : String(i + 1));
  }

  function convTitle(title, j, s) {
    if (!s.titles) return "Conversation " + (j + 1);
    const t = String(title || "").trim();
    return t || "Untitled conversation";
  }

  // This week next to the one before, or "" when they can't be compared. Under 20 moves a ratio says little.
  function against(d, now, then) {
    if (d.partial || !d.vs_last_week || !(then >= 20)) return "";
    const ch = Math.round(((now - then) / then) * 100);
    if (Math.abs(ch) <= 2) return "about the same as the week before";
    return (now >= 3 * then ? Math.round(now / then) + " times" : Math.abs(ch) + "% " + (ch > 0 ? "more than" : "less than")) + " the week before";
  }

  // ---- card models ----
  // A card is a list of blocks. The page draws them as DOM, the exports as an SVG string or on a canvas.

  const K = (s) => ({ t: "kicker", s });
  const Big = (s, o) => Object.assign({ t: "big", s, size: 13 }, o);
  const Txt = (s, o) => Object.assign({ t: "text", s, size: 3 }, o);
  const Note = (s) => ({ t: "note", s });
  const Rows = (rows, o) => Object.assign({ t: "rows", rows, size: 3.4 }, o);
  const intCount = (to, fmt) => ({ to, fmt: fmt || num });

  function barRows(list, max) {
    return list.map((r) => Object.assign({}, r, { pct: max > 0 ? (r.v / max) * 100 : 0 }));
  }

  // How the top project did the week before.
  function topVs(d, s) {
    const p = d.projects[0], vs = against(d, p.moves, p.last_moves);
    if (vs) return [Txt(projectName(0, s) + ": " + vs + ".")];
    if (d.partial || p.last_moves == null) return [];
    return [Txt(projectName(0, s) + (p.last_moves ? " had only " + p.last_moves + plural(p.last_moves, " move", " moves") : " wasn't there") + " the week before.")];
  }

  const TIMES = ["", "", "Twice", "Three times", "Four times", "Five times", "Six times", "Seven times", "Eight times", "Nine times"];
  const PARTS = ["", "", "Half", "A third of", "A quarter of"];

  // The biggest change of the week in a few words: "Three times the hours."
  function weekHeadline(v) {
    const all = [[v.active_ms, "the hours", "more hours", "fewer hours"], [v.moves, "the work", "more work", "less work"]];
    if (v.cost_usd) all.push([v.cost_usd, "the bill", "more spent", "less spent"]);
    const size = ([a, b]) => (a > 0 && b > 0 ? Math.abs(Math.log(a / b)) : 0);
    const [p, noun, more, less] = all.reduce((x, y) => (size(y[0]) > size(x[0]) ? y : x));
    if (size(p) < 0.1) return "Much the same week.";
    const r = p[0] / p[1], up = Math.round(r), down = Math.round(1 / r);
    if (r >= 1.9) return (Math.abs(r - up) <= 0.15 * up / 2 ? TIMES[up] || num(up) + " times" : r.toFixed(1) + " times") + " " + noun + ".";
    if (PARTS[down] && down > 1 && Math.abs(1 / r - down) <= 0.15) return PARTS[down] + " " + noun + ".";
    return Math.round(Math.abs(r - 1) * 100) + "% " + (r > 1 ? more : less) + ".";
  }

  // Why the week was bigger or smaller: more prompts, or more moves for each one.
  function weekReason(v) {
    if (!(v.prompts[0] > 0 && v.prompts[1] > 0 && v.moves[0] > 0 && v.moves[1] > 0)) return "";
    const each = [0, 1].map((i) => v.moves[i] / v.prompts[i]), n = each.map((x) => num(Math.max(1, x))), q = each[0] / each[1], asked = v.prompts[0] / v.prompts[1];
    if (q >= 1.15 && n[0] !== n[1]) return "Each prompt went further: " + n[0] + " moves, up from " + n[1] + ".";
    if (q <= 0.85 && n[0] !== n[1]) return "Each prompt took less: " + n[0] + " moves, down from " + n[1] + ".";
    const still = "each prompt still got about " + n[0] + " " + (n[0] === "1" ? "move" : "moves") + ".";
    return asked >= 1.15 ? "You asked for more, and " + still : asked <= 0.85 ? "You asked for less, but " + still : "You asked about as often, and " + still;
  }

  const BUILD = {
    cover(d) {
      const b = [K("BY GARRET"), Big("Agents\nWrapped", { size: 16, hero: true }),
        Txt(rangeLabel(d, false), { size: 3.6, w: 500 }), Txt(agentsLine(d), { size: 3.2 })];
      if (d.partial) b.push(Txt("So far this week", { size: 2.8, op: 0.7 }));
      return b;
    },

    moves(d) {
      if (!(d.moves >= 1)) return null;
      const b = [];
      if (d.prompts > 0) {
        b.push(K("YOU ASKED"));
        b.push(Big(num(d.prompts) + (d.prompts === 1 ? " time." : " times."), {
          size: 9, count: intCount(d.prompts, (v) => num(v) + (Math.round(v) === 1 ? " time." : " times.")),
        }));
      }
      b.push(K("IT MADE"));
      b.push(Big(num(d.moves), { size: 16, hero: true, count: intCount(d.moves) }));
      b.push(Txt("moves", { size: 5, fam: "serif", hero: true }));
      if (d.prompts > 0) b.push(Txt("About " + Math.round(d.per_prompt) + " tool calls for every prompt."));
      const vs = d.vs_last_week && against(d, d.moves, d.vs_last_week.moves[1]);
      if (vs) b.push(Txt(vs.charAt(0).toUpperCase() + vs.slice(1) + "."));
      return b;
    },

    genres(d) {
      const g = (d.genres || []).slice(0, 6);
      if (g.length < 2) return null;
      const max = Math.max(...g.map((x) => x.pct), 1);
      return [K("TOP GENRES"), Rows(barRows(g.map((x) => ({ l: x.name, r: x.pct + "%", v: x.pct })), max))];
    },

    sites(d, s) {
      let top = ((d.sites && d.sites.top) || []).slice();
      let other = (d.sites && d.sites.other) || 0;
      if (!s.sites) {
        const pub = top.filter((x) => x.public);
        other += top.length - pub.length;
        top = pub;
      }
      if (!top.length) return null;
      const b = [K("TOP WEBSITES"), Big(top[0].domain, { size: 13, hero: true })];
      const rest = top.slice(1, 5).map((x, i) => ({ l: i + 2 + ". " + x.domain, r: num(x.visits) + " visits" }));
      if (rest.length) b.push(Rows(rest, { size: 3 }));
      if (other > 0) b.push(Txt("and " + num(other) + " other " + plural(other, "site", "sites"), { size: 2.8, op: 0.75 }));
      b.push(Note(num(top[0].visits) + " visits to number one."));
      return b;
    },

    projects(d, s) {
      const p = (d.projects || []).slice(0, 5);
      if (p.length < 2) return null;
      const max = Math.max(...p.map((x) => x.moves), 1);
      return [K("HOTTEST PROJECTS"),
        Rows(barRows(p.map((x, i) => ({ l: projectName(i, s), r: num(x.moves), v: x.moves })), max)),
        ...topVs(d, s), Note("Moves per project.")];
    },

    conversations(d, s) {
      const i = (d.projects || []).findIndex((x) => (x.conversations || []).filter((c) => c.title).length >= 2);
      if (i < 0) return null;
      const p = d.projects[i], convs = p.conversations;
      const n = Math.max(p.sessions || 0, convs.length);
      const longest = Math.max(...convs.map((c) => c.active_ms || 0));
      const kick = named(p, s) ? "IN " + String(p.folder || "").toUpperCase() : i ? "IN " + projectName(i, s).toUpperCase() : "IN YOUR TOP PROJECT";
      return [K(kick),
        Big(num(n) + " conversations.", { size: 12, hero: true, count: intCount(n, (v) => num(v) + " conversations.") }),
        Rows(convs.slice(0, 5).map((c, j) => ({ l: convTitle(c.title, j, s), r: G.dur(c.active_ms || 0) })), { size: 3 }),
        Note("The longest ran " + G.dur(longest) + ".")];
    },

    languages(d) {
      const l = (d.languages || []).slice(0, 6);
      if (l.length < 1) return null;
      const max = Math.max(...l.map((x) => x.pct), 1);
      return [K("TOP LANGUAGES"), Rows(barRows(l.map((x) => ({ l: x.name, r: x.pct + "%", v: x.pct })), max)), Note("By files it wrote.")];
    },

    commands(d) {
      const c = (d.commands || []).slice(0, 5);
      if (!c.length) return null;
      const b = [K("FAVOURITE COMMANDS"), Big(c[0].name, { size: 13, hero: true, fam: "mono" }),
        Txt(num(c[0].count) + " times", { size: 3, hero: true })];
      if (c.length > 1) b.push(Rows(c.slice(1).map((x) => ({ l: x.name, r: num(x.count) })), { size: 3.2 }));
      b.push(Note("Just the first word, never the whole command."));
      return b;
    },

    tools(d) {
      const m = (d.mcp || []).slice(0, 5), k = (d.skills || []).slice(0, 5);
      if (!m.length && !k.length) return null;
      const b = [K("TOOLS IT PICKED UP")];
      if (m.length) {
        const t = " MCP " + plural(m.length, "server.", "servers.");
        b.push(Big(m.length + t, { size: 9, hero: true, count: intCount(m.length, (v) => Math.round(v) + t) }));
      }
      if (k.length) {
        const t = " " + plural(k.length, "skill.", "skills.");
        b.push(Big(k.length + t, { size: 9, hero: true, count: intCount(k.length, (v) => Math.round(v) + t) }));
      }
      const cols = [];
      if (m.length) cols.push({ title: "MCP SERVERS", rows: m.map((x) => ({ l: x.name, r: num(x.calls) })) });
      if (k.length) cols.push({ title: "SKILLS", rows: k.map((x) => ({ l: skillName(x.name), r: num(x.uses) })) });
      b.push({ t: "cols", cols });
      return b;
    },

    crew(d) {
      const sa = d.subagents;
      if (!sa || !(sa.runs >= 1)) return null;
      const types = (sa.types || []).slice(0, 5);
      const phrase = (t) => ({ implementer: "the building", "web-fetch": "the web reading", Explore: "the digging", Plan: "the planning" }[t] || "the " + t + " work");
      const foot = types.slice(0, 2).map((t) => {
        const fam = G.family(t.model);
        const who = fam !== "other" ? fam.charAt(0).toUpperCase() + fam.slice(1) : G.modelShort(t.model) || "A helper";
        return who + " did " + phrase(t.type);
      }).join(", ") + ".";
      const b = [K("IT HIRED HELP"),
        Big(num(sa.runs) + " " + plural(sa.runs, "subagent.", "subagents."), {
          size: 10, hero: true, count: intCount(sa.runs, (v) => num(v) + " " + plural(sa.runs, "subagent.", "subagents.")),
        })];
      if (types.length) b.push(Rows(types.map((t) => ({ l: t.type, m: G.modelShort(t.model), r: num(t.runs) })), { size: 3 }));
      if (types.length) b.push(Note(foot));
      return b;
    },

    bill(d) {
      const u = d.usage;
      if (!u) return null;
      const joke = u.cost_usd >= 100 ? "Time to become an Anthropic shareholder." : u.cost_usd >= 25 ? "Your agents have expensive taste." : "A cheap week.";
      const b = [K("AT API PRICES"), Big(G.money(u.cost_usd), { size: 14, hero: true, count: { to: u.cost_usd, fmt: (v) => G.money(v) } })];
      const models = (u.models || []).slice(0, 4);
      if (models.length) b.push(Rows(models.map((m) => ({ l: G.modelShort(m.model), r: G.money(m.cost_usd) })), { size: 3 }));
      b.push(Txt((u.tokens / 1e6).toFixed(1) + "M tokens, " + Math.round(u.cache_hit_pct) + "% read from cache.", { size: 3 }));
      b.push(Txt(joke, { size: 3.2, w: 500 }));
      b.push(Note("What this would cost at API prices, not what you paid."));
      return b;
    },

    behind(d) {
      const bh = d.behind;
      if (!bh) return null;
      const cells = [];
      if (bh.files_written > 0) cells.push({ n: bh.files_written, label: "files written" });
      if (bh.lines > 0) cells.push({ n: bh.lines, label: "lines of code and text" });
      if (bh.screenshots > 0) cells.push({ n: bh.screenshots, label: "screenshots of its own work" });
      cells.push({ n: bh.failed || 0, label: "failed calls" });
      if (cells.length < 2) return null;
      return [K("BEHIND THE SCENES"), { t: "grid", cells }];
    },

    busiest(d) {
      if (!(d.moves >= 1)) return null;
      const b = [K("BUSIEST HOUR"), Big(pad(d.busiest_hour) + ":00", { size: 16, hero: true }),
        { t: "hours", hours: (d.hours || []).slice(0, 24), hi: d.busiest_hour }];
      const day = (d.days || []).find((x) => x.date === d.busiest_day);
      if (day) {
        const dt = ymd(day.date);
        b.push(Note("Busiest day: " + WEEKDAYS[dt.getDay()] + " " + dt.getDate() + " " + MON[dt.getMonth()] + ", " + num(day.moves) + " moves."));
      }
      return b;
    },

    night(d) {
      if (!(d.night_pct > 0)) return null;
      return [K("AFTER DARK"), Big(d.night_pct + "%", { size: 16, hero: true, count: intCount(d.night_pct, (v) => Math.round(v) + "%") }),
        Txt("of its moves came after 22:00.", { size: 3.4 }), ...(d.vs_last_week && !d.partial ? [Txt("The week before: " + d.vs_last_week.night_pct[1] + "%.")] : [])];
    },

    versus(d) {
      const v = d.vs_last_week;
      if (!v || d.partial) return null;
      const rows = [["Prompts", v.prompts, num], ["Moves", v.moves, num], ["Time", v.active_ms, G.dur]];
      if (v.cost_usd) rows.push(["Cost", v.cost_usd, G.money]);
      const b = [K("VS LAST WEEK"), Big(weekHeadline(v), { size: 9.6, hero: true })];
      const why = weekReason(v);
      if (why) b.push(Txt(why, { size: 2.8 }));
      b.push({ t: "week", now: d.days.map((x) => x.moves), last: v.last_days });
      b.push(Rows(rows.map(([l, p, fmt]) => ({ l, r: fmt(p[1]) + " → " + fmt(p[0]) })), { size: 3 }));
      return b;
    },

    personality(d) {
      const p = d.personality;
      if (!p) return null;
      return [K("AGENT PERSONALITY"), Big(p.name, { size: 14, hero: true }), Txt(p.reason, { size: 3.4 })];
    },

    wrap() {
      return [K("THAT'S A WRAP"), Big("See you next week", { size: 14, hero: true }),
        Txt("Garret records every move my agents make on this computer.", { size: 3.2 }), { t: "actions" }];
    },
  };

  function buildCards(d, s) {
    const out = [];
    for (const id of d.cards || []) {
      const f = BUILD[id];
      if (!f) continue;
      let blocks = null;
      try {
        blocks = f(d, s);
      } catch (e) {
        console.error("wrapped: could not build card " + id);
      }
      if (blocks) out.push({ id, blocks });
    }
    return out;
  }

  function palette(ids) {
    const map = {};
    let k = 0;
    for (const id of ids) {
      let p;
      if (id === "cover") p = 0;
      else if (id === "personality") p = 9;
      else if (id === "wrap") p = 10;
      else p = 1 + (k++ % 8);
      map[id] = { bg: PAIRS[p][0], fg: PAIRS[p][1], glow: id === "cover" };
    }
    return map;
  }

  // ---- text measuring and wrapping ----

  const mctx = document.createElement("canvas").getContext("2d");
  const emCache = new Map();

  // Width of a text in ems.
  function em(fam, wt, text) {
    const key = fam + "|" + wt + "|" + text;
    let w = emCache.get(key);
    if (w === undefined) {
      mctx.font = wt + " 100px " + FAM[fam];
      w = mctx.measureText(text).width / 100;
      if (emCache.size > 4000) emCache.clear();
      emCache.set(key, w);
    }
    return w;
  }

  const textW = (fam, wt, size, ls, t) => (em(fam, wt, t) + (ls || 0) * t.length) * size;

  function wrapWords(text, fam, wt, size, wu, ls) {
    const out = [];
    for (const para of String(text).split("\n")) {
      let cur = "";
      for (const w of para.split(/\s+/).filter(Boolean)) {
        const t = cur ? cur + " " + w : w;
        if (cur && textW(fam, wt, size, ls, t) > wu) {
          out.push(cur);
          cur = w;
        } else cur = t;
      }
      out.push(cur);
    }
    return out;
  }

  function ellipsize(text, fam, wt, size, wu) {
    if (textW(fam, wt, size, 0, text) <= wu) return text;
    let t = text;
    while (t.length > 1 && textW(fam, wt, size, 0, t + "…") > wu) t = t.slice(0, -1);
    return t + "…";
  }

  // The size at which the widest word of a big text still fits in wu.
  function fitBig(b, size, wu) {
    const fam = b.fam || "serif";
    let s = size;
    for (const word of String(b.s).split(/\s+/)) {
      if (!word) continue;
      const w = em(fam, 400, word) * s;
      if (w > wu) s = (s * wu) / w;
    }
    return s;
  }

  const bigAt = (b, p) => (b.count ? b.count.fmt(b.count.to * ease(p)) : b.s);

  let fontsP = null;
  function ensureFonts() {
    if (!fontsP) {
      const list = ['400 100px "Instrument Serif"', "400 100px Geist", "500 100px Geist", '400 100px "Geist Mono"', '500 100px "Geist Mono"'];
      fontsP = Promise.all(list.map((f) => document.fonts.load(f, "Aa0 ↑"))).then(() => { emCache.clear(); }, () => { /* fall back to system fonts */ });
    }
    return fontsP;
  }

  // ---- layout: one function turns a card into drawing items for the SVG and canvas exports ----

  const FULL = { count: 1, bars: 1 };

  function layoutCard(card, pal, W, H, mode, prog, footLabel) {
    const wide = mode === "wide";
    const u = wide ? H / 100 : Math.min(H / 100, W / 56.25);
    const wu = W / u;
    const padX = wide ? 9 : 6.5;
    const hasHero = wide && card.blocks.some((b) => b.hero);
    const left = card.blocks.filter((b) => !(hasHero && b.hero));
    const hero = hasHero ? card.blocks.filter((b) => b.hero) : [];
    const colL = { x: padX, w: hasHero ? 88 : wide ? 130 : wu - 2 * padX };
    const colR = { x: 100, w: wu - 100 - padX };
    const top = (wide ? 7 : 11) * u;
    const areaH = H - (wide ? 13 : 9) * u - top;

    function stack(blocks, col, k) {
      const its = [];
      let y = 0;
      const text = (x, yy, t, fam, wt, size, op, anchor, ls) => {
        its.push({ t: "text", x: x * u, y: yy * u, text: t, fam, w: wt, size: size * u, op, anchor: anchor || "start", ls: (ls || 0) * size * u });
      };
      const rect = (x, yy, w, h, op, r) => its.push({ t: "rect", x: x * u, y: yy * u, w: w * u, h: h * u, op, r: (r || 0) * u });

      for (const b of blocks) {
        const x = col.x, w = col.w;
        if (b.t === "kicker") {
          const size = 2.2 * k * (wide ? 1.2 : 1);
          const lines = wrapWords(b.s, "mono", 500, size, w, 0.12);
          lines.forEach((ln, i) => text(x, y + i * size * 1.3 + size * 0.95, ln, "mono", 500, size, 1, "start", 0.12));
          y += lines.length * size * 1.3 + 1.8 * k;
        } else if (b.t === "big") {
          const base = b.size * (wide ? (b.hero ? 1.25 : 1.1) : 1) * k;
          const size = fitBig(b, base, w);
          const fam = b.fam || "serif";
          const lines = wrapWords(bigAt(b, prog.count), fam, 400, size, w, 0);
          lines.forEach((ln, i) => text(x, y + i * size * 0.9 + size * 0.76, ln, fam, 400, size, 1));
          y += lines.length * size * 0.9 + size * 0.1 + 1.2 * k;
        } else if (b.t === "text" || b.t === "note") {
          const note = b.t === "note";
          const size = (note ? 2.2 : b.size) * k * (wide ? 1.2 : 1);
          const fam = b.fam || "sans";
          const wt = b.w || 400;
          const lines = wrapWords(b.s, fam, wt, size, w, 0);
          const mt = (note ? 2.2 : 0.6) * k;
          lines.forEach((ln, i) => text(x, y + mt + i * size * 1.35 + size * 1.0, ln, fam, wt, size, note ? 0.7 : b.op || 0.9));
          y += mt + lines.length * size * 1.35 + 0.8 * k;
        } else if (b.t === "rows") {
          const size = b.size * k * (wide ? 1.2 : 1);
          const hasM = b.rows.some((r) => r.m);
          for (const r of b.rows) {
            const rw = textW("sans", 400, size, 0, r.r || "") / 1;
            const avail = w - rw - 1.5 * k - (hasM ? w * 0.3 : 0);
            text(x, y + size * 1.0, ellipsize(r.l, "sans", 500, size, avail), "sans", 500, size, 1);
            if (r.m) text(x + w * 0.5, y + size * 1.0, ellipsize(r.m, "sans", 400, size * 0.85, w * 0.28), "sans", 400, size * 0.85, 0.75);
            text(x + w, y + size * 1.0, r.r || "", "sans", 400, size, 1, "end");
            if (r.pct != null) {
              rect(x, y + size * 1.3, w, 0.7 * k, 0.2, 0.35 * k);
              rect(x, y + size * 1.3, Math.max(0.35 * k, (w * r.pct * prog.bars) / 100), 0.7 * k, 0.95, 0.35 * k);
              y += size * 1.3 + 0.7 * k + 1.1 * k;
            } else y += size * 1.3 + 1.3 * k;
          }
        } else if (b.t === "hours") {
          const ch = 14 * k, gap = 0.5 * k, bw = (w - 23 * gap) / 24;
          const max = Math.max(...b.hours, 1);
          for (let i = 0; i < 24; i++) {
            const bh = Math.max(0.35 * k, (((b.hours[i] || 0) / max) * ch) * prog.bars);
            rect(x + i * (bw + gap), y + ch - bh, bw, bh, i === b.hi ? 1 : 0.35, 0.3 * k);
          }
          for (const i of [0, 6, 12, 18, 23]) text(x + i * (bw + gap) + bw / 2, y + ch + 2.6 * k, pad(i), "mono", 400, 1.8 * k, 0.7, "middle");
          y += ch + 4 * k;
        } else if (b.t === "week") {
          const ch = 13 * k, gap = 1.4 * k, bw = (w - 6 * gap) / 7, max = Math.max(...b.now, ...b.last, 1);
          for (let i = 0; i < 7; i++) {
            const bx = x + i * (bw + gap), lh = Math.max(0.35 * k, (b.last[i] / max) * ch), nh = Math.max(0.35 * k, (b.now[i] / max) * ch * prog.bars);
            rect(bx, y + 1.5 * k + ch - lh, bw, lh, 0.28, 0.4 * k);
            rect(bx + bw * 0.25, y + 1.5 * k + ch - nh, bw * 0.5, nh, 1, 0.4 * k);
            text(bx + bw / 2, y + ch + 4.2 * k, WEEK_DAYS[i], "mono", 400, 1.8 * k, 0.7, "middle");
          }
          const ly = y + ch + 7.6 * k, half = textW("sans", 400, 2.2 * k, 0, "This week") + 5 * k;
          rect(x, ly - 1.5 * k, 0.9 * k, 1.5 * k, 1, 0.2 * k);
          text(x + 1.8 * k, ly, "This week", "sans", 400, 2.2 * k, 0.8);
          rect(x + half, ly - 1.5 * k, 1.8 * k, 1.5 * k, 0.28, 0.2 * k);
          text(x + half + 2.7 * k, ly, "The week before", "sans", 400, 2.2 * k, 0.8);
          y += ch + 10.4 * k;
        } else if (b.t === "grid") {
          const cw = (w - 2 * k) / 2;
          for (let i = 0; i < b.cells.length; i += 2) {
            let rowH = 0;
            for (let j = i; j < Math.min(i + 2, b.cells.length); j++) {
              const c = b.cells[j];
              const cx = x + (j - i) * (cw + 2 * k);
              const nsize = 9 * k * (wide ? 1.1 : 1);
              text(cx, y + nsize * 0.76, num(c.n * ease(prog.count)), "serif", 400, nsize, 1);
              const lsize = 2.6 * k * (wide ? 1.2 : 1);
              const lines = wrapWords(c.label, "sans", 400, lsize, cw, 0);
              lines.forEach((ln, q) => text(cx, y + nsize * 0.9 + 0.8 * k + q * lsize * 1.3 + lsize, ln, "sans", 400, lsize, 0.8));
              rowH = Math.max(rowH, nsize * 0.9 + 0.8 * k + lines.length * lsize * 1.3 + 2.8 * k);
            }
            y += rowH;
          }
        } else if (b.t === "cols") {
          const cw = b.cols.length > 1 ? (w - 3 * k) / 2 : w;
          let colH = 0;
          b.cols.forEach((c, j) => {
            const cx = x + j * (cw + 3 * k);
            let yy = y;
            text(cx, yy + 1.8 * k, c.title, "mono", 500, 1.8 * k, 0.7, "start", 0.12);
            yy += 3.2 * k;
            const size = 2.8 * k * (wide ? 1.15 : 1);
            for (const r of c.rows) {
              const rw = textW("sans", 400, size, 0, r.r || "");
              text(cx, yy + size, ellipsize(r.l, "sans", 500, size, cw - rw - 1 * k), "sans", 500, size, 1);
              text(cx + cw, yy + size, r.r || "", "sans", 400, size, 0.8, "end");
              yy += size * 1.5;
            }
            colH = Math.max(colH, yy - y);
          });
          y += colH + 0.8 * k;
        }
      }
      return { items: its, h: y };
    }

    let k = 1, L, R = null;
    for (let tries = 0; tries < 4; tries++) {
      L = stack(left, colL, k);
      R = hero.length ? stack(hero, colR, k) : null;
      const hh = Math.max(L.h, R ? R.h : 0) * u;
      if (hh <= areaH || k <= 0.5) break;
      k = Math.max(0.5, ((k * areaH) / hh) * 0.97);
    }

    const items = [];
    const place = (st) => {
      const off = top + Math.max(0, (areaH - st.h * u) / 2);
      for (const it of st.items) {
        it.y += off;
        items.push(it);
      }
    };
    place(L);
    if (R) place(R);

    // Footer: logo, then "Agents Wrapped · dates".
    const ls = wide ? 3.2 : 2.25;
    const fsize = (wide ? 1.9 * 1.3 : 1.9);
    const fy = H - (wide ? 4 : 3.4) * u;
    items.push({ t: "logo", x: padX * u, y: fy - ls * u, size: ls * u });
    items.push({ t: "text", x: (padX + ls + 0.9) * u, y: fy - (ls * u - fsize * u * 0.7) / 2 - fsize * u * 0.1 - (ls - fsize * 0.7) * u / 2 + (ls * u) / 2 - fsize * u * 0.35 + fsize * u * 0.35, text: footLabel, fam: "sans", w: 500, size: fsize * u, op: 0.8, anchor: "start", ls: 0 });
    return { W, H, bg: pal.bg, fg: pal.fg, glow: pal.glow, items, u };
  }

  // ---- export: SVG string ----

  const esc = (v) => String(v).replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;").replace(/"/g, "&quot;").replace(/'/g, "&#39;");
  const f2 = (n) => (Math.round(n * 100) / 100).toString();

  function frameToSvg(fr, fontUris, logoUri) {
    const p = [];
    p.push('<svg xmlns="http://www.w3.org/2000/svg" width="' + fr.W + '" height="' + fr.H + '" viewBox="0 0 ' + fr.W + " " + fr.H + '">');
    p.push("<defs><style>");
    for (const [name, , weight] of FONT_FILES) {
      p.push("@font-face{font-family:'" + esc(name) + "';src:url(" + fontUris[name] + ") format('woff2');font-weight:" + esc(weight) + ";}");
    }
    p.push('</style><radialGradient id="g" gradientUnits="userSpaceOnUse" cx="' + f2(fr.W * 0.85) + '" cy="' + f2(fr.H * 0.1) + '" r="' + f2(fr.W * 0.9) + '">');
    p.push('<stop offset="0" stop-color="#7F9BFF" stop-opacity="0.4"/><stop offset="1" stop-color="#7F9BFF" stop-opacity="0"/></radialGradient></defs>');
    p.push('<rect width="' + fr.W + '" height="' + fr.H + '" fill="' + esc(fr.bg) + '"/>');
    if (fr.glow) p.push('<rect width="' + fr.W + '" height="' + fr.H + '" fill="url(#g)"/>');
    for (const it of fr.items) {
      if (it.t === "text") {
        p.push('<text x="' + f2(it.x) + '" y="' + f2(it.y) + '" font-family="' + esc(FAM[it.fam]) + '" font-size="' + f2(it.size) + '" font-weight="' + esc(it.w) +
          '" fill="' + esc(fr.fg) + '" fill-opacity="' + f2(it.op) + '" text-anchor="' + esc(it.anchor) + '"' + (it.ls ? ' letter-spacing="' + f2(it.ls) + '"' : "") + ">" + esc(it.text) + "</text>");
      } else if (it.t === "rect") {
        p.push('<rect x="' + f2(it.x) + '" y="' + f2(it.y) + '" width="' + f2(it.w) + '" height="' + f2(it.h) + '" rx="' + f2(it.r) + '" fill="' + esc(fr.fg) + '" fill-opacity="' + f2(it.op) + '"/>');
      } else if (it.t === "logo") {
        p.push('<image x="' + f2(it.x) + '" y="' + f2(it.y) + '" width="' + f2(it.size) + '" height="' + f2(it.size) + '" href="' + logoUri + '"/>');
      }
    }
    p.push("</svg>");
    return p.join("");
  }

  // ---- export: canvas ----

  function drawFrame(ctx, fr, alpha, logoImg) {
    ctx.save();
    ctx.globalAlpha = alpha;
    ctx.fillStyle = fr.bg;
    ctx.fillRect(0, 0, fr.W, fr.H);
    if (fr.glow) {
      const g = ctx.createRadialGradient(fr.W * 0.85, fr.H * 0.1, 0, fr.W * 0.85, fr.H * 0.1, fr.W * 0.9);
      g.addColorStop(0, "rgba(127,155,255,0.4)");
      g.addColorStop(1, "rgba(127,155,255,0)");
      ctx.fillStyle = g;
      ctx.fillRect(0, 0, fr.W, fr.H);
    }
    ctx.fillStyle = fr.fg;
    const hasLs = "letterSpacing" in ctx;
    for (const it of fr.items) {
      if (it.t === "text") {
        ctx.globalAlpha = alpha * it.op;
        ctx.font = it.w + " " + it.size + "px " + FAM[it.fam];
        ctx.textAlign = it.anchor === "middle" ? "center" : it.anchor === "end" ? "right" : "left";
        if (hasLs) ctx.letterSpacing = it.ls + "px";
        ctx.fillText(it.text, it.x, it.y);
      } else if (it.t === "rect") {
        ctx.globalAlpha = alpha * it.op;
        ctx.beginPath();
        if (ctx.roundRect) ctx.roundRect(it.x, it.y, it.w, it.h, Math.min(it.r, it.h / 2));
        else ctx.rect(it.x, it.y, it.w, it.h);
        ctx.fill();
      } else if (it.t === "logo" && logoImg) {
        ctx.globalAlpha = alpha;
        ctx.drawImage(logoImg, it.x, it.y, it.size, it.size);
      }
    }
    if (hasLs) ctx.letterSpacing = "0px";
    ctx.restore();
  }

  function b64(buf) {
    const a = new Uint8Array(buf);
    let s = "";
    for (let i = 0; i < a.length; i += 0x8000) s += String.fromCharCode.apply(null, a.subarray(i, i + 0x8000));
    return btoa(s);
  }

  let assetsP = null;
  // The three fonts and the logo, fetched once from this server and kept as data URLs.
  function exportAssets() {
    if (!assetsP) {
      assetsP = (async () => {
        const fonts = {};
        for (const [name, file] of FONT_FILES) {
          const r = await fetch(file);
          if (!r.ok) throw new Error("font " + r.status);
          fonts[name] = "data:font/woff2;base64," + b64(await r.arrayBuffer());
        }
        const lr = await fetch("/logo.svg");
        if (!lr.ok) throw new Error("logo " + lr.status);
        const logoUri = "data:image/svg+xml;base64," + b64(await lr.arrayBuffer());
        const img = new Image();
        await new Promise((ok, no) => { img.onload = ok; img.onerror = no; img.src = "/logo.svg"; });
        return { fonts, logoUri, logoImg: img };
      })();
      assetsP.catch(() => { assetsP = null; });
    }
    return assetsP;
  }

  function download(blob, name) {
    const url = URL.createObjectURL(blob);
    const a = document.createElement("a");
    a.href = url;
    a.download = name;
    document.body.append(a);
    a.click();
    a.remove();
    setTimeout(() => URL.revokeObjectURL(url), 10000);
  }

  function fileFor(blob, name) {
    return new File([blob], name, { type: blob.type.split(";")[0] });
  }

  function canShare(file) {
    return !!(navigator.canShare && navigator.share && navigator.canShare({ files: [file] }));
  }

  const SHARE_PNG = (() => {
    try { return canShare(new File([new Uint8Array(8)], "a.png", { type: "image/png" })); } catch (e) { return false; }
  })();

  // Runs fn with the story paused, then puts the pause back as it was.
  async function withPause(S, fn) {
    const was = S.paused;
    S.paused = true;
    syncPause();
    try {
      return await fn();
    } finally {
      if (story === S) { S.paused = was; syncPause(); }
    }
  }

  async function shareFile(file) {
    const S = story;
    if (!S) return;
    await withPause(S, async () => {
      try {
        await navigator.share({ files: [file] });
      } catch (e) {
        if (e && e.name === "AbortError") return;
        toast(e && e.name === "NotAllowedError" ? "Press Share again." : "Could not open the share window.");
      }
    });
  }

  // ---- music ----

  const fades = new Map();
  function fade(a, to, ms, done) {
    if (fades.has(a)) clearInterval(fades.get(a));
    const from = a.volume, t0 = performance.now();
    const id = setInterval(() => {
      const p = Math.min(1, (performance.now() - t0) / ms);
      a.volume = Math.max(0, Math.min(1, from + (to - from) * p));
      if (p >= 1) {
        clearInterval(id);
        fades.delete(a);
        if (done) done();
      }
    }, 40);
    fades.set(a, id);
  }

  function playTrack(key) {
    const m = story.music;
    if (key === "mine" && !m.own) return;
    if (!m.audio) {
      m.audio = new Audio();
      m.audio.loop = true;
    }
    const a = m.audio;
    a.src = key === "mine" ? m.own : TRACKS[key].file;
    a.volume = 0;
    m.track = key;
    const pr = a.play();
    if (pr && pr.catch) pr.catch(() => { if (story && story.music === m && m.track === key) { m.track = ""; syncMusic(); } });
    fade(a, 0.85, 1000);
    syncMusic();
  }

  function stopTrack() {
    const m = story.music;
    m.track = "";
    if (m.audio) {
      const a = m.audio;
      fade(a, 0, 500, () => { if (!m.track) a.pause(); });
    }
    syncMusic();
  }

  // When the story closes: fade out, then drop the audio and revoke the user's own song.
  function disposeMusic(m) {
    const revoke = () => { if (m.own) { URL.revokeObjectURL(m.own); m.own = ""; } };
    if (m.audio && m.track) {
      const a = m.audio;
      fade(a, 0, 1000, () => {
        a.pause();
        a.removeAttribute("src");
        a.load();
        revoke();
        if (m.actx) m.actx.close().catch(() => {});
      });
    } else {
      if (m.audio) { m.audio.pause(); m.audio.removeAttribute("src"); }
      revoke();
      if (m.actx) m.actx.close().catch(() => {});
    }
  }

  function cardMs() {
    const m = story.music;
    if (!m.track) return 7000;
    const t = TRACKS[m.track];
    return t && t.bpm ? (12 * 60000) / t.bpm : 7000;
  }

  // ---- the story: DOM ----

  const SVGP = {
    pause: "M8 5v14M16 5v14", play: "M7 5l12 7-12 7z", close: "M6 6l12 12M18 6L6 18",
    music: "M9 18V6l10-2v12M9 18a2.5 2.5 0 1 1-5 0 2.5 2.5 0 0 1 5 0zM19 16a2.5 2.5 0 1 1-5 0 2.5 2.5 0 0 1 5 0z",
    save: "M12 4v11M7 11l5 5 5-5M5 20h14",
    share: "M12 15V4M8 8l4-4 4 4M5 12v8h14v-8",
  };

  function icon(name) {
    const s = G.svg("svg", { viewBox: "0 0 24 24", fill: "none", stroke: "currentColor", "stroke-width": "2", "stroke-linecap": "round", "stroke-linejoin": "round", "aria-hidden": "true" });
    s.append(G.svg("path", { d: SVGP[name] }));
    return s;
  }

  function iconBtn(name, label, on) {
    const b = el("button", "wr-ib");
    b.type = "button";
    b.title = label;
    b.setAttribute("aria-label", label);
    b.append(icon(name));
    b.addEventListener("click", (e) => { e.stopPropagation(); on(b); });
    return b;
  }

  function domBlock(b, ctx) {
    ctx.i++;
    const rise = (node) => {
      node.classList.add("wr-rise");
      node.style.setProperty("--d", 120 + ctx.i * 70 + "ms");
      return node;
    };
    if (b.t === "kicker") return rise(el("div", "wr-k", b.s));
    if (b.t === "big") {
      const size = fitBig(b, b.size, ctx.cw);
      const d = el("div", "wr-big" + (b.fam === "mono" ? " wr-mono" : ""));
      d.style.setProperty("--s", String(size));
      if (b.count) {
        const sp = el("span", "wr-rise", reduced() ? b.s : b.count.fmt(0));
        sp.style.setProperty("--d", "0ms");
        d.append(sp);
        ctx.counts.push({ node: sp, fmt: b.count.fmt, to: b.count.to });
      } else {
        for (const line of b.s.split("\n")) {
          const ln = el("div", "wr-line");
          line.split(/\s+/).filter(Boolean).forEach((w, j, arr) => {
            const sp = el("span", "wr-w", w + (j < arr.length - 1 ? " " : ""));
            sp.style.setProperty("--d", ctx.words++ * 60 + "ms");
            ln.append(sp);
          });
          d.append(ln);
        }
      }
      return d;
    }
    if (b.t === "text" || b.t === "note") {
      const d = el("div", b.t === "note" ? "wr-note" : "wr-text", b.s);
      if (b.t === "text") {
        d.style.setProperty("--s", String(b.size));
        if (b.op) d.style.setProperty("--o", String(b.op));
        if (b.w) d.style.fontWeight = String(b.w);
        if (b.fam === "serif") d.classList.add("wr-serifx");
      }
      return rise(d);
    }
    if (b.t === "rows") {
      const box = el("div", "wr-rows");
      box.style.setProperty("--s", String(b.size));
      for (const r of b.rows) {
        const row = el("div", "wr-row" + (r.m ? " wr-m" : ""));
        row.append(el("span", "wr-rl", r.l));
        if (r.m) row.append(el("span", "wr-rm", r.m));
        row.append(el("span", "wr-rr", r.r || ""));
        if (r.pct != null) {
          const tr = el("span", "wr-track");
          const f = el("i", "wr-fill");
          f.style.setProperty("--p", Math.max(1, r.pct) + "%");
          tr.append(f);
          row.append(tr);
        }
        box.append(row);
      }
      return rise(box);
    }
    if (b.t === "hours") {
      const box = el("div", "wr-hours");
      const bars = el("div", "wr-hbars");
      const max = Math.max(...b.hours, 1);
      for (let i = 0; i < 24; i++) {
        const bar = el("i", "wr-hb" + (i === b.hi ? " hi" : ""));
        bar.style.setProperty("--h", Math.max(2, ((b.hours[i] || 0) / max) * 100) + "%");
        bars.append(bar);
      }
      const ticks = el("div", "wr-hticks");
      for (let i = 0; i < 24; i++) ticks.append(el("span", "", [0, 6, 12, 18, 23].includes(i) ? pad(i) : ""));
      box.append(bars, ticks);
      return rise(box);
    }
    if (b.t === "week") {
      const box = el("div", "wr-week"), bars = el("div", "wr-wbars"), key = el("div", "wr-wkey"), max = Math.max(...b.now, ...b.last, 1);
      WEEK_DAYS.forEach((name, i) => {
        const day = el("div", "wr-wd"), col = el("div", "wr-wcol");
        for (const [cls, n] of [["was", b.last[i]], ["is", b.now[i]]]) {
          const bar = el("i", "wr-wb " + cls);
          bar.style.setProperty("--h", Math.max(2, (n / max) * 100) + "%");
          bar.style.setProperty("--d", 200 + i * 60 + "ms");
          col.append(bar);
        }
        day.append(col, el("span", "", name));
        bars.append(day);
      });
      for (const [cls, name] of [["is", "This week"], ["was", "The week before"]]) {
        const s = el("span", "", name);
        s.prepend(el("i", cls));
        key.append(s);
      }
      box.append(bars, key);
      return rise(box);
    }
    if (b.t === "grid") {
      const box = el("div", "wr-grid");
      for (const c of b.cells) {
        const cell = el("div", "wr-cell");
        const n = el("div", "wr-cn", reduced() ? num(c.n) : "0");
        ctx.counts.push({ node: n, fmt: num, to: c.n });
        cell.append(n, el("div", "wr-cl", c.label));
        box.append(cell);
      }
      return rise(box);
    }
    if (b.t === "cols") {
      const box = el("div", "wr-cols");
      for (const c of b.cols) {
        const col = el("div", "wr-col");
        col.append(el("div", "wr-ct", c.title));
        for (const r of c.rows) {
          const row = el("div", "wr-crow");
          row.append(el("span", "wr-rl", r.l), el("span", "wr-rr", r.r));
          col.append(row);
        }
        box.append(col);
      }
      return rise(box);
    }
    if (b.t === "actions") return rise(actionsDom());
    return el("div");
  }

  function actionsDom() {
    const box = el("div", "wr-actions");
    const mk = (label, on) => {
      const b = el("button", "wr-pill", label);
      b.type = "button";
      b.addEventListener("click", (e) => { e.stopPropagation(); on(b); });
      return b;
    };
    const save = mk("Save this card", (b) => saveMenu(b));
    const vid = mk("Save the story video", () => recordVideo());
    const again = mk("Replay", () => { closeMenu(); goTo(0); story.paused = false; syncPause(); });
    const tip = el("div", "wr-tip", VIDEO_TIP);
    const status = el("div", "wr-recbox");
    status.hidden = true;
    const msg = el("span", "", "");
    const share = mk("Share the video", () => { if (story && story.video) shareFile(story.video); });
    share.hidden = true;
    const cancel = el("button", "wr-pill wr-ghost", "Cancel");
    cancel.type = "button";
    cancel.addEventListener("click", (e) => { e.stopPropagation(); if (story && story.rec) story.rec.cancel(); });
    status.append(msg, share, cancel);
    box.append(save, vid, again, tip, status);
    story.ui = { vid, save, again, status, msg, tip, cancel, share };
    syncVideoUi();
    return box;
  }

  function syncVideoUi() {
    const ui = story && story.ui;
    if (!ui) return;
    const rec = !!story.rec, video = story.video;
    ui.vid.disabled = rec;
    ui.save.disabled = rec;
    ui.again.disabled = rec;
    ui.status.hidden = !(rec || video);
    ui.tip.hidden = !ui.status.hidden;
    ui.cancel.hidden = !rec;
    ui.share.hidden = rec || !(video && canShare(video));
    if (!rec && video) ui.msg.textContent = "Video saved.";
  }

  function buildCardDom() {
    const card = story.cards[story.idx];
    const pal = story.pal[card.id];
    const rootEl = el("div", "wr-card");
    rootEl.style.background = pal.bg;
    rootEl.style.color = pal.fg;
    if (pal.glow) rootEl.append(el("div", "wr-glow"));
    const body = el("div", "wr-body");
    story.counts = [];
    story.ui = null;
    const ctx = { i: 0, words: 0, counts: story.counts, cw: story.w / story.u - 13 };
    for (const b of card.blocks) body.append(domBlock(b, ctx));
    const foot = el("div", "wr-foot");
    const logo = el("img");
    logo.src = "/logo.svg";
    logo.alt = "";
    logo.width = 18;
    logo.height = 18;
    foot.append(logo, el("span", "", story.foot));
    rootEl.append(body, foot);
    return rootEl;
  }

  function showCard() {
    const old = story.cardEl;
    const rootEl = buildCardDom();
    story.cardEl = rootEl;
    if (old) old.replaceWith(rootEl);
    else story.stage.prepend(rootEl);
    story.cardStart = performance.now();
    if (reduced()) rootEl.classList.add("wr-go");
    else requestAnimationFrame(() => requestAnimationFrame(() => { if (story && story.cardEl === rootEl) rootEl.classList.add("wr-go"); }));
    // The top bar and progress take the card's text colour.
    story.top.style.color = story.pal[story.cards[story.idx].id].fg;
    story.segs.forEach((s, i) => { s.style.setProperty("--f", i < story.idx ? "1" : "0"); });
    const wrapEl = story.cards[story.idx].id === "wrap";
    story.saveTop.hidden = false;
    if (!wrapEl) story.ui = null;
  }

  function goTo(i) {
    if (!story || story.rec) return;
    story.idx = Math.max(0, Math.min(story.cards.length - 1, i));
    story.elapsed = 0;
    showCard();
  }

  const next = () => { if (story && story.idx < story.cards.length - 1) goTo(story.idx + 1); };
  const prev = () => {
    if (!story) return;
    if (story.idx > 0) goTo(story.idx - 1);
    else { story.elapsed = 0; showCard(); }
  };

  function syncPause() {
    if (!story) return;
    const b = story.pauseBtn;
    b.replaceChildren(icon(story.paused ? "play" : "pause"));
    b.title = story.paused ? "Resume (P)" : "Pause (P)";
    b.setAttribute("aria-label", b.title);
  }

  function syncMusic() {
    if (!story) return;
    story.musicBtn.classList.toggle("on", !!story.music.track);
  }

  function sizeStage() {
    if (!story) return;
    const W = window.innerWidth, H = window.innerHeight;
    let w, h;
    if (W <= 600) { w = W; h = H; } else { h = Math.min(H, (W * 16) / 9); w = (h * 9) / 16; }
    story.w = w;
    story.h = h;
    story.u = Math.min(h / 100, w / 56.25);
    story.stage.style.width = w + "px";
    story.stage.style.height = h + "px";
    story.stage.style.setProperty("--u", story.u + "px");
  }

  function tick(now) {
    if (!story) return;
    const dt = Math.min(100, now - story.last);
    story.last = now;
    const lastCard = story.idx === story.cards.length - 1;
    const dur = cardMs();
    if (!story.paused && !story.holding && !story.rec) {
      story.elapsed += dt;
      if (story.elapsed >= dur) {
        if (lastCard) story.elapsed = dur;
        else next();
      }
    }
    const f = Math.min(1, story.elapsed / dur);
    if (story.segs[story.idx]) story.segs[story.idx].style.setProperty("--f", String(f));
    const p = reduced() ? 1 : Math.min(1, (now - story.cardStart) / 700);
    for (const c of story.counts) c.node.textContent = c.fmt(c.to * ease(p));
    story.raf = requestAnimationFrame(tick);
  }

  // ---- menus and notes inside the story ----

  function closeMenu() {
    if (story && story.menu) {
      story.menu.remove();
      story.menu = null;
    }
  }

  function popMenu(anchor, entries) {
    closeMenu();
    const m = el("div", "wr-menu");
    m.setAttribute("role", "menu");
    for (const e of entries) {
      const b = el("button", "wr-mi" + (e.sel ? " sel" : ""), e.label);
      b.type = "button";
      b.setAttribute("role", "menuitem");
      b.addEventListener("click", (ev) => { ev.stopPropagation(); closeMenu(); e.on(); });
      m.append(b);
    }
    story.stage.append(m);
    const a = anchor.getBoundingClientRect(), s = story.stage.getBoundingClientRect();
    m.style.top = a.bottom - s.top + 6 + "px";
    m.style.right = Math.max(6, s.right - a.right) + "px";
    story.menu = m;
    const first = m.querySelector("button");
    if (first) first.focus();
  }

  let toastT = 0;
  function toast(text) {
    if (!story) return;
    story.toast.textContent = text;
    story.toast.hidden = false;
    clearTimeout(toastT);
    toastT = setTimeout(() => { if (story) story.toast.hidden = true; }, 3500);
  }

  function musicMenu(anchor) {
    const mood = (data.personality && data.personality.mood) || "builder";
    const m = story.music;
    const entries = ["night", "builder", "quirky"].map((k) => ({
      label: TRACKS[k].name + (k === mood ? " (this week's pick)" : ""), sel: m.track === k, on: () => playTrack(k),
    }));
    entries.push({ label: "No music", sel: !m.track, on: () => stopTrack() });
    entries.push({ label: "Use my own song…", sel: m.track === "mine", on: () => story.file.click() });
    popMenu(anchor, entries);
  }

  function onMusicBtn(btn) {
    const m = story.music;
    if (!m.track) {
      const mood = (data.personality && data.personality.mood) || "builder";
      playTrack(TRACKS[mood] ? mood : "builder");
    }
    if (story.menu) closeMenu();
    else musicMenu(btn);
  }

  function saveMenu(anchor) {
    popMenu(anchor, [
      { label: "Story 1080 × 1920", on: () => saveCard("story") },
      { label: "Wide 1200 × 630", on: () => saveCard("wide") },
      ...(window.ClipboardItem && navigator.clipboard ? [{ label: "Copy picture", on: () => copyCard() }] : []),
    ]);
  }

  // ---- export actions ----

  function exportFrame(id, mode, prog) {
    const share = loadShare();
    const card = buildCards(data, share).find((c) => c.id === id);
    if (!card) return null;
    const W = mode === "wide" ? 1200 : 1080, H = mode === "wide" ? 630 : 1920;
    return layoutCard(card, story.pal[id], W, H, mode, prog, story.foot);
  }

  // Makes the card picture. Returns { blob, fr, name }, or null when the card has nothing to share.
  async function renderCard(id, mode) {
    await ensureFonts();
    const fr = exportFrame(id, mode, FULL);
    if (!fr) return null;
    const assets = await exportAssets();
    const canvas = document.createElement("canvas");
    canvas.width = fr.W;
    canvas.height = fr.H;
    const ctx = canvas.getContext("2d");
    let done = false;
    if (PNG_VIA_SVG) {
      try {
        const svg = frameToSvg(fr, assets.fonts, assets.logoUri);
        const url = URL.createObjectURL(new Blob([svg], { type: "image/svg+xml" }));
        try {
          const img = new Image();
          await new Promise((ok, no) => { img.onload = ok; img.onerror = no; img.src = url; });
          ctx.drawImage(img, 0, 0, fr.W, fr.H);
          done = true;
        } finally {
          URL.revokeObjectURL(url);
        }
      } catch (e) { /* draw it straight onto the canvas instead */ }
    }
    if (!done) drawFrame(ctx, fr, 1, assets.logoImg);
    const blob = await new Promise((ok) => canvas.toBlob(ok, "image/png"));
    if (!blob) throw new Error("no image");
    return { blob, fr, name: "agents-wrapped-" + data.week + "-" + id + (mode === "wide" ? "-wide" : "") + ".png" };
  }

  const NOTHING_TO_SHARE = "This card has nothing to share with your share settings.";

  async function saveCard(mode) {
    if (!story) return;
    const id = story.cards[story.idx].id;
    toast("Making the picture…");
    try {
      const r = await renderCard(id, mode);
      if (!r) { toast(NOTHING_TO_SHARE); return; }
      download(r.blob, r.name);
      toast("Saved " + r.fr.W + " × " + r.fr.H + " picture.");
    } catch (e) {
      toast("Could not save the picture.");
    }
  }

  async function shareCard() {
    const S = story;
    if (!S) return;
    if (S.rec) { toast("Wait for the video to finish."); return; }
    const id = S.cards[S.idx].id;
    await withPause(S, async () => {
      toast("Making the picture…");
      let r;
      try {
        r = await renderCard(id, "story");
      } catch (e) {
        toast("Could not make the picture.");
        return;
      }
      if (!r) { toast(NOTHING_TO_SHARE); return; }
      if (story !== S) return;
      S.toast.hidden = true;
      await shareFile(fileFor(r.blob, r.name));
    });
  }

  async function copyCard() {
    if (!story) return;
    const id = story.cards[story.idx].id;
    let empty = false;
    const png = renderCard(id, "story").then((r) => {
      if (!r) { empty = true; throw new Error("nothing to share"); }
      return r.blob;
    });
    try {
      await navigator.clipboard.write([new ClipboardItem({ "image/png": png })]);
      toast("Copied. Paste it anywhere.");
    } catch (e) {
      toast(empty ? NOTHING_TO_SHARE : "Could not copy the picture.");
    }
  }

  function pickMime() {
    const list = ["video/mp4;codecs=avc1.42E01E,mp4a.40.2", "video/mp4", "video/webm;codecs=vp9,opus", "video/webm"];
    if (typeof MediaRecorder === "undefined") return "";
    return list.find((m) => MediaRecorder.isTypeSupported(m)) || "";
  }

  async function recordVideo() {
    if (!story || story.rec) return;
    if (typeof MediaRecorder === "undefined") { toast("This browser cannot record video."); return; }
    closeMenu();
    const S = story;
    const mime = pickMime();
    let rec = null, rafId = 0, cancelled = false, finished = false;
    const m = story.music;
    try {
      await ensureFonts();
      const assets = await exportAssets();
      const ids = VIDEO_CARDS.filter((id) => story.cards.some((c) => c.id === id));
      const frames = ids.map((id) => ({ id, card: buildCards(data, loadShare()).find((c) => c.id === id) })).filter((x) => x.card);
      if (!frames.length) { toast("Nothing to record."); return; }
      const W = 1080, H = 1920, PER = 3000, FADE = 200, total = frames.length * PER;
      const canvas = document.createElement("canvas");
      canvas.width = W;
      canvas.height = H;
      const ctx = canvas.getContext("2d");
      const stream = canvas.captureStream(30);
      let mixDest = null;
      if (m.audio && m.track) {
        if (!m.actx) {
          m.actx = new (window.AudioContext || window.webkitAudioContext)();
          m.src = m.actx.createMediaElementSource(m.audio);
          m.src.connect(m.actx.destination);
        }
        await m.actx.resume();
        mixDest = m.actx.createMediaStreamDestination();
        m.src.connect(mixDest);
        for (const t of mixDest.stream.getAudioTracks()) stream.addTrack(t);
      }
      const chunks = [];
      rec = new MediaRecorder(stream, mime ? { mimeType: mime, videoBitsPerSecond: 6000000 } : undefined);
      rec.ondataavailable = (e) => { if (e.data && e.data.size) chunks.push(e.data); };
      const stopped = new Promise((ok) => { rec.onstop = ok; });
      const frameAt = (i, t) => layoutCard(frames[i].card, story.pal[frames[i].id], W, H, "story", { count: Math.min(1, t / 700), bars: Math.min(1, t / 700) }, story.foot);
      const finals = frames.map((f) => layoutCard(f.card, story.pal[f.id], W, H, "story", FULL, story.foot));
      if (story !== S) return;
      story.rec = { cancel() { cancelled = true; } };
      story.video = null;
      syncVideoUi();
      rec.start(1000);
      // Time starts at the first frame: its timestamp can be earlier than performance.now() here.
      let t0 = -1;
      await new Promise((ok, no) => {
        const loop = (now) => { try { step(now); } catch (e) { no(e); } };
        const step = (now) => {
          if (t0 < 0) t0 = now;
          const el_ = now - t0;
          if (cancelled || el_ >= total || story !== S) { ok(); return; }
          const i = Math.min(frames.length - 1, Math.floor(el_ / PER));
          const t = el_ - i * PER;
          ctx.clearRect(0, 0, W, H);
          if (i > 0 && t < FADE) {
            drawFrame(ctx, finals[i - 1], 1, assets.logoImg);
            drawFrame(ctx, frameAt(i, t), t / FADE, assets.logoImg);
          } else drawFrame(ctx, frameAt(i, t), 1, assets.logoImg);
          if (story === S && story.rec && story.ui) story.ui.msg.textContent = "Recording… " + Math.floor(el_ / 1000) + " of " + total / 1000 + " s. Keep this tab in front.";
          rafId = requestAnimationFrame(loop);
        };
        rafId = requestAnimationFrame(loop);
      });
      cancelAnimationFrame(rafId);
      if (!cancelled) drawFrame(ctx, finals[finals.length - 1], 1, assets.logoImg);
      finished = true;
      if (rec.state !== "inactive") rec.stop();
      await stopped;
      if (mixDest) { try { m.src.disconnect(mixDest); } catch (e) { /* already gone */ } }
      if (!cancelled && chunks.length) {
        const type = rec.mimeType || mime || "video/webm";
        const blob = new Blob(chunks, { type });
        const name = "agents-wrapped-" + data.week + (type.startsWith("video/mp4") ? ".mp4" : ".webm");
        download(blob, name);
        if (story === S) S.video = fileFor(blob, name);
        if (story) toast("Saved the video.");
      } else if (story) toast(cancelled ? "Recording cancelled." : "Could not record the video.");
    } catch (e) {
      if (rec && !finished && rec.state !== "inactive") { try { rec.stop(); } catch (e2) { /* ignore */ } }
      if (story) toast("Could not record the video.");
    } finally {
      if (rafId) cancelAnimationFrame(rafId);
      if (story === S) {
        story.rec = null;
        syncVideoUi();
      }
    }
  }

  // ---- open and close ----

  function onKey(e) {
    if (!story) return;
    const k = e.key;
    if (k === " ") {
      e.preventDefault();
      if (e.type === "keydown" && !e.repeat) next();
      return;
    }
    if (e.type !== "keydown") return;
    if (k === "Escape") {
      e.preventDefault();
      if (story.menu) closeMenu();
      else closeStory();
    } else if (k === "ArrowRight") { e.preventDefault(); next(); }
    else if (k === "ArrowLeft") { e.preventDefault(); prev(); }
    else if (k === "p" || k === "P") { e.preventDefault(); story.paused = !story.paused; syncPause(); }
    else if (k === "Tab") {
      // Keep focus inside the story.
      const f = Array.from(story.overlay.querySelectorAll("button:not([disabled])")).filter((b) => b.offsetParent !== null);
      if (!f.length) return;
      const i = f.indexOf(document.activeElement);
      e.preventDefault();
      f[(i + (e.shiftKey ? -1 : 1) + f.length) % f.length].focus();
    }
  }

  function openStory() {
    if (story || !data) return;
    const share = screenShare();
    const cards = buildCards(data, share);
    if (!cards.length) return;
    ensureFonts().then(() => {
      if (story || !data) return;
      begin(cards);
    });
  }

  function begin(cards) {
    const overlay = el("div", "wr-overlay");
    overlay.setAttribute("role", "dialog");
    overlay.setAttribute("aria-modal", "true");
    overlay.setAttribute("aria-label", "Agents Wrapped story");
    const stage = el("div", "wr-stage");
    const top = el("div", "wr-top");
    const prog = el("div", "wr-prog");
    const segs = cards.map(() => {
      const s = el("div", "wr-seg");
      s.append(el("i"));
      prog.append(s);
      return s;
    });
    const bar = el("div", "wr-bar");
    top.append(prog, bar);
    const toastEl = el("div", "wr-toast");
    toastEl.hidden = true;
    toastEl.setAttribute("role", "status");
    const file = el("input");
    file.type = "file";
    file.accept = "audio/*";
    file.hidden = true;
    stage.append(top, toastEl, file);
    overlay.append(stage);

    story = {
      overlay, stage, top, segs, toast: toastEl, file, cards, pal: palette(cards.map((c) => c.id)), idx: 0, elapsed: 0,
      paused: false, holding: false, rec: null, menu: null, cardEl: null, counts: [], ui: null, video: null, raf: 0, last: performance.now(),
      cardStart: performance.now(), w: 0, h: 0, u: 1, music: { track: "", audio: null, own: "", actx: null, src: null },
      foot: "Agents Wrapped · " + rangeLabel(data, true), returnTo: document.activeElement,
    };
    const S = story;

    S.pauseBtn = iconBtn("pause", "Pause (P)", () => { S.paused = !S.paused; syncPause(); });
    S.musicBtn = iconBtn("music", "Music", (b) => onMusicBtn(b));
    S.saveTop = iconBtn("save", "Save this card", (b) => saveMenu(b));
    const closeBtn = iconBtn("close", "Close (Esc)", () => closeStory());
    const shareTop = SHARE_PNG ? [iconBtn("share", "Share this card", () => shareCard())] : [];
    bar.append(S.musicBtn, ...shareTop, S.saveTop, S.pauseBtn, closeBtn);

    file.addEventListener("change", () => {
      const f = file.files && file.files[0];
      if (f && story === S) {
        if (S.music.own) URL.revokeObjectURL(S.music.own);
        S.music.own = URL.createObjectURL(f);
        playTrack("mine");
      }
      file.value = "";
    });

    // Taps: left third back, the rest forward. Holding pauses. Buttons and menus are left alone.
    let holdT = 0, held = false;
    stage.addEventListener("pointerdown", (e) => {
      if (e.target.closest("button, .wr-menu, input")) return;
      held = false;
      clearTimeout(holdT);
      holdT = setTimeout(() => { held = true; S.holding = true; }, 220);
    });
    const release = () => { clearTimeout(holdT); S.holding = false; };
    stage.addEventListener("pointercancel", () => { release(); held = false; });
    stage.addEventListener("pointerleave", () => { if (S.holding) release(); });
    stage.addEventListener("pointerup", (e) => {
      if (e.target.closest("button, .wr-menu, input")) return;
      const wasHeld = held;
      release();
      held = false;
      if (S.menu) { closeMenu(); return; }
      if (wasHeld) return;
      const r = stage.getBoundingClientRect();
      if (e.clientX - r.left < r.width / 3) prev();
      else next();
    });

    document.body.classList.add("wr-open");
    document.body.append(overlay);
    document.addEventListener("keydown", onKey, true);
    document.addEventListener("keyup", onKey, true);
    window.addEventListener("resize", onResize);
    sizeStage();
    showCard();
    syncPause();
    closeBtn.focus();
    S.last = performance.now();
    S.raf = requestAnimationFrame(tick);
  }

  function onResize() {
    if (!story) return;
    sizeStage();
    const keep = story.cardStart;
    showCard();
    story.cardStart = keep;
  }

  function closeStory() {
    if (!story) return;
    const S = story;
    if (S.rec) S.rec.cancel();
    cancelAnimationFrame(S.raf);
    document.removeEventListener("keydown", onKey, true);
    document.removeEventListener("keyup", onKey, true);
    window.removeEventListener("resize", onResize);
    clearTimeout(toastT);
    disposeMusic(S.music);
    S.overlay.remove();
    document.body.classList.remove("wr-open");
    story = null;
    const back = S.returnTo;
    if (back && back.focus && document.contains(back)) back.focus();
  }

  // ---- the route page ----

  async function play(id, button) {
    const my = ++seq;
    week = id;
    try {
      const d = await G.api("/api/rewind?week=" + encodeURIComponent(week));
      if (my !== seq) return;
      data = d;
      if (data.moves >= 1) openStory();
      else button.textContent = "Nothing recorded this week";
    } catch (e) {
      button.textContent = "Could not load the story, try again";
    }
  }

  function shareSettings() {
    const share = loadShare();
    const sc = el("div");
    for (const [key, label] of SHARE_LABELS) {
      const l = el("label", "wr-check");
      const cb = el("input");
      cb.type = "checkbox";
      cb.checked = share[key];
      cb.addEventListener("change", () => {
        const s = loadShare();
        s[key] = cb.checked;
        saveShare(s);
      });
      l.append(cb, el("span", "", label));
      sc.append(l);
    }
    sc.append(el("p", "note", "Saved pictures and videos always follow these. The story on screen follows them too while Presentation mode is on. Nothing is uploaded."));
    return [sc, el("p", "note", CREDITS)];
  }

  G.views.wrapped = {
    play, shareSettings,
    hide() { seq++; closeStory(); },
  };
})();

/* ---------- the page: one card per fact, one row per week of the record ---------- */
let story = null;
// Monday to Sunday, newest first. Only weeks in which an agent did something.
function weeksOfRecord() {
  const out = [], first = -((H0.getDay() + 6) % 7), month = (d) => d.toLocaleDateString("en-GB", { day: "numeric", month: "short" });
  for (let d0 = first; d0 <= LASTDAY; d0 += 7) {
    // A week with a handful of actions has no story to tell.
    if (STEPS.reduce((n, s) => n + (dayOf(s.t) >= d0 && dayOf(s.t) < d0 + 7), 0) < 20) continue;
    const a = stamp(d0 * 24), b = stamp((d0 + 6) * 24), thu = stamp((d0 + 3) * 24), jan4 = new Date(thu.getFullYear(), 0, 4);
    const nr = 1 + Math.round(((dayNumber(thu) - dayNumber(jan4)) - 3 + (jan4.getDay() + 6) % 7) / 7);
    out.push({ d0, id: thu.getFullYear() + "-W" + String(nr).padStart(2, "0"), name: a.getMonth() === b.getMonth() ? a.getDate() + " to " + month(b) : month(a) + " to " + month(b), full: d0 + 7 <= LASTDAY });
  }
  return out.reverse();
}
function weekFacts(w) {
  const inside = (d) => d >= w.d0 && d < w.d0 + 7, l = STEPS.filter((s) => inside(dayOf(s.t))), top = (rows) => rows.sort((a, b) => b[1].length - a[1].length)[0], hour = top(groupBy(l, (s) => Math.floor(s.t / 60))), pr = top(groupBy(l, (s) => s.c.p.name)), cm = top(groupBy(l.filter((s) => s.k === "shell"), (s) => s.prog)), at = stamp(+hour[0]), when = at.toLocaleDateString("en-GB", { weekday: "long" }) + " at " + hh(at), files1 = new Set(l.filter((s) => s.k === "w" && s.file).map((s) => s.file)).size;
  const reqs = PROJ.flatMap((p) => p.req).filter((r) => inside(Math.floor(r.x / 24)));
  const out = [[when + " was your busiest hour.", plural(hour[1].length, "action") + " in sixty minutes."], [`${pr[0]} got ${Math.round(pr[1].length / l.length * 100)}% of the week.`, plural(pr[1].length, "action") + " in one project."]];
  if (files1) out.push([`Your agents wrote to ${plural(files1, "file")}.`, whole(l.filter((s) => s.k === "r").length) + " times they only read one."]);
  if (cm) out.push([`${cm[0]} ran ${plural(cm[1].length, "time")}.`, "Nothing else was typed as often."]);
  if (reqs.length) out.push([money(add(reqs, (r) => r.cost)) + " at API prices.", `For ${plural(l.length, "action")} in ${plural(new Set(l.map((s) => s.c)).size, "chat")}.`]);
  return out;
}
function wrappedPage() {
  const g = pageTop("Wrapped"), view = window.Garret.views.wrapped, all = weeksOfRecord(), done = all.filter((w) => w.full), weeks = done.length ? done : all, settings = () => pane("Share settings", view.shareSettings(), { mt: true });
  if (!weeks.length) return g.append(pane("Your week", [el("p", "mu", "No week to show yet. One shows up here once your agents have done 20 actions in it.")]), settings());
  if (!story || !weeks.some((w) => w.id === story.w)) story = { w: weeks[0].id, i: 0 };
  const pick = story, week = weeks.find((w) => w.id === pick.w), F = weekFacts(week), card = el("button", "slide"), bars = el("span", "prog"); pick.i = Math.min(pick.i, F.length - 1);
  F.forEach((_, i) => bars.append(el("i", i <= pick.i ? "on" : ""))); card.append(bars, el("small", "", "Your week, " + week.name), el("strong", "", F[pick.i][0]), el("span", "sub1", F[pick.i][1]), el("span", "nx", pick.i < F.length - 1 ? "Next" : "Watch again"));
  card.onclick = () => { pick.i = (pick.i + 1) % F.length; route(); document.querySelector(".slide").focus({ preventScroll: true }); }; card.onkeydown = (e) => { const d = { ArrowRight: 1, ArrowLeft: -1 }[e.key]; if (d) { e.preventDefault(); pick.i = clamp(pick.i + d, 0, F.length - 1); route(); document.querySelector(".slide").focus({ preventScroll: true }); } };
  const left = el("div", "stack"), acts = el("div", "acts"), playB = el("button", "btn wr-play", "Play"); playB.onclick = () => view.play(pick.w, playB); acts.append(playB); left.append(card, acts);
  const low = el("div", "split mt0"); low.append(left, pane("Your weeks", limited("weeks", weeks, 12, "weeks").map((w) => { if (w instanceof Node) return w; const r = el("button", "rule"), t = el("span", "g", w.name); t.append(el("small", "", weekFacts(w)[0][0])); r.append(t); if (w.id === pick.w) r.setAttribute("aria-current", "true"); r.onclick = () => { story = { w: w.id, i: 0 }; route(); }; return r; }), { cls: "list", note: "A new one every Monday" })); g.append(low, settings());
  if (pick.play) { pick.play = false; view.play(pick.w, playB); }
}

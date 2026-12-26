"use strict";
// The 35 Agents Wrapped cards. A card is a scene in 360 x 640 units: a head (kicker, headline, small
// text), the art and the footnotes under it. The same scene is drawn as SVG nodes on the page, as an SVG
// string for the pictures and on a canvas for the video. Needs nothing from the page but a canvas to
// measure text. Names of projects come from opts.name, so the caller decides what is hidden.

(function () {
  const NS = "http://www.w3.org/2000/svg";
  const FAM = {
    serif: '"Instrument Serif", Georgia, serif',
    sans: "Geist, system-ui, sans-serif",
    mono: '"Geist Mono", ui-monospace, Consolas, monospace',
    // Geist has no arrow; the drawing's is the serif one of the system.
    arrow: 'Geist, "Times New Roman", serif',
  };
  const BLUE = ["#1D36D6", "#D6F85C"], ORANGE = ["#FF5A2C", "#160A05"], LIME = ["#D6F85C", "#10200A"], PINK = ["#FFC6E6", "#3D0A52"],
    GREEN = ["#0B4F49", "#FFE57A"], PLUM = ["#2B0D3A", "#FF9BD3"], VIOLET = ["#4C1D95", "#F5D0FE"], YELLOW = ["#FFE14D", "#141414"],
    BLACK = ["#0C0C0C", "#FFFFFF"], INK = ["#1D36D6", "#FFFFFF"], WHITE = ["#F4F4F4", "#121212"];
  const PAIRS = {
    cover: BLUE, leash: ORANGE, record: ORANGE, skyline: ORANGE, sprint: ORANGE, mix: LIME, shift: LIME, ratio: LIME,
    clock: GREEN, day: GREEN, stretch: GREEN, hour: GREEN, weekend: GREEN, late: GREEN, share: PINK, climb: PINK, many: PINK,
    comeback: PINK, team: VIOLET, parallel: VIOLET, helpers: VIOLET, receipt: YELLOW, priciest: YELLOW, change: YELLOW,
    model: YELLOW, falls: PLUM, clean: PLUM, streak: PLUM, film: WHITE, book: WHITE, tools: WHITE, sites: WHITE, biggest: WHITE,
    versus: INK, ending: BLACK,
  };
  const CUR = "currentColor";

  // ---- numbers and words ----

  const num = (n) => Math.round(Number(n) || 0).toLocaleString("en-US");
  const many = (n, one, more) => num(n) + " " + (n === 1 ? one : more || one + "s");
  const usd = (v) => "$" + (Number(v) || 0).toLocaleString("en-US", { minimumFractionDigits: 2, maximumFractionDigits: 2 });
  const pad = (n) => String(n).padStart(2, "0");
  const WORDS = ["no", "one", "two", "three", "four", "five", "six", "seven", "eight", "nine"];
  const word = (n) => WORDS[n] || num(n);
  const cap = (s) => s.charAt(0).toUpperCase() + s.slice(1);
  const clamp = (v, a, b) => Math.max(a, Math.min(b, v));
  const sum = (l) => l.reduce((n, v) => n + v, 0);
  const maxOf = (l, start) => l.reduce((m, v) => (v > m ? v : m), start || 0);
  // Python rounds halves to even, and the drawings were counted that way.
  const even = (v) => (Math.abs(v % 1) === 0.5 ? 2 * Math.round(v / 2) : Math.round(v));
  const MON = ["Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"];
  const DAYS = ["Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday", "Sunday"];
  const INITIALS = "MTWTFSS";

  // "2026-12-19T13:22:49" or a plain date, as local wall time.
  function when(s) {
    const p = String(s || "").split(/[-T:]/).map(Number);
    return new Date(p[0] || 1970, (p[1] || 1) - 1, p[2] || 1, p[3] || 0, p[4] || 0, p[5] || 0);
  }
  const weekday = (d) => (d.getDay() + 6) % 7;
  const hhmm = (d) => pad(d.getHours()) + ":" + pad(d.getMinutes());
  const dayMonth = (s) => { const d = when(s); return d.getDate() + " " + MON[d.getMonth()]; };

  // "36 minutes", "4h 36m".
  function lasted(ms) {
    const m = Math.floor(ms / 60000);
    return m >= 60 ? Math.floor(m / 60) + "h " + pad(m % 60) + "m" : many(m, "minute");
  }

  function dates(w) {
    const a = when(w.from), b = when(w.to);
    const first = a.getDate() + (a.getMonth() === b.getMonth() && a.getFullYear() === b.getFullYear() ? "" : " " + MON[a.getMonth()]) +
      (a.getFullYear() === b.getFullYear() ? "" : " " + a.getFullYear());
    return first + " to " + b.getDate() + " " + MON[b.getMonth()] + " " + b.getFullYear() + (w.partial ? ", so far" : "");
  }

  function modelName(id) {
    const parts = String(id || "").replace(/^claude-/, "").replace(/-\d{8}$/, "").split("-");
    if (parts.length < 2 || !/^[a-z]+$/.test(parts[0]) || !parts.slice(1).every((p) => /^\d+$/.test(p))) return String(id || "");
    return cap(parts[0]) + " " + parts.slice(1).join(".");
  }

  const perQuestion = (w) => (w.usage && w.prompts > 0 ? w.usage.cost_usd / w.prompts : 0);
  // "About a dollar a question.", cut where the receipt breaks its headline.
  function price(q) {
    if (q >= 0.75 && q <= 1.25) return ["About a dollar", "a question."];
    if (q < 0.75) return [many(Math.round(q * 100), "cent"), "a question."];
    return [usd(q), "a question."];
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
    if (!(v.prompts[0] > 0 && v.prompts[1] > 0 && v.moves[0] > 0 && v.moves[1] > 0)) return [];
    const each = [0, 1].map((i) => v.moves[i] / v.prompts[i]), n = each.map((x) => num(Math.max(1, x))), q = each[0] / each[1], asked = v.prompts[0] / v.prompts[1];
    if (q >= 1.15 && n[0] !== n[1]) return ["Each prompt went further:", n[0] + " moves, up from " + n[1] + "."];
    if (q <= 0.85 && n[0] !== n[1]) return ["Each prompt took less:", n[0] + " moves, down from " + n[1] + "."];
    const still = "still got about " + n[0] + " " + (n[0] === "1" ? "move" : "moves") + ".";
    return [(asked >= 1.15 ? "You asked for more, and" : asked <= 0.85 ? "You asked for less, but" : "You asked about as often, and") + " each prompt", still];
  }

  // Python's random.Random(seed), so what was drawn with it lands in the same places.
  function pyRandom(seed) {
    const mt = new Uint32Array(624);
    let i = 624, j = 0;
    mt[0] = 19650218;
    for (let k = 1; k < 624; k++) mt[k] = Math.imul(1812433253, mt[k - 1] ^ (mt[k - 1] >>> 30)) + k;
    let p = 1;
    for (let k = 0; k < 624; k++) {
      mt[p] = (mt[p] ^ Math.imul(mt[p - 1] ^ (mt[p - 1] >>> 30), 1664525)) + seed + j;
      j = 0;
      if (++p >= 624) { mt[0] = mt[623]; p = 1; }
    }
    for (let k = 0; k < 623; k++) {
      mt[p] = (mt[p] ^ Math.imul(mt[p - 1] ^ (mt[p - 1] >>> 30), 1566083941)) - p;
      if (++p >= 624) { mt[0] = mt[623]; p = 1; }
    }
    mt[0] = 0x80000000;
    function next() {
      if (i >= 624) {
        for (let k = 0; k < 624; k++) {
          const y = (mt[k] & 0x80000000) | (mt[(k + 1) % 624] & 0x7fffffff);
          mt[k] = mt[(k + 397) % 624] ^ (y >>> 1) ^ (y & 1 ? 0x9908b0df : 0);
        }
        i = 0;
      }
      let y = mt[i++];
      y ^= y >>> 11;
      y ^= (y << 7) & 0x9d2c5680;
      y ^= (y << 15) & 0xefc60000;
      return (y ^ (y >>> 18)) >>> 0;
    }
    const random = () => ((next() >>> 5) * 67108864 + (next() >>> 6)) / 9007199254740992;
    const below = (n) => {
      const bits = 32 - Math.clz32(n);
      let r = next() >>> (32 - bits);
      while (r >= n) r = next() >>> (32 - bits);
      return r;
    };
    return {
      uniform: (a, b) => a + (b - a) * random(),
      choice: (l) => l[below(l.length)],
      shuffle: (l) => { for (let k = l.length - 1; k > 0; k--) { const r = below(k + 1); [l[k], l[r]] = [l[r], l[k]]; } return l; },
    };
  }

  // ---- shapes ----

  const T = (x, y, s, size, o) => Object.assign({ k: "text", x, y, s: String(s).replace(/\s+/g, " "), size, f: "sans", w: 400 }, o);
  const R = (x, y, w, h, r, o) => Object.assign({ k: "rect", x, y, w: Math.max(0, w), h: Math.max(0, h), r: r == null ? 1 : r }, o);
  const C = (x, y, r, o) => Object.assign({ k: "circle", x, y, r }, o);
  const E = (x, y, rx, ry, o) => Object.assign({ k: "ellipse", x, y, rx, ry }, o);
  const P = (d, o) => Object.assign({ k: "path", d }, o);
  const G = (items, o) => Object.assign({ k: "g", items }, o);
  const line = (d, sw, o) => P(d, Object.assign({ fill: "none", stroke: CUR, sw }, o));
  const at = (v) => +v.toFixed(2);
  // A footnote under the art.
  const foot = (y, s, o) => T(36, y, s, 11.5, Object.assign({ o: 0.85 }, o));

  const mctx = document.createElement("canvas").getContext("2d");
  function width(s, size, o) {
    mctx.font = ((o && o.w) || 400) + " " + size + "px " + FAM[(o && o.f) || "sans"];
    return mctx.measureText(s).width + ((o && o.ls) || 0) * s.length;
  }

  // A name cut with an ellipsis before it touches anything.
  function cut(s, max, size, o) {
    let t = String(s);
    if (width(t, size, o) <= max) return t;
    const l = Array.from(t);
    while (l.length > 1 && width(l.join("") + "…", size, o) > max) l.pop();
    return l.join("").trimEnd() + "…";
  }

  // A name as one text: smaller when that makes it fit, cut when even that is not enough.
  function nameText(x, y, s, max, size, o) {
    const fit = Math.max(11.5, Math.min(size, (size * max) / (width(s, size, o) || 1)));
    return T(x, y, cut(s, max + 0.1, fit, o), fit, o);
  }

  function wrap(s, max, size, o) {
    const out = [];
    let cur = "";
    for (const w of String(s).split(/\s+/).filter(Boolean)) {
      const t = cur ? cur + " " + w : w;
      if (cur && width(t, size, o) > max) { out.push(cur); cur = w; } else cur = t;
    }
    if (cur) out.push(cur);
    return out;
  }

  // The lines as the drawing broke them when they all fit, else wrapped by measure.
  const lines = (hand, size, o) => (hand.every((l) => width(l, size, o) <= 288.5) ? hand : wrap(hand.join(" "), 288, size, o));

  // ---- shared drawings ----

  const COL = { c: "#D6F85C", r: "#FFC6E6", w: "#FF5A2C", b: "#7FD4FF", t: "#A98BFF", o: "#9AA0B8" };
  const failed = (letter) => letter !== letter.toLowerCase();

  // One mark for each move, row by row. The strip keeps the shape of its cells from 100 to 10,000 moves.
  function strip(marks, y, h, dim) {
    const n = marks.length, cols = Math.max(16, Math.round(Math.sqrt(n * 0.65))), rows = Math.ceil(n / cols) || 1;
    const cw = 288 / cols, ch = Math.min(h / rows, cw / 1.35), gx = Math.min(1.3, cw * 0.131), gy = Math.min(1.5, ch * 0.212);
    const top = y + (h - rows * ch) / 2;
    const items = [];
    for (let i = 0; i < n; i++) {
      items.push(R(36 + (i % cols) * cw, top + Math.floor(i / cols) * ch, cw - gx, ch - gy, Math.min(1, ch / 6),
        { fill: COL[marks[i].toLowerCase()], o: dim && !dim.has(i) ? 0.3 : null }));
    }
    return { items, cols, ch, top };
  }

  function key(y) {
    const out = [];
    let x = 36;
    for (const [k, l, w] of [["c", "Commands", 66], ["r", "Reads", 46], ["w", "Writes", 47], ["b", "Web", 36], ["t", "Tools", 42], ["o", "Other", 40]]) {
      out.push(R(x, y - 8, 8, 8, 1.5, { fill: COL[k] }), T(x + 11, y, l, 10, { o: 0.9 }));
      x += w;
    }
    return out;
  }

  const pawn = (x, y, s, o) => G([C(0, -15, 7), P("M-10 12c0 -13 4 -17 10 -17s10 4 10 17z")], Object.assign({ tx: x, ty: y, s }, o));
  const outlined = (sw, o) => ({ fill: "none", stroke: CUR, sw, o });

  const KINDS = { c: "commands", r: "reading", w: "writing", b: "web", t: "connected tools", o: "other" };
  const KIND_LABELS = { c: "Commands", r: "Reading", w: "Writing", b: "Web", t: "Connected tools", o: "Other" };
  function mixOf(w) {
    const m = { c: 0, r: 0, w: 0, b: 0, t: 0, o: 0 };
    for (const l of w.facts.marks) m[l.toLowerCase()]++;
    const n = w.facts.marks.length || 1, pct = {};
    for (const k in m) pct[k] = (m[k] * 100) / n;
    return { count: m, pct };
  }

  // ---- the cards ----
  // Each one returns the head, the art and the footnotes, with where the drawing put them:
  //   title: the headline, broken as drawn. drawn: how many lines it had in the drawing.
  //   small: blocks of small text at their drawn height. end: the last small baseline in the drawing.
  //   top, bottom: the room the art takes, so it can move down when the head grows.

  const sub = (y, ...l) => ({ y, lines: l.filter(Boolean), o: 0.95 });
  const CARDS = {};

  CARDS.cover = (a, b) => {
    const s = strip(a.facts.marks, 196, 318);
    const arrow = b && b.moves <= a.moves;
    const second = !b ? "" : arrow ? "Arrow: the week before ended here, at " + num(b.moves) + "." : "The week before had " + num(b.moves) + ".";
    const art = s.items;
    if (arrow) art.push(P("M328 " + at(s.top + (b.moves / s.cols) * s.ch) + "l9 -5.5v11z"));
    return {
      kicker: "BY GARRET", title: ["Agents Wrapped"], drawn: 1, end: 166, top: 196, bottom: 530,
      small: [sub(146, "Your week, one mark for each of " + (a.moves === 1 ? "1 move." : num(a.moves) + " moves."), second)],
      art, note: key(544),
    };
  };

  CARDS.leash = (a, b) => {
    const top = a.facts.leash, n = top.length;
    let per = 15;
    if (Math.ceil(n / per) > 20) per = Math.round(Math.sqrt(n));
    const rows = Math.ceil(n / per) || 1, gy = 250 / Math.max(1, rows - 1), gx = 248 / (per - 1);
    const k = Math.min(1, (Math.min(gx, gy) * 0.42) / 4.6);
    const pts = [];
    for (let i = 0; i < n; i++) {
      const r = Math.floor(i / per), q = r % 2 ? per - 1 - (i % per) : i % per;
      pts.push([70 + q * gx, 300 + r * gy]);
    }
    const art = [line("M44 300 " + pts.map(([x, y]) => "L" + at(x) + " " + at(y)).join(" "), 1.6, { o: 0.55 }), C(44, 300, 13)];
    pts.forEach(([x, y], i) => {
      if (failed(a.facts.marks[top[i]] || "c")) {
        art.push(line("M" + at(x - 4.4 * k) + " " + at(y - 4.4 * k) + "l" + at(8.8 * k) + " " + at(8.8 * k) + "m0 " + at(-8.8 * k) + "l" + at(-8.8 * k) + " " + at(8.8 * k), 2.6 * k, { stroke: "#FFF3EC" }));
      } else art.push(C(x, y, 4.6 * k));
    });
    return {
      kicker: "THE LONGEST LEASH", title: ["You said one", "thing. It made", many(n, "move") + "."], drawn: 3, end: b ? 256 : 236, top: 284, bottom: 566,
      small: [sub(236, lasted(a.facts.leash_minutes * 60000) + " of work from one message.", b && "The longest the week before: " + num(b.facts.leash.length) + ".")],
      art, note: [foot(584, "● a move × one that failed")],
    };
  };

  CARDS.mix = (a, b) => {
    const m = mixOf(a), l = b && mixOf(b);
    const order = Object.keys(m.pct).sort((x, y) => m.count[y] - m.count[x]);
    const first = order.find((k) => k !== "o") || "c";
    const second = order.find((k) => k !== "o" && k !== first) || "t";
    const X = 36, Y = 216, W = 288, H = 340;
    const h = clamp((H * m.pct[first]) / 100, 90, 240);
    const was = l ? (H * l.pct[first]) / 100 : 0;
    // A bigger week before needs the box pushed down, so the dashed outline has room above it.
    const down = l && was > h ? Math.min(was - h, 240 - h) : 0;
    const boxY = Y + down;
    const art = [R(X, boxY, W, h - 3, 3)];
    if (l && l.pct[first] > 0) {
      const dash = { sw: 1.4, dash: "4 4", fill: "none", stroke: "#D6F85C" };
      if (down > 0) {
        const hi = Math.max(Y, boxY + h - 3 - was), x0 = X + 7, x1 = X + W - 7;
        art.push(P("M" + x0 + " " + at(boxY) + "V" + at(hi) + "H" + x1 + "V" + at(boxY), Object.assign({}, dash, { stroke: CUR })));
        art.push(P("M" + x0 + " " + at(boxY) + "V" + at(boxY + h - 10) + "H" + x1 + "V" + at(boxY), dash));
      } else {
        art.push(R(X + 7, boxY + h - 3 - was, W - 14, Math.max(1, was - 7), 2, dash));
      }
    }
    const dashed = boxY + h - 3 - was, crossed = l && dashed > boxY + 4 && dashed < boxY + 44;
    art.push(T(50, (crossed ? dashed : boxY) + 38, Math.round(m.pct[first]) + "%", 34, { f: "serif", fill: "#D6F85C" }),
      T(50, boxY + h - 22, KIND_LABELS[first], 14, { fill: "#D6F85C", w: 600 }));
    if (l) {
      const says = "dashed: " + Math.round(l.pct[first]) + "% the week before";
      // Beside a long name it goes to the top right, level with the big number.
      const beside = 58 + width(KIND_LABELS[first], 14, { w: 600 }) <= 310 - width(says, 11.5);
      art.push(T(310, beside ? boxY + h - 22 : boxY + 30, says, 11.5, { fill: "#D6F85C", a: "end" }));
    }
    const y2 = boxY + h, h2 = Y + H - y2, rest = 100 - m.pct[first];
    if (rest > 0 && h2 > 20) {
      const wt = clamp((W * m.pct[second]) / rest, 130, 198);
      art.push(R(X, y2, wt - 3, h2, 3, { fill: "#10200A", o: 0.78 }),
        T(50, y2 + 34, Math.round(m.pct[second]) + "%", 28, { f: "serif", fill: "#D6F85C" }),
        T(50, y2 + h2 - 30, KIND_LABELS[second], 13, { fill: "#D6F85C", w: 600 }));
      if (l) art.push(T(50, y2 + h2 - 14, Math.round(l.pct[second]) + "% the week before", 11.5, { fill: "#D6F85C" }));
      const x = X + wt, wr = W - wt, left = order.filter((k) => k !== first && k !== second), total = sum(left.map((k) => m.pct[k]));
      let y = y2;
      for (const k of left) {
        if (!(total > 0)) break;
        const hh = (h2 * m.pct[k]) / total;
        art.push(R(x, y, wr, Math.max(0, hh - 2.5), 3, { o: 0.18 }));
        if (hh >= 13) {
          art.push(T(x + 8, y + hh / 2 + 3, KIND_LABELS[k], 11, { w: 600 }), T(x + wr - 7, y + hh / 2 + 3, Math.round(m.pct[k]) + "%", 11, { a: "end" }));
        }
        y += hh;
      }
    }
    return {
      kicker: "WHAT IT DID", title: ["Mostly", KINDS[first] + "."], drawn: 2, end: 188, top: 216, bottom: 566,
      small: [sub(188, num(m.count[first]) + " of its " + many(a.moves, "move") + ".")], art, note: [],
    };
  };

  CARDS.clock = (a, b) => {
    const cx = 180, cy = 380, r0 = 58, art = [];
    const mine = maxOf(a.hours, 1), theirs = b ? maxOf(b.hours, 1) : 1;
    for (let h = 0; h < 24; h++) {
      const t = (h / 24) * 2 * Math.PI - Math.PI / 2, hw = 0.105;
      const wedge = (val, o) => {
        if (val <= 0) return;
        const r1 = r0 + Math.max(2, val), pt = (r, d) => at(cx + r * Math.cos(t + d)) + " " + at(cy + r * Math.sin(t + d));
        art.push(P("M" + pt(r0, -hw) + "L" + pt(r1, -hw) + "A" + at(r1) + " " + at(r1) + " 0 0 1 " + pt(r1, hw) + "L" + pt(r0, hw) + "A" + r0 + " " + r0 + " 0 0 0 " + pt(r0, -hw), o));
      };
      if (b) wedge((b.hours[h] / theirs) * 96, outlined(1, 0.55));
      wedge((a.hours[h] / mine) * 96);
    }
    for (const h of [0, 6, 12, 18]) {
      const t = (h / 24) * 2 * Math.PI - Math.PI / 2;
      art.push(T(cx + 42 * Math.cos(t), cy + 42 * Math.sin(t) + 4, pad(h), 11.5, { f: "mono", a: "middle", o: 0.85 }));
    }
    const up = b && a.night_pct > b.night_pct, same = b && a.night_pct === b.night_pct;
    const note = [T(36, 578, "Busiest hour: " + pad(a.busiest_hour) + ":00", 13)];
    if (b) note.push(T(324, 578, "Outline: the week before", 11.5, { o: 0.85, a: "end" }));
    return {
      kicker: "THE CLOCK", title: [!b || same ? "Your late nights." : (up ? "More" : "Fewer") + " late nights."], drawn: 1, end: 166, top: 226, bottom: 560,
      small: [sub(146, "After 22:00: " + a.night_pct + "% of its moves" + (b ? "," : "."),
        b && (same ? "the same as the week before." : (up ? "up" : "down") + " from " + b.night_pct + "% the week before."))],
      art, note,
    };
  };

  CARDS.climb = (a, b, o) => {
    const now = a.projects.slice(0, 5), old = b ? b.projects.slice(0, 3) : [];
    const y = (i) => 276 + i * 62;
    const same = (p, q) => p.folder === q.folder && !!p.chat === !!q.chat;
    const top = Math.max(1, now[0] ? now[0].moves : 0, old[0] ? old[0].moves : 0);
    const sw = (v) => Math.max(3, (v / top) * 30);
    const art = [T(324, 240, "This week", 11.5, { o: 0.8, a: "end" })];
    if (b) art.unshift(T(36, 240, "The week before", 11.5, { o: 0.8 }));
    const linked = new Set();
    old.forEach((p, i) => {
      const j = now.findIndex((q) => same(p, q)), on = j >= 0;
      if (on) linked.add(j);
      art.push(G([nameText(36, y(i) - 2, o.name(p, i, true), 86, 14, { w: 600 }), T(36, y(i) + 15, p.moves, 12, { f: "mono" })], { o: on ? null : 0.45 }));
      if (on) {
        // The band starts as thick as last week's moves and ends as thick as this week's.
        const h0 = sw(p.moves) / 2, h1 = sw(now[j].moves) / 2;
        art.push(P("M128 " + at(y(i) - h0) + "C165 " + at(y(i) - h0) + " 165 " + at(y(j) - h1) + " 202 " + at(y(j) - h1) + "V" + at(y(j) + h1) +
          "C165 " + at(y(j) + h1) + " 165 " + at(y(i) + h0) + " 128 " + at(y(i) + h0) + "Z", { o: 0.75 }));
      } else art.push(line("M128 " + y(i) + "H142", sw(p.moves), { o: 0.3 }));
      if (!i && !a.projects.some((q) => same(p, q) && q.moves > 0)) art.push(T(149, y(i) + 4, "gone", 11, { o: 0.6 }));
    });
    let fresh = false;
    now.forEach((p, i) => {
      const dot = b && !(p.last_moves > 0), size = i ? 14 : 17;
      art.push(R(202, y(i) - sw(p.moves) / 2, 24, sw(p.moves), 2),
        nameText(324, y(i) - 2, o.name(p, i), dot ? 78 : 90, size, { w: 600, a: "end" }),
        T(324, y(i) + 15, p.moves, 12, { f: "mono", a: "end" }));
      if (dot && !linked.has(i)) { art.push(C(238, y(i) - 6, 3.5, { fill: "#FF5A2C" })); fresh = true; }
    });
    let line2 = "";
    const past = old[0];
    if (past) {
      const still = a.projects.find((q) => same(past, q));
      line2 = !still || !still.moves ? "The old favourite got no moves at all." : "It was " + cut(o.name(past, 0, true), 170, 14) + " the week before.";
    }
    return {
      kicker: "PROJECTS", title: ["A new", "number one."], drawn: 2, end: 188, top: 228, bottom: 562,
      small: [sub(188, line2)], art,
      note: fresh ? [C(40, 578, 3.5, { fill: "#FF5A2C" }), foot(582, "not there the week before", { x: 50 })] : [],
    };
  };

  // Singular and plural of what the usual helpers do; any other type keeps its own name.
  const CREW = { implementer: ["builder"], "web-fetch": ["web reader"], Explore: ["explorer"], Plan: ["planner"], "general-purpose": ["all-rounder"] };
  const crewName = (type, n) => {
    const known = CREW[type];
    return known ? (n === 1 ? known[0] : known[0] + "s") : type;
  };

  CARDS.team = (a, b) => {
    const t = a.subagents || { runs: 0, types: [] };
    const types = (t.types || []).slice(0, 3), rest = t.runs - sum(types.map((x) => x.runs));
    const n = b ? (b.subagents && b.subagents.runs) || 0 : 0;
    // Figures get smaller until every block fits above the footer.
    let k = 1, art, end;
    for (;;) {
      art = [];
      const cols = Math.max(7, Math.floor(7 / k + 0.001)), dx = k === 1 ? 44 : 288 / cols, dy = 42 * k;
      let y = 272;
      for (const ty of types) {
        const label = many(ty.runs, crewName(ty.type, 1), crewName(ty.type, 2));
        art.push(T(36, y - 32, cut(label, 200, 15, { w: 600 }), 15, { w: 600 }), T(324, y - 32, cut(modelName(ty.model), 80, 12), 12, { o: 0.8, a: "end" }));
        for (let i = 0; i < ty.runs; i++) art.push(pawn(36 + 12 * k + (i % cols) * dx, y - 16 * (1 - k) + Math.floor(i / cols) * dy, 1.15 * k));
        y += (Math.floor((ty.runs - 1) / cols) + 1) * dy + 52 - 6 * (1 - k);
      }
      if (rest > 0) { art.push(T(36, y - 30, "and " + num(rest) + " more", 13, { o: 0.85 })); y += 24; }
      end = y;
      if (b) {
        const per = Math.floor((8 * 1) / k + 0.001), rows = Math.ceil(n / per) || 0;
        art.push(T(36, y - 28, "The week before: " + (n ? num(n) : "none") + ".", 13, { o: 0.85 }));
        for (let i = 0; i < n; i++) art.push(pawn(36 + 10 * k + (i % per) * 36 * k, y + 2 - 14 * (1 - k) + Math.floor(i / per) * 34 * k, 0.9 * k, outlined(1.6, 0.7)));
        end = n ? y + 2 + (rows - 1) * 34 * k + 12 * k : y - 28;
      }
      if (end <= 590 || k < 0.2) break;
      k = Math.round((k - 0.04) * 100) / 100;
    }
    let second = "";
    if (b) {
      const r = n ? t.runs / n : 0, times = Math.round(r);
      second = n && times >= 2 && times <= 9 && Math.abs(r - times) / times <= 0.08 ? TIMES[times] + " the week before." : "The week before: " + (n ? num(n) : "none") + ".";
    }
    return {
      kicker: "THE CREW", title: ["You hired", many(t.runs, "helper") + "."], drawn: 2, end: 188, top: 228, bottom: 590,
      small: [sub(188, second)], art, note: [],
    };
  };

  CARDS.receipt = (a, b) => {
    const u = a.usage || { cost_usd: 0, models: [] };
    const art = [P("M60 214H300V500" + Array.from({ length: 21 }, (v, i) => "L" + (300 - i * 12) + " " + (i % 2 ? 496 : 504)).join("") + "V214Z", { fill: "#FFFDF2" })];
    let y = 246;
    const row = (l, r, w, o) => {
      const font = { f: "mono", w: w || 400, o: o || null };
      art.push(T(78, y, cut(l, 204 - width(r, 13, font) - 8, 13, font), 13, font), T(282, y, r, 13, Object.assign({ a: "end" }, font)));
      y += 24;
    };
    const rule = () => { art.push(line("M78 " + (y - 11) + "H282", 1, { dash: "3 3" })); y += 11; };
    row("Questions", num(a.prompts));
    row("Moves", num(a.moves));
    rule();
    for (const m of (u.models || []).slice(0, 3)) row(modelName(m.model), usd(m.cost_usd));
    rule();
    row("Total", usd(u.cost_usd), 700);
    if (b && b.usage) row("Week before", usd(b.usage.cost_usd), 400, 0.65);
    rule();
    row("Priciest one", usd(a.facts.question_costs[0]));
    const q = perQuestion(a), then = b ? perQuestion(b) : 0;
    const second = !then ? "" : Math.abs(q / then - 1) <= 0.05 ? "The same price as the week before." : "It was " + usd(then) + " the week before.";
    return {
      kicker: "THE RECEIPT", title: price(q), drawn: 2, end: 188, top: 214, bottom: 560,
      small: [sub(188, second)], art, note: [foot(580, "At API prices, not what you paid.")],
    };
  };

  CARDS.falls = (a, b) => {
    const rec = a.facts.recovered, F = rec.length, U = rec.split("1").length - 1;
    let k = 1, cols = 8;
    while (Math.ceil(F / cols) * 50 * k > 290 && k > 0.1) {
      k -= 0.02;
      cols = Math.floor(288 / (36 * k));
    }
    const art = [];
    for (let i = 0; i < F; i++) {
      const x = 0, y = 0, up = rec[i] === "1";
      const shape = [line("M" + x + " " + y + "h3q6 0 7 12q1 12 6 12" + (up ? "t6 -12q1 -12 7 -12h2" : ""), 2.4, { cap: "round", o: up ? null : 0.45 })];
      if (!up) shape.push(C(x + 16, y + 24, 3.6, { o: 0.6 }));
      art.push(G(shape, { tx: 36 + (i % cols) * 36 * k, ty: 310 + Math.floor(i / cols) * 50 * k, s: k }));
    }
    const rate = (w) => (100 * w.facts.recovered.length) / Math.max(1, w.moves);
    const whole = (w) => (rate(w) > 0 && rate(w) < 0.5 ? rate(w).toFixed(1) : String(Math.round(rate(w))));
    let mine = whole(a), then = "";
    if (b) {
      then = whole(b);
      if (mine === then && Math.abs(rate(a) - rate(b)) >= 0.1) { mine = rate(a).toFixed(1); then = rate(b).toFixed(1); }
    }
    return {
      kicker: "THE STUMBLES", title: ["Fell " + many(F, "time") + ".", "Got up " + num(U) + "."], drawn: 2, end: 270, top: 308, bottom: 600,
      small: [sub(194, "Got up: the same kind of step worked", "within the next five."),
        { y: 250, o: 0.8, lines: [mine + (mine === "1" ? " slip" : " slips") + " in every 100 moves.", b ? "The week before: " + then + "." : ""].filter(Boolean) }],
      art, note: [],
    };
  };

  CARDS.versus = (a, b) => {
    const cost = (w) => (w.usage ? w.usage.cost_usd : 0);
    const v = a.vs_last_week || {
      prompts: [a.prompts, b ? b.prompts : 0], moves: [a.moves, b ? b.moves : 0], active_ms: [a.active_ms, b ? b.active_ms : 0],
      cost_usd: cost(a) && b && cost(b) ? [cost(a), cost(b)] : null,
    };
    const mine = a.days.map((d) => d.moves), then = b ? b.days.map((d) => d.moves) : [];
    const mx = Math.max(1, maxOf(mine), maxOf(then));
    const art = [];
    for (let i = 0; i < 7; i++) {
      const x = 36 + i * 42, h1 = Math.max(((mine[i] || 0) / mx) * 170, 2);
      if (b) {
        const h0 = Math.max(((then[i] || 0) / mx) * 170, 2);
        art.push(R(x, 400 - h0, 36, h0, 2, { o: 0.35 }));
      }
      art.push(R(x + 9, 400 - h1, 18, h1, 2), T(x + 18, 418, INITIALS[i], 11.5, { f: "mono", a: "middle", o: 0.85 }));
    }
    art.push(R(36, 433, 8, 8), T(49, 441, "This week", 11.5));
    if (b) art.push(R(120, 433, 8, 8, 1, { o: 0.35 }), T(133, 441, "The week before", 11.5, { o: 0.85 }));
    const rows = [["Prompts", v.prompts, num], ["Moves", v.moves, num], ["Time", v.active_ms, lasted]];
    if (v.cost_usd) rows.push(["Cost", v.cost_usd, (n) => "US" + usd(n)]);
    rows.forEach(([l, p, fmt], i) => art.push(T(36, 476 + i * 27, l, 14.5), T(324, 476 + i * 27, b ? fmt(p[1]) + " → " + fmt(p[0]) : fmt(p[0]), 14.5, { f: "arrow", a: "end" })));
    const head = b ? weekHeadline(v) : "This week.";
    const tail = / (the (hours|work|bill)\.)$/.exec(head);
    return {
      kicker: "VS LAST WEEK", title: tail ? [head.slice(0, tail.index), tail[1]] : wrap(head, 288, 46, { f: "serif" }), drawn: 2, end: 208, top: 228, bottom: 590,
      small: [sub(188, ...(b ? weekReason(v) : []))], art, note: [],
    };
  };

  CARDS.ending = (a, b) => {
    const top = a.facts.leash, boxed = top.length >= 40;
    const s = strip(a.facts.marks, 232, 290, boxed ? new Set(top) : null);
    const art = s.items;
    if (boxed) {
      const r0 = Math.floor(top[0] / s.cols), r1 = Math.floor(top[top.length - 1] / s.cols);
      art.push(R(33, s.top + r0 * s.ch - 3, 294, (r1 - r0 + 1) * s.ch + 4, 4, { fill: "none", stroke: "#fff", sw: 1.4 }));
    }
    const p = a.personality || { name: "Your week", again: false };
    let first = many(a.moves, "move") + ".";
    if (b) first = many(a.moves, "move") + ", " + (a.moves > b.moves ? "up from " + num(b.moves) : a.moves < b.moves ? "down from " + num(b.moves) : "the same as the week before") + ".";
    const q = perQuestion(a);
    return {
      kicker: "YOUR WEEK", title: [(p.again ? "Still " : "") + p.name], drawn: 1, end: boxed ? 186 : 166, top: 232, bottom: 530,
      small: [sub(146, first, lasted(a.active_ms) + " of work." + (q ? " " + price(q).join(" ") : ""),
        boxed && "In the box: " + num(top.length) + " moves from one message.")],
      art, note: key(552),
    };
  };

  // ---- other tellings ----

  CARDS.record = (a) => {
    const all = a.earlier.slice(-4).map((w) => ({ n: w.leash, from: w.from })).concat({ n: a.facts.leash.length, me: true });
    let k = 1, per = 47;
    const height = () => sum(all.map((w) => Math.ceil(w.n / per) * 6.4 * k + 29));
    while (height() > 316 && k > 0.1) {
      k -= 0.01;
      per = Math.floor(288 / (6.13 * k));
    }
    const art = [];
    let y = 300;
    for (const w of all) {
      const me = !!w.me, rows = Math.ceil(w.n / per);
      art.push(T(36, y - 9, me ? "This week" : "Week of " + dayMonth(w.from), 11.5, { w: me ? 600 : 400, o: me ? null : 0.75 }),
        T(324, y - 9, num(w.n), me ? 17 : 13, { f: "mono", w: me ? 700 : 400, a: "end" }));
      const dots = [];
      for (let i = 0; i < w.n; i++) dots.push(C(39 + (i % per) * 6.13 * k, y + Math.floor(i / per) * 6.4 * k, 2.5 * k));
      art.push(G(dots, { o: me ? null : 0.5 }));
      y += rows * 6.4 * k + 29;
    }
    const before = maxOf(a.earlier.map((w) => w.leash));
    return {
      kicker: "THE LONGEST LEASH", title: ["Your longest", "run yet."], drawn: 2, end: 210, top: 279, bottom: 592,
      small: [sub(190, many(a.facts.leash.length, "move") + " from one message.", before && "The old record was " + num(before) + ".")], art, note: [],
    };
  };

  CARDS.skyline = (a, b) => {
    const r = a.facts.runs, mx = Math.max(1, maxOf(r)), w = 288 / Math.max(1, r.length), best = r.indexOf(mx);
    const art = r.map((n, i) => {
      const h = Math.max(2, (n / mx) * 300);
      const top = i === best || n === mx;
      return R(36 + i * w, 556 - h, Math.max(w - Math.min(2.4, w * 0.34), top ? 2 : 0), h, 1.5, { o: top ? null : 0.55 });
    });
    return {
      kicker: "EVERY MESSAGE", title: ["Most asks were", "small. One wasn't."], drawn: 2, end: 210, top: 256, bottom: 560,
      small: [sub(190, "Half took " + many(a.facts.median, "move") + " or fewer. One took " + num(mx) + ".", b && "The week before, the biggest took " + num(b.facts.leash.length) + ".")],
      art, note: [foot(580, many(a.prompts, "message") + ", in order")],
    };
  };

  CARDS.shift = (a, b) => {
    const m = mixOf(a), l = b ? mixOf(b) : m;
    const real = ["c", "r", "w", "b", "t"];
    const diff = (k) => m.pct[k] - l.pct[k];
    const up = real.reduce((x, k) => (diff(k) > diff(x) ? k : x), "c");
    const down = real.reduce((x, k) => (diff(k) < diff(x) && k !== up ? k : x), up === "c" ? "r" : "c");
    // The third line is the biggest of the kinds that changed least.
    const rest = ["c", "t", "r", "w", "b"].filter((k) => k !== up && k !== down);
    const third = rest.reduce((x, k) => (m.pct[k] + l.pct[k] > m.pct[x] + l.pct[x] ? k : x), rest[0]);
    const all = [up, third, down];
    const scale = Math.min(5.3, 266 / Math.max(1, ...all.map((k) => Math.max(m.pct[k], l.pct[k]))));
    const y = (v) => 556 - v * scale;
    const art = [T(324, 262, "This week", 11.5, { o: 0.8, a: "end" })];
    if (b) art.unshift(T(36, 262, "The week before", 11.5, { o: 0.8 }));
    // Labels that would land on each other move apart.
    const apart = (ys, gap) => {
      const order = ys.map((v, i) => i).sort((i, j) => ys[i] - ys[j]), out = ys.slice();
      for (let i = 1; i < order.length; i++) out[order[i]] = Math.max(out[order[i]], out[order[i - 1]] + gap);
      return out;
    };
    const left = apart(all.map((k) => y(l.pct[k]) + 5), 15), right = apart(all.map((k) => y(m.pct[k]) + 5), 15);
    const names = apart(all.map((k) => y(l.pct[k]) - (m.pct[k] > l.pct[k] ? -22 : 10)), 14);
    all.forEach((k, i) => {
      const thick = k !== third, s = thick ? 5 : 2, yp = y(l.pct[k]), yq = y(m.pct[k]);
      art.push(line("M84 " + at(b ? yp : yq) + "L276 " + at(yq), s, { o: thick ? null : 0.45 }));
      if (b) art.push(C(84, yp, s + 1.5), T(74, left[i], Math.round(l.pct[k]) + "%", 14, { f: "mono", a: "end" }));
      art.push(C(276, yq, s + 1.5), T(286, right[i], Math.round(m.pct[k]) + "%", 14, { f: "mono" }), T(96, names[i], KIND_LABELS[k], 12.5, { w: 600 }));
    });
    const title = "More " + KINDS[up] + ", " + (down === "c" || down === "t" ? "fewer " : "less ") + KINDS[down] + ".";
    return {
      kicker: "WHAT CHANGED", title: up === "t" && down === "r" ? ["More connected", "tools, less", "reading."] : wrap(title, 288, 46, { f: "serif" }),
      drawn: 3, end: 236, top: 250, bottom: 590, small: [sub(236, "Share of its moves.")], art, note: [],
    };
  };

  CARDS.day = (a) => {
    const d = a.days.map((x) => x.moves), top = maxOf(d), i = d.indexOf(top), total = sum(d), c = 288 / 7;
    const per = Math.max(4, Math.ceil(top / 275));
    const art = [];
    d.forEach((n, j) => {
      const squares = even(n / per), x = 36 + j * c;
      for (let q = 0; q < squares; q++) art.push(R(x + (q % 5) * 7.2, 548 - Math.floor(q / 5) * 5.9, 5.9, 4.7, 1, { o: j === i ? null : 0.55 }));
      if (!squares) art.push(R(x, 550.5, 35, 1.6, 1, { o: 0.5 }));
      art.push(T(x + 17, 572, INITIALS[j], 12, { f: "mono", a: "middle", o: j === i ? null : 0.7 }));
      if (n) art.push(T(x + 17, squares ? 548 - Math.floor((squares - 1) / 5) * 5.9 - 8 : 540, num(n), 11.5, { f: "mono", a: "middle" }));
    });
    // True only when two more days follow the big one and the week is empty after them.
    const two = i + 3 <= 6 && d[i + 1] > 0 && d[i + 2] > 0 && d.slice(i + 3).every((n) => !n);
    const busy = d.filter((n) => n > 0).length;
    return {
      kicker: "THE BIG DAY", title: [DAYS[Math.max(0, i)] + " did", Math.round((100 * top) / Math.max(1, total)) + "% of the week."], drawn: 2, end: 190, top: 214, bottom: 590,
      small: [sub(190, two ? "Then two more days, and nothing after." : "Busy on " + many(busy, "day") + " of 7.")], art, note: [],
    };
  };

  CARDS.stretch = (a, b) => {
    const s = a.facts.stretch, tot = Math.max(1, s.seconds), from = when(s.from), to = when(s.to), rows = 6, art = [];
    for (let r = 0; r < rows; r++) art.push(line("M36 " + (290 + r * 46) + "H324", 1, { o: 0.35 }));
    for (const off of s.offsets) {
      const t = (off / tot) * rows, r = Math.min(rows - 1, Math.floor(t)), x = 36 + (t - r) * 288;
      art.push(line("M" + at(x) + " " + (290 + r * 46 - 15) + "V" + (290 + r * 46 + 15), 1.8));
    }
    const perRow = Math.max(1, Math.round(s.seconds / 60 / rows));
    return {
      kicker: "NO BREAK", title: [lasted(s.seconds * 1000), "without a break."], drawn: 2, end: 210, top: 275, bottom: 562,
      small: [sub(190, DAYS[weekday(from)] + ", " + hhmm(from) + " to " + hhmm(to) + ". " + many(s.offsets.length, "move") + ".",
        b && "The week before: " + lasted(b.facts.stretch.seconds * 1000) + ".")],
      art, note: [foot(580, "One line per move, " + many(perRow, "minute") + " a row. No gap over 30.")],
    };
  };

  CARDS.priciest = (a, b) => {
    const q = a.facts.question_costs.slice(0, 300), q0 = q[0] || 0, R0 = 70, k = q0 > 0 ? R0 / Math.sqrt(q0) : 0;
    const placed = [[180, 390, R0]];
    let tooBig = Infinity;
    for (const v of q.slice(1)) {
      const r = Math.max(2.2, k * Math.sqrt(v));
      if (r >= tooBig) continue;
      let found = false;
      for (let st = 0; st < 4000 && !found; st++) {
        const t = st * 0.13, rad = R0 + r + 2 + st * 0.035, x = 180 + rad * Math.cos(t), y = 390 + rad * Math.sin(t);
        if (!(36 + r <= x && x <= 324 - r && 250 + r <= y && y <= 566 - r)) continue;
        if (placed.every(([X, Y, z]) => (x - X) * (x - X) + (y - Y) * (y - Y) >= (r + z + 2) * (r + z + 2))) {
          placed.push([x, y, r]);
          found = true;
        }
      }
      if (!found) tooBig = r;
    }
    const art = placed.map(([x, y, r], i) => C(x, y, r, { o: i ? 0.45 : null }));
    const size = Math.min(34, (34 * 128) / width(usd(q0), 34, { f: "serif" }));
    art.push(T(180, 400, usd(q0), size, { f: "serif", fill: "#FFE14D", a: "middle" }));
    const cost = a.usage ? a.usage.cost_usd : 0, share = cost ? q0 / cost : 0;
    const part = Math.abs(share - 0.25) <= 0.03 ? "A quarter" : Math.abs(share - 1 / 3) <= 0.03 ? "A third" : Math.abs(share - 0.5) <= 0.03 ? "Half" : Math.round(100 * share) + "%";
    const before = b ? b.facts.question_costs[0] : 0;
    return {
      kicker: "THE BIG ONE", title: ["One question", "cost " + usd(q0) + "."], drawn: 2, end: 210, top: 248, bottom: 566,
      small: [sub(190, part + " of the week’s " + usd(cost) + ".", before && "The week before, the priciest was " + usd(before) + ".")],
      art, note: [foot(580, "At API prices, not what you paid.")],
    };
  };

  const COINS = [0.1, 0.25, 0.5, 1, 2, 5, 10, 25, 50, 100, 250, 500, 1000, 2500, 5000];
  CARDS.change = (a, b) => {
    const q = perQuestion(a), then = b ? perQuestion(b) : 0;
    const unit = COINS.find((u) => Math.round(Math.max(q, then) / u) <= 21) || COINS[COINS.length - 1];
    const art = [];
    const stack = (x, v, mine, label) => {
      const n = Math.max(1, even(v / unit));
      const coins = [];
      for (let i = 0; i < n; i++) {
        const y = 530 - i * 13;
        coins.push(E(x + 47, y, 47, 11), E(x + 47, y - 4, 47, 11, { stroke: "#FFE14D", sw: 1.4 }));
      }
      art.push(G(coins, { fill: mine ? "#141414" : "#94862F" }), T(x + 47, 530 - n * 13 - 16, usd(v), 26, { f: "serif", a: "middle" }),
        T(x + 47, 562, label, 11.5, { a: "middle", o: 0.85 }));
    };
    if (then) stack(62, then, false, "The week before");
    stack(204, q, true, "This week");
    const coin = unit < 1 ? Math.round(unit * 100) + " cents" : "$" + num(unit);
    return {
      kicker: "THE PRICE", title: ["Questions got", (q < then ? "cheaper" : "pricier") + "."], drawn: 2, end: 190, top: 240, bottom: 570,
      small: [sub(190, then ? "From " + usd(then) + " to " + usd(q) + " each." : usd(q) + " each.")],
      art, note: [foot(584, "One coin is " + coin + ", at API prices.")],
    };
  };

  CARDS.parallel = (a, b) => {
    const p = a.facts.peak || { helpers: 0, at: a.from, from: a.from, seconds: 1, at_offset: 0, lanes: [] };
    const tot = Math.max(0.001, p.seconds), X = (s) => 36 + clamp(s / tot, 0, 1) * 288, g = Math.min(52, 270 / Math.max(1, p.lanes.length)), art = [];
    p.lanes.forEach(([start, end, counted], i) => {
      const y = 290 + i * g, x = Math.min(320, X(start));
      art.push(R(36, y + g * 0.3 - 1, 288, 1.4, 1, { o: 0.25 }), R(x, y, Math.max(4, X(end) - x), g * 0.6, 4, { o: counted ? null : 0.45 }));
    });
    const t = when(p.at), from = when(p.from), to = new Date(from.getTime() + p.seconds * 1000);
    art.push(line("M" + at(X(p.at_offset)) + " 274V" + Math.round(290 + p.lanes.length * g), 1.6, { stroke: "#FF9BD3", dash: "4 4" }));
    const before = b && b.facts.peak ? b.facts.peak.helpers : 0;
    // The two times are the ends of the axis, so they belong to the art.
    art.push(T(36, 580, hhmm(from), 11.5, { f: "mono" }), T(324, 580, hhmm(to), 11.5, { f: "mono", a: "end" }));
    return {
      kicker: "THE CREW", title: [cap(word(p.helpers)) + (p.helpers === 1 ? " helper" : " helpers"), "at once."], drawn: 2, end: 210, top: 274, bottom: 584,
      small: [sub(190, DAYS[weekday(t)] + ", " + hhmm(t) + ". You were managing.", b && "The most the week before: " + (before ? word(before) : "none") + ".")],
      art, note: [],
    };
  };

  CARDS.film = (a, b) => {
    const n = a.behind.screenshots, then = b ? b.behind.screenshots : n;
    const cols = Math.max(1, Math.round(Math.sqrt(n * 0.81))), rows = Math.ceil(n / cols) || 1;
    const cw = 288 / cols, ch = Math.min(330 / rows, cw * 0.93), gx = Math.min(2, cw * 0.146), gy = Math.min(2.4, ch * 0.189);
    const art = [];
    for (let i = 0; i < n; i++) {
      art.push(R(36 + (i % cols) * cw, 238 + Math.floor(i / cols) * ch, cw - gx, ch - gy, Math.min(1.2, ch / 8),
        i < then ? undefined : { fill: "#FFF", stroke: CUR, sw: Math.min(0.9, cw * 0.066) }));
    }
    return {
      kicker: "SCREENSHOTS", title: ["It looked", many(n, "time") + "."], drawn: 2, end: 210, top: 238, bottom: 590,
      small: [sub(190, "That is how many screenshots it took.",
        b && (then < n ? "The dark ones are the week before: " : "The week before: ") + num(then) + ".")],
      art, note: [],
    };
  };

  CARDS.book = (a) => {
    const count = a.behind.lines, pg = count >= 500 ? even(count / 50 / 10) * 10 : Math.max(1, Math.round(count / 50)), n = Math.max(1, Math.floor(pg / 10)), pitch = Math.min(8.6, 290 / n), k = pitch / 8.6;
    const rd = pyRandom(3), art = [];
    for (let i = 0; i < n; i++) {
      const y = 540 - i * pitch, d = rd.uniform(-3, 3);
      art.push(line("M" + at(70 + d) + " " + at(y) + "h190l34 -14", 4.4 * k, { join: "round", o: i % 2 ? 1 : 0.62 }));
    }
    art.push(P("M70 " + at(540 - n * pitch) + "h190l34 -14h-190z"));
    const s = String(pg), an = s[0] === "8" || ((s.startsWith("11") || s.startsWith("18")) && s.length % 3 === 2);
    return {
      kicker: "WRITTEN", title: ["It wrote " + (an ? "an" : "a"), pg + "-page book."], drawn: 2, end: 190, top: 230, bottom: 562,
      small: [sub(190, many(count, "line") + ", at 50 lines a page.")], art, note: [foot(580, "One sheet is 10 pages")],
    };
  };

  CARDS.ratio = (a, b) => {
    const m = mixOf(a).count, r = m.r, w = m.w, rd = pyRandom(5), art = [];
    const reads = (x, y) => (x / Math.max(1, y)).toFixed(1).replace(/\.0$/, "");
    const shelf = (n, y, op) => {
      const books = [];
      for (let i = 0; i < n; i++) {
        const h = rd.uniform(52, 84), t = rd.choice([6.2, 7.6, 9]);
        books.push({ h, t, o: op * rd.choice([1, 0.8, 0.62]) });
      }
      const k = Math.min(1, 286 / Math.max(1, sum(books.map((q) => q.t + 1.4))));
      let x = 38;
      for (const q of books) {
        art.push(R(x, y - q.h, q.t * k, q.h, Math.min(1, q.t * k / 4), { o: q.o }));
        x += (q.t + 1.4) * k;
      }
      art.push(R(36, y, 288, 3, 1));
    };
    art.push(T(36, 264, num(r) + " read", 15, { w: 600 }));
    shelf(r, 364, 1);
    art.push(T(36, 424, num(w) + " wrote", 15, { w: 600 }));
    shelf(w, 524, 1);
    const then = b ? mixOf(b).count : null;
    return {
      kicker: "THE READER", title: ["It read " + reads(r, w) + (reads(r, w) === "1" ? " file for" : " files for"), "each one it wrote."], drawn: 2, end: 190, top: 248, bottom: 590,
      small: [sub(190, then && then.w > 0 && "The week before: " + reads(then.r, then.w) + ".")], art, note: [],
    };
  };

  CARDS.hour = (a, b) => {
    const mx = Math.max(1, maxOf(a.hours)), h0 = a.busiest_hour, art = [];
    a.hours.forEach((v, h) => {
      const l = Math.max(2, (v / mx) * 135);
      art.push(R(37 + h * 12, 390 - l, 8.6, 2 * l, 4.3, { o: h === h0 ? null : 0.45 }));
    });
    for (const h of [0, 6, 12, 18, 23]) art.push(T(41 + h * 12, 556, pad(h), 11.5, { f: "mono", a: "middle", o: 0.85 }));
    return {
      kicker: "BUSIEST HOUR", title: [pad(h0) + ":00 is when", "it happens."], drawn: 2, end: 210, top: 253, bottom: 590,
      small: [sub(190, num(a.hours[h0]) + " of " + many(a.moves, "move") + " came in that hour.", b && "The week before, it was " + pad(b.busiest_hour) + ":00.")],
      art, note: [],
    };
  };

  CARDS.share = (a, b, o) => {
    const p = a.projects, m = p.map((x) => x.moves), m0 = Math.max(1, m[0] || 0);
    const k = Math.min(128 / Math.sqrt(m0), m[1] ? 68 / Math.sqrt(m[1]) : Infinity);
    const r0 = k * Math.sqrt(m0), pct = (w) => Math.round((100 * (w.projects[0] ? w.projects[0].moves : 0)) / Math.max(1, w.moves));
    const art = [C(164, 384, r0)];
    const inside = { a: "middle", fill: "#FFC6E6" };
    if (p[0]) {
      art.push(T(164, 384, cut(o.name(p[0], 0), 1.7 * r0, 34, { f: "serif" }), 34, Object.assign({ f: "serif" }, inside)),
        T(164, 408, many(m0, "move"), 13, inside));
    }
    if (p[1]) {
      const r1 = k * Math.sqrt(m[1]), name = o.name(p[1], 1);
      art.push(C(272, 508, r1, { stroke: "#FFC6E6", sw: 5 }));
      if (r1 >= 30) {
        art.push(T(272, 505, cut(name, 1.9 * r1 - 6, 12.5, { w: 600 }), 12.5, Object.assign({ w: 600 }, inside)), T(272, 521, num(m[1]), 12, inside));
      } else {
        art.push(T(324, 508 + r1 + 18, cut(name, 150, 11.5) + ", " + num(m[1]), 11.5, { a: "end" }));
      }
    }
    if (p[2]) {
      const r2 = clamp(k * Math.sqrt(m[2]), 3, 28), count = ", " + num(m[2]);
      art.push(C(Math.min(312, 324 - r2), 268, r2));
      art.push(T(324, 250 - Math.max(0, r2 - 12), cut(o.name(p[2], 2), 140 - width(count, 11.5), 11.5) + count, 11.5, { a: "end" }));
    }
    return {
      kicker: "PROJECTS", title: ["One project", "took " + pct(a) + "%."], drawn: 2, end: 190, top: 238, bottom: 590,
      small: [sub(190, b && b.projects.length && "The top one took " + pct(b) + "% the week before.")], art, note: [],
    };
  };

  CARDS.many = (a, b) => {
    const m = a.projects.filter((p) => p.moves >= 20).map((p) => p.moves), n = m.length, shown = Math.min(n, 10);
    const nb = b ? b.projects.filter((p) => p.moves >= 20).length : 0;
    // Which project sits where on the arc, the biggest near the ends the hands throw from.
    const order = shown === 4 ? [3, 0, 1, 2] : shown === 5 ? [4, 0, 2, 1, 3] : [4, 0, 3, 2, 1, 5, 6, 7, 8, 9].filter((i) => i < shown);
    const k = (50 / Math.sqrt(Math.max(1, m[0] || 0))) * Math.min(1, 6 / Math.max(1, shown));
    const pts = order.map((i, j) => {
      const t = Math.PI * (0.97 - (0.94 * j) / Math.max(1, shown - 1)), x = 180 + 118 * Math.cos(t), y = 478 - 200 * Math.sin(t);
      return { i, x, y, r: Math.min(Math.max(9, k * Math.sqrt(m[i])), x - 36, 324 - x) };
    });
    let fit = 1;
    for (let j = 1; j < pts.length; j++) {
      const p = pts[j - 1], q = pts[j];
      fit = Math.min(fit, Math.hypot(p.x - q.x, p.y - q.y) / (p.r + q.r));
    }
    const art = [];
    for (const p of pts) {
      const r = p.r * fit;
      art.push(C(p.x, p.y, r, { o: p.i < 2 ? 1 : 0.7 }));
      art.push(r > 24 ? T(p.x, p.y + 5, num(m[p.i]), 13, { f: "mono", a: "middle", fill: "#FFC6E6" }) : T(p.x, p.y + r + 14, num(m[p.i]), 11.5, { f: "mono", a: "middle" }));
    }
    art.push(line("M62 478A118 200 0 0 1 298 478", 1, { dash: "2 6", o: 0.5 }));
    for (const x of [66, 294]) art.push(line("M" + (x - 32) + " 520q32 34 64 0", 9, { cap: "round" }));
    return {
      kicker: "PROJECTS", title: [cap(word(n)) + (n === 1 ? " project" : " projects"), "on the go."], drawn: 2, end: 210, top: 240, bottom: 545,
      small: [sub(190, "Sized by moves.", b && "The week before: " + word(nb) + ".")], art, note: [],
    };
  };

  CARDS.clean = (a, b) => {
    const F = a.facts.recovered.length;
    // Never "100 of 100" while something failed.
    const worked = (w) => Math.min(w.facts.recovered.length ? 99 : 100, even(100 - (100 * w.facts.recovered.length) / Math.max(1, w.moves)));
    const n = worked(a);
    // The dots that failed: the two places the drawing has, then others scattered the same way every time.
    const rest = pyRandom(1).shuffle(Array.from({ length: 100 }, (v, i) => i).filter((i) => i !== 37 && i !== 82));
    const bad = new Set([37, 82, ...rest].slice(0, 100 - n));
    const art = [];
    for (let i = 0; i < 100; i++) {
      const x = 50 + (i % 10) * 28.8, y = 262 + Math.floor(i / 10) * 29.6;
      art.push(bad.has(i) ? C(x, y, 9.4, { fill: "none", stroke: CUR, sw: 2, dash: "3 3" }) : C(x, y, 10.5));
    }
    return {
      kicker: "THE STUMBLES", title: [n + " of 100 steps", "just worked."], drawn: 2, end: 210, top: 251, bottom: 560,
      small: [sub(190, num(F) + " failed out of " + num(a.moves) + ".", b && "The week before: " + worked(b) + " of 100.")], art, note: [],
    };
  };

  CARDS.streak = (a, b) => {
    const n = Math.max(1, a.facts.streak), pts = [];
    let t = 1.6;
    for (let i = 0; i < n; i++) {
      const r = 9 + 5.1 * t;
      pts.push([180 + r * Math.cos(t), 402 + r * Math.sin(t)]);
      t += 11.6 / r;
    }
    const k = 138 / Math.max(1, maxOf(pts.map(([x, y]) => Math.hypot(x - 180, y - 402))));
    for (const p of pts) { p[0] = 180 + (p[0] - 180) * k; p[1] = 402 + (p[1] - 402) * k; }
    const art = [line("M" + pts.map(([x, y], i) => (i ? "L" : "") + at(x) + " " + at(y)).join(" "), 1, { o: 0.45 })];
    const dot = Math.min(3.7, 11.6 * k * 0.36);
    for (const [x, y] of pts) art.push(C(x, y, dot));
    const ended = a.facts.streak_ended;
    if (ended) {
      const [x, y] = pts[pts.length - 1], dx = (-(y - 402) / 138) * 13, dy = ((x - 180) / 138) * 13;
      art.push(line("M" + at(x + dx - 5) + " " + at(y + dy - 5) + "l10 10m0 -10l-10 10", 2.8, { stroke: "#fff" }));
    }
    return {
      kicker: "THE STREAK", title: [many(a.facts.streak, "move"), "without a slip."], drawn: 2, end: 190, top: 256, bottom: 548,
      small: [sub(190, b && "The best the week before: " + num(b.facts.streak) + ".")], art,
      note: ended ? [foot(580, "Out from the middle, until one failed.")] : [],
    };
  };

  CARDS.helpers = (a, b) => {
    const n = a.facts.helpers_pct, art = [];
    for (let i = 0; i < 100; i++) art.push(pawn(49 + (i % 10) * 29, 266 + Math.floor(i / 10) * 31.5, 0.82, i < n ? undefined : outlined(1.5, 0.55)));
    return {
      kicker: "THE CREW", title: ["Helpers did", n + "% of the work."], drawn: 2, end: 190, top: 246, bottom: 562,
      small: [sub(190, b && "The week before: " + b.facts.helpers_pct + "%.")], art,
      note: [foot(582, "Filled: your helpers. Outlined: your main agents.")],
    };
  };

  CARDS.weekend = (a, b) => {
    const heat = a.facts.heat, mx = Math.max(1, ...heat.map((d) => maxOf(d))), art = [];
    for (let d = 0; d < 7; d++) {
      const x = 66 + d * 37, end = d > 4;
      art.push(T(x + 16, 254, INITIALS[d], 12, { f: "mono", a: "middle", o: end ? 1 : 0.7, w: end ? 700 : 400 }));
      for (let h = 0; h < 24; h++) {
        const v = (heat[d] && heat[d][h]) || 0;
        art.push(R(x, 264 + h * 12.2, 33, 10, 2, { o: at(!v ? 0.12 : end ? 0.45 + 0.55 * Math.sqrt(v / mx) : 0.22 + 0.35 * Math.sqrt(v / mx)) }));
      }
    }
    art.push(R(66 + 5 * 37 - 4, 236, 78, 326, 6, { fill: "none", stroke: CUR, sw: 1.6 }));
    for (const h of [0, 6, 12, 18]) art.push(T(56, 264 + h * 12.2 + 9, pad(h), 11, { f: "mono", a: "end", o: 0.85 }));
    return {
      kicker: "NO DAY OFF", title: ["It worked", "the weekend."], drawn: 2, end: 190, top: 236, bottom: 562,
      small: [sub(190, a.facts.weekend_pct + "% of its moves." + (b ? " The week before: " + (b.facts.weekend_pct ? b.facts.weekend_pct + "%" : "none") + "." : ""))],
      art, note: [foot(584, "Brighter means more moves in that hour.")],
    };
  };

  // Seconds since 22:00 of the evening a message belongs to, when a day starts at 06:00.
  const sinceTen = (d) => ((d.getHours() + 2) % 24) * 3600 + d.getMinutes() * 60 + d.getSeconds();

  CARDS.late = (a, b) => {
    const l = when(a.facts.latest), mine = sinceTen(l), offs = a.facts.late_offsets;
    const tot = Math.max(1, mine, offs.length ? offs[offs.length - 1] : 0), X = (s) => 36 + (s / tot) * 288;
    // The moon: what is left of one circle after another is taken out of it, as two arcs.
    const art = [P("M176.73 260.06A92 92 0 1 0 260.79 395.97A80 80 0 0 1 176.73 260.06Z")];
    const rd = pyRandom(9);
    for (let i = 0; i < 26; i++) {
      const x = rd.uniform(40, 320), y = rd.uniform(236, 460);
      if (Math.hypot(x - 180, y - 352) > 104) art.push(C(Math.round(x), Math.round(y), rd.choice([1.1, 1.6, 2.2]), { o: 0.8 }));
    }
    for (const s of offs) art.push(line("M" + at(X(s)) + " 498V532", 1.3, { o: 0.75 }));
    art.push(line("M36 532H324", 1));
    for (let i = 0; i <= Math.floor(tot / 3600); i += 2) art.push(T(X(i * 3600), 552, pad((22 + i) % 24), 11.5, { f: "mono", a: i ? "middle" : "start", o: 0.85 }));
    art.push(P("M" + at(X(mine)) + " 484l-5 -8h10z"));
    return {
      kicker: "AFTER DARK", title: ["A message", "at " + hhmm(l) + "."], drawn: 2, end: 210, top: 245, bottom: 566,
      small: [sub(190, "The latest you wrote, on " + DAYS[weekday(l)] + ".", b && "The latest the week before: " + hhmm(when(b.facts.latest)) + ".")],
      art, note: [foot(582, "One line per move, from 22:00 on.")],
    };
  };

  CARDS.sprint = (a) => {
    const s = a.facts.sprint, n = s.moves, from = when(s.from), art = [];
    for (const off of s.offsets) {
      const u = (off / 600) * 2 * Math.PI - Math.PI / 2, c = Math.cos(u), d = Math.sin(u);
      art.push(line("M" + at(180 + 72 * c) + " " + at(396 + 72 * d) + "L" + at(180 + 140 * c) + " " + at(396 + 140 * d), 2.1));
    }
    for (let i = 0; i < 10; i++) {
      const u = (i / 10) * 2 * Math.PI - Math.PI / 2;
      art.push(C(180 + 60 * Math.cos(u), 396 + 60 * Math.sin(u), i ? 1.8 : 3.4));
    }
    art.push(T(180, 404, num(n), 40, { f: "serif", a: "middle" }));
    const record = maxOf(a.earlier.map((w) => w.sprint));
    return {
      kicker: "THE SPRINT", title: ["Ten minutes,", many(n, "move") + "."], drawn: 2, end: 210, top: 254, bottom: 562,
      small: [sub(190, "One every " + (600 / Math.max(1, n)).toFixed(1) + " seconds. " + DAYS[weekday(from)] + ", " + hhmm(from) + ".",
        record && "The old record: " + num(record) + ".")],
      art, note: [foot(580, "Once round is ten minutes. One line per move.")],
    };
  };

  CARDS.comeback = (a, b, o) => {
    const found = a.projects.slice(0, 3).findIndex((p) => p.last_moves === 0 && p.moves >= 50 && p.history.slice(0, -1).some((v) => v > 0));
    const i0 = Math.max(0, found), p = a.projects[i0] || { history: [0, 0], moves: 0 };
    const froms = a.earlier.map((w) => w.from).concat(a.from);
    let v = p.history.slice(-6), since = froms.slice(-v.length);
    if (v.length < 2) { v = [0, p.moves]; since = [a.from, a.from]; }
    const n = v.length, mx = Math.max(1, maxOf(v)), dx = 240 / (n - 1), X = (i) => 60 + i * dx, Y = (q) => 520 - (q / mx) * 230;
    const art = [line("M36 520H324", 1, { o: 0.4 })];
    for (let i = 0; i < n - 1; i++) {
      const last = i === n - 2;
      art.push(line("M" + at(X(i)) + " " + at(Y(v[i])) + "C" + at(X(i) + dx / 2) + " " + at(Y(v[i])) + " " + at(X(i + 1) - dx / 2) + " " + at(Y(v[i + 1])) + " " + at(X(i + 1)) + " " + at(Y(v[i + 1])),
        last ? 7 : 4, { cap: "round", o: last ? 1 : 0.5, dash: v[i + 1] === 0 ? "2 9" : null }));
    }
    v.forEach((q, i) => {
      const last = i === n - 1;
      art.push(C(X(i), Y(q), last ? 11 : 6, q ? undefined : { fill: "#FFC6E6", stroke: CUR, sw: 2 }),
        T(X(i), Y(q) - 20, q, last ? 20 : 14, { f: "mono", w: last ? 700 : 400, a: "middle" }),
        T(X(i), 548, dayMonth(since[i]), 11.5, { a: "middle", o: 0.85 }));
    });
    let quiet = 0;
    for (let i = p.history.length - 2; i >= 0 && !p.history[i]; i--) quiet++;
    return {
      kicker: "PROJECTS", title: ["An old project", "came back."], drawn: 2, end: 210, top: 256, bottom: 562,
      small: [sub(190, cut(o.name(p, i0), 120, 14) + " went quiet for " + (quiet > 1 ? word(quiet) + " weeks" : "a week") + ".",
        "Now it is number " + word(i0 + 1) + ", with " + many(v[n - 1], "move") + ".")],
      art, note: [foot(582, "Moves in each week, by its Monday.")],
    };
  };

  CARDS.model = (a) => {
    const news = a.facts.new_models.slice().sort((x, y) => y.cost_usd - x.cost_usd);
    const names = new Set(news.map((m) => m.model)), top = news[0] || { model: "", cost_usd: 0 };
    const days = a.facts.model_days.map((d) => {
      const out = { old: 0, other: 0, top: 0 };
      for (const m in d) out[m === top.model ? "top" : names.has(m) ? "other" : "old"] += d[m] || 0;
      return out;
    });
    const mx = Math.max(1e-9, ...days.map((d) => d.old + d.other + d.top)), art = [];
    for (let i = 0; i < 7; i++) {
      const x = 36 + i * 42, d = days[i] || { old: 0, other: 0, top: 0 };
      let y = 540;
      for (const [k, o] of [["old", 0.28], ["other", 0.6], ["top", null]]) {
        const h = (d[k] / mx) * 270;
        if (h > 0.5) art.push(R(x, y - h, 36, Math.max(0.3, h - 1.2), 2, { o }));
        y -= h;
      }
      art.push(T(x + 18, 558, INITIALS[i], 11.5, { f: "mono", a: "middle", o: 0.85 }));
    }
    const legend = [[cut(modelName(top.model), 90, 11.5), null]];
    if (news.length > 1) legend.push([news.length === 2 ? cut(modelName(news[1].model), 90, 11.5) : "The other new ones", 0.6]);
    if (days.some((d) => d.old > 0)) legend.push(["The older ones", 0.28]);
    let x = 36;
    for (const [name, o] of legend) {
      art.push(R(x, 573, 8, 8, 1, { o }), T(x + 13, 581, name, 11.5));
      x += 13 + width(name, 11.5) + 22;
    }
    const cost = a.usage ? a.usage.cost_usd : 0;
    return {
      kicker: "NEW FACE", title: [modelName(top.model), "moved in."], drawn: 2, end: 210, top: 262, bottom: 590,
      small: [sub(190, "It already makes up " + Math.round(cost ? (100 * top.cost_usd) / cost : 0) + "% of the bill.", "The week before, it was not here.")],
      art, note: [],
    };
  };

  CARDS.tools = (a, b) => {
    const n = a.facts.new_tools, t = a.facts.tools, colours = ["#FF5A2C", "#1D36D6", "#0B4F49", "#4C1D95", "#E0529C"];
    const on = new Set(pyRandom(2).shuffle(Array.from({ length: t }, (v, i) => i)).slice(0, n));
    let k = 1, cols = 9;
    while (Math.ceil(t / cols) * 32 * k > 330 && k > 0.2) {
      k -= 0.02;
      cols = Math.floor(288 / (32 * k));
    }
    const x0 = 180 - ((cols - 1) * 32 * k) / 2;
    const shapes = [
      (o) => C(0, 0, 11, o),
      (o) => R(-10, -10, 20, 20, 2, o),
      (o) => P("M0 -12l12 21h-24z", o),
      (o) => P("M-11 0a11 11 0 0 1 22 0v10h-22z", o),
    ];
    const art = [];
    for (let i = 0; i < t; i++) {
      const paint = on.has(i) ? { fill: colours[(i * 3) % 5] } : { fill: "none", stroke: "#121212", sw: 1.3, o: 0.35 };
      art.push(G([shapes[(i * 7) % 4](paint)], { tx: x0 + (i % cols) * 32 * k, ty: 262 + Math.floor(i / cols) * 32 * k, s: k }));
    }
    const were = b ? b.facts.new_tools : 0;
    return {
      kicker: "THE TOOLBOX", title: ["It tried", n + (n === 1 ? " new tool." : " new tools.")], drawn: 2, end: 210, top: 248, bottom: 570,
      small: [sub(190, many(t, "different tool") + " in all.", b && "The week before, " + (were ? num(were) : "none") + (were === 1 ? " was new." : " were new."))],
      art, note: [foot(584, "In colour: used for the first time.")],
    };
  };

  CARDS.sites = (a, b) => {
    const n = a.facts.sites, visits = a.sites.top.map((s) => s.visits), colours = ["#FF5A2C", "#1D36D6", "#0B4F49", "#4C1D95", "#E0529C"];
    const spokes = [], dots = [];
    for (let i = 0; i < Math.min(n, 150); i++) {
      const t = i * 2.39996, r = 42 + 98 * Math.sqrt((i + 0.6) / Math.min(n, 150)), x = 180 + r * Math.cos(t), y = 404 + r * Math.sin(t);
      const v = i < visits.length ? visits[i] : 1;
      spokes.push(line("M180 404L" + at(x) + " " + at(y), 0.9, { stroke: "#121212", o: 0.35 }));
      dots.push(C(x, y, Math.min(24, 4.5 + 2.9 * Math.sqrt(Math.max(0, v - 1))), { fill: colours[i % 5] }));
    }
    return {
      kicker: "OUT AND ABOUT", title: ["It visited", many(n, "site") + "."], drawn: 2, end: 210, top: 250, bottom: 560,
      small: [sub(190, visits.length && many(visits[0], "visit") + " to its favourite.", b && "The week before: " + many(b.facts.sites, "site") + ".")],
      art: spokes.concat(dots, C(180, 404, 9, { fill: "#121212" })), note: [],
    };
  };

  CARDS.biggest = (a) => {
    const l = a.earlier.map((w) => ({ v: w.moves })).concat({ v: a.moves, me: true }).sort((x, y) => y.v - x.v);
    const k = 288 / Math.sqrt(Math.max(1, l[0].v)), pal = ["#FFC6E6", "#FFE14D", "#D6F85C", "#7FD4FF"], art = [];
    l.forEach((w, i) => {
      const s = k * Math.sqrt(w.v), next = i + 1 < l.length ? k * Math.sqrt(l[i + 1].v) : 0;
      art.push(R(36, 562 - s, s, s, 4, { fill: w.me ? "#FF5A2C" : pal[(i + 3) % 4] }));
      const label = (w.me ? "This week " : "") + num(w.v), font = { f: "mono", w: w.me ? 700 : 400 };
      if (s - next > 24 && width(label, w.me ? 14 : 12, font) <= s - 9) art.push(T(36 + s - 9, 562 - s + 20, label, w.me ? 14 : 12, Object.assign({ a: "end" }, font)));
    });
    const old = maxOf(a.earlier.map((w) => w.moves));
    return {
      kicker: "A RECORD", title: ["Your biggest", "week yet."], drawn: 2, end: 190, top: 274, bottom: 562,
      small: [sub(190, many(a.moves, "move") + "." + (old ? " The old record was " + num(old) + "." : ""))], art, note: [],
    };
  };

  // ---- a scene ----

  // The drawings' longest line of small text runs a little past the 288 of the headline.
  const SMALL = 292;

  // Builds the card: the head is laid out by measure, the art moves down and shrinks when the head grew,
  // and every part of the art gets its moment (at most 60 of them).
  function draw(id, week, opts) {
    const make = CARDS[id];
    if (!make) return null;
    const o = opts || { name: (p) => p.folder };
    const c = make(week, week.before || null, o);
    const head = [T(36, 62, c.kicker, 12.5, { f: "mono", ls: 1.4 })];

    const serif = { f: "serif" };
    const title = lines(c.title, 46, serif);
    title.forEach((l, i) => {
      const w = width(l, 46, serif);
      head.push(T(36, 112 + i * 44, l, w > 288.5 ? (46 * 288) / w : 46, { f: "serif", title: true }));
    });
    let shift = (title.length - c.drawn) * 44, end = 0;
    for (const block of c.small) {
      const out = [];
      // A line only just too long gets a little smaller, so that no word is left alone.
      for (const l of block.lines) out.push(...(width(l, 14) <= SMALL * 1.06 ? [l] : wrap(l, 288, 14)));
      out.forEach((l, i) => {
        const size = Math.min(14, (14 * SMALL) / width(l, 14));
        head.push(T(36, block.y + shift + i * 20, cut(l, SMALL, size), size, { o: block.o }));
      });
      if (out.length) end = block.y + shift + (out.length - 1) * 20;
      shift += (out.length - block.lines.length) * 20;
    }
    end = end || 112 + (title.length - 1) * 44;

    // A footnote too long for the card gets smaller.
    for (const it of c.note) {
      if (it.k !== "text" || it.a) continue;
      const w = width(it.s, it.size, it);
      if (w > 324 - it.x) it.size = (it.size * (324 - it.x)) / w;
    }

    const moments = Math.min(60, c.art.length);
    c.art.forEach((it, i) => { it.step = Math.floor((i * moments) / c.art.length) / Math.max(1, moments); });
    for (const it of c.note) it.step = 1;

    let art = c.art;
    const delta = Math.min(end - c.end, (c.bottom - c.top) * 0.6);
    let top = c.top;
    if (delta > 0) {
      const s = (c.bottom - c.top - delta) / (c.bottom - c.top);
      art = [G(c.art, { tx: 180 * (1 - s), ty: c.bottom * (1 - s), s })];
      top += delta;
    }
    const pair = PAIRS[id];
    return { id, bg: pair[0], fg: pair[1], head, art, note: c.note, top, bottom: c.bottom, headEnd: end, footer: "Agents Wrapped · " + dates(week) };
  }

  // ---- the three shapes of a page ----

  const footer = (scene, y) => [{ k: "logo", x: 36, y: y - 10, w: 12 }, T(53, y, scene.footer, 11.5, { o: 0.8 })];

  // 360 x 640 on screen, and three times that for the tall picture and the video.
  function screen(scene) {
    return { W: 1080, H: 1920, vw: 360, vh: 640, bg: scene.bg, fg: scene.fg, items: [...scene.head, ...scene.art, ...scene.note, ...footer(scene, 612)] };
  }

  // 1200 x 630: head on the left, art to the right, footnotes and footer below on the left.
  function wide(scene) {
    const k = 1.6, vw = 1200 / k, vh = 630 / k;
    const s = Math.min(324 / 288, 345 / (scene.bottom - scene.top));
    const items = [...scene.head, G(scene.art, { tx: 552 - 180 * s, ty: vh / 2 - ((scene.top + scene.bottom) / 2) * s, s })];
    if (scene.note.length) {
      const first = Math.min(...scene.note.map((it) => (it.k === "text" ? it.y - it.size * 0.8 : it.k === "circle" ? it.y - it.r : it.y)));
      items.push(G(scene.note, { tx: 0, ty: Math.min(scene.headEnd + 24, vh - 62) - first }));
    }
    items.push(...footer(scene, vh - 24));
    return { W: 1200, H: 630, vw, vh, bg: scene.bg, fg: scene.fg, items };
  }

  // ---- out as SVG ----

  const PAINT = [["fill", "fill"], ["stroke", "stroke"], ["sw", "stroke-width"], ["dash", "stroke-dasharray"], ["cap", "stroke-linecap"], ["join", "stroke-linejoin"], ["o", "opacity"]];

  // [tag, attributes] of one item.
  function node(it, logo) {
    const a = {};
    for (const [from, to] of PAINT) if (it[from] != null) a[to] = typeof it[from] === "number" ? at(it[from]) : it[from];
    if (it.k === "rect") return ["rect", Object.assign({ x: at(it.x), y: at(it.y), width: at(it.w), height: at(it.h), rx: at(it.r) }, a)];
    if (it.k === "circle") return ["circle", Object.assign({ cx: at(it.x), cy: at(it.y), r: at(it.r) }, a)];
    if (it.k === "ellipse") return ["ellipse", Object.assign({ cx: at(it.x), cy: at(it.y), rx: it.rx, ry: it.ry }, a)];
    if (it.k === "path") return ["path", Object.assign({ d: it.d }, a)];
    if (it.k === "logo") return ["image", { x: at(it.x), y: at(it.y), width: it.w, height: it.w, href: logo, opacity: 0.8 }];
    if (it.k === "text") {
      Object.assign(a, { x: at(it.x), y: at(it.y), "font-family": FAM[it.f], "font-size": at(it.size), "font-weight": it.w });
      if (it.a) a["text-anchor"] = it.a;
      if (it.ls) a["letter-spacing"] = it.ls;
      return ["text", a];
    }
    if (it.tx != null || it.s != null) a.transform = "translate(" + at(it.tx || 0) + " " + at(it.ty || 0) + ") scale(" + +(it.s == null ? 1 : it.s).toFixed(4) + ")";
    return ["g", a];
  }

  const esc = (v) => String(v).replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;").replace(/"/g, "&quot;").replace(/'/g, "&#39;");

  function markup(it, logo) {
    const [tag, attrs] = node(it, logo);
    const open = "<" + tag + Object.entries(attrs).map(([k, v]) => " " + k + '="' + esc(v) + '"').join("");
    if (it.k === "g") return open + ">" + it.items.map((x) => markup(x, logo)).join("") + "</g>";
    if (it.k === "text") return open + ">" + esc(it.s) + "</text>";
    return open + "/>";
  }

  // fonts: [[family, data URL, weight]], logo: a data URL.
  function svgString(page, fonts, logo) {
    const css = fonts.map(([name, url, weight]) => "@font-face{font-family:'" + esc(name) + "';src:url(" + url + ") format('woff2');font-weight:" + esc(weight) + ";}").join("");
    return '<svg xmlns="' + NS + '" width="' + page.W + '" height="' + page.H + '" viewBox="0 0 ' + page.vw + " " + page.vh + '">' +
      "<defs><style>" + css + "</style></defs>" +
      '<rect width="' + page.vw + '" height="' + page.vh + '" fill="' + esc(page.bg) + '"/>' +
      '<g fill="' + esc(page.fg) + '" color="' + esc(page.fg) + '">' + page.items.map((it) => markup(it, logo)).join("") + "</g></svg>";
  }

  // ---- the story builds up: the headline's words rise, then the art in reading order ----

  const ART_AFTER = 400, ART_MS = 1200, FADE_MS = 250, RISE_MS = 500;

  // The page's items, each with the moment it appears. Headline lines are split into words.
  function timed(page) {
    let words = 0;
    const out = [];
    const walk = (items) => {
      const list = [];
      for (const it of items) {
        if (it.k === "g") list.push(Object.assign({}, it, { items: walk(it.items) }, it.step != null ? { at: ART_AFTER + it.step * ART_MS } : null));
        else if (it.title) {
          let before = "";
          for (const w of it.s.split(" ")) {
            list.push(Object.assign({}, it, { s: w, x: it.x + (before ? width(before, it.size, it) : 0), at: 120 + words++ * 60, rise: true }));
            before += w + " ";
          }
        } else if (it.step != null) list.push(Object.assign({}, it, { at: ART_AFTER + it.step * ART_MS }));
        else list.push(Object.assign({}, it, { at: 120 + words * 60, rise: true }));
      }
      return list;
    };
    out.push(...walk(page.items));
    return Object.assign({}, page, { items: out });
  }

  // Puts the card into an <svg> element. Items that appear together share one group.
  function dom(svg, scene) {
    const page = timed(screen(scene));
    svg.setAttribute("viewBox", "0 0 " + page.vw + " " + page.vh);
    svg.setAttribute("fill", page.fg);
    svg.setAttribute("color", page.fg);
    const make = (tag, attrs) => {
      const n = document.createElementNS(NS, tag);
      for (const k in attrs) n.setAttribute(k, attrs[k]);
      return n;
    };
    const fill = (parent, items) => {
      let holder = null, key = "";
      for (const it of items) {
        const [tag, attrs] = node(it, "/logo.svg");
        const n = make(tag, attrs);
        if (it.k === "g") fill(n, it.items);
        else if (it.k === "text") n.textContent = it.s;
        if (it.at == null) { parent.append(n); holder = null; continue; }
        const next = (it.rise ? "wr-rise" : "wr-a") + " " + Math.round(it.at);
        if (!holder || next !== key) {
          key = next;
          holder = make("g", { class: it.rise ? "wr-rise" : "wr-a" });
          holder.style.setProperty("--d", Math.round(it.at) + "ms");
          parent.append(holder);
        }
        holder.append(n);
      }
    };
    svg.replaceChildren();
    fill(svg, page.items);
  }

  // ---- out on a canvas ----

  const eased = (p) => 1 - Math.pow(1 - p, 3);

  function roundedRect(path, it) {
    const radius = { x: Math.min(it.r, it.w / 2), y: Math.min(it.r, it.h / 2) };
    if (path.roundRect) path.roundRect(it.x, it.y, it.w, it.h, [radius]);
    else path.rect(it.x, it.y, it.w, it.h);
  }

  function fillAndStroke(ctx, path, look) {
    if (look.fill !== "none") {
      ctx.fillStyle = look.fill;
      ctx.fill(path);
    }
    if (look.stroke && look.stroke !== "none") {
      ctx.strokeStyle = look.stroke;
      ctx.lineWidth = look.sw == null ? 1 : look.sw;
      ctx.lineCap = look.cap || "butt";
      ctx.lineJoin = look.join || "miter";
      ctx.setLineDash(look.dash ? look.dash.split(" ").map(Number) : []);
      ctx.stroke(path);
    }
  }

  // Draws a page whole when t is null, else a timed() page as it is t milliseconds in. alpha fades it all.
  function paint(ctx, page, t, logo, alpha) {
    const whole = t == null;
    const all = alpha == null ? 1 : alpha;
    ctx.save();
    ctx.globalAlpha = all;
    ctx.fillStyle = page.bg;
    ctx.fillRect(0, 0, page.W, page.H);
    ctx.scale(page.W / page.vw, page.H / page.vh);
    ctx.miterLimit = 4;
    const col = (v) => (v === CUR ? page.fg : v);
    const each = (items, inherited, a) => {
      for (const it of items) {
        let now = a, lift = 0;
        if (!whole && it.at != null) {
          const q = clamp((t - it.at) / (it.rise ? RISE_MS : FADE_MS), 0, 1);
          now *= q;
          if (it.rise) lift = 6 * (1 - eased(q));
        }
        if (now <= 0) continue;
        if (it.o != null) now *= it.o;
        const look = Object.assign({}, inherited);
        for (const k of ["fill", "stroke", "sw", "dash", "cap", "join"]) if (it[k] != null) look[k] = col(it[k]);
        ctx.save();
        ctx.translate(0, lift);
        ctx.globalAlpha = now;
        if (it.k === "g") {
          ctx.translate(it.tx || 0, it.ty || 0);
          ctx.scale(it.s == null ? 1 : it.s, it.s == null ? 1 : it.s);
          each(it.items, look, now);
        } else if (it.k === "text") {
          ctx.fillStyle = look.fill;
          ctx.font = it.w + " " + it.size + "px " + FAM[it.f];
          ctx.textAlign = it.a === "middle" ? "center" : it.a === "end" ? "right" : "left";
          if ("letterSpacing" in ctx) ctx.letterSpacing = (it.ls || 0) + "px";
          ctx.fillText(it.s, it.x, it.y);
        } else if (it.k === "logo") {
          ctx.globalAlpha = now * 0.8;
          if (logo) ctx.drawImage(logo, it.x, it.y, it.w, it.w);
        } else {
          let path = new Path2D(it.k === "path" ? it.d : undefined);
          if (it.k === "rect") roundedRect(path, it);
          else if (it.k === "circle") path.arc(it.x, it.y, it.r, 0, 2 * Math.PI);
          else if (it.k === "ellipse") path.ellipse(it.x, it.y, it.rx, it.ry, 0, 0, 2 * Math.PI);
          fillAndStroke(ctx, path, look);
        }
        ctx.restore();
      }
    };
    each(page.items, { fill: page.fg }, all);
    ctx.restore();
  }

  window.Garret.wrappedCards = { draw, PAIRS, FAM, screen, wide, dom, timed, svgString, paint };
})();

"use strict";
/* ---------- models ---------- */
let mBy = "cost", mCut = "project", pCut = "model";
const tokens = (r) => r.fresh + r.save + r.cache + r.out, MEASURE = { cost: ["Cost", (r) => r.cost, money, axMoney], n: ["Requests", (r) => r.n, whole, axCount], tok: ["Tokens", tokens, short, short] };
const add = (rs, f) => rs.reduce((a, r) => a + f(r), 0), hitRate = (rs) => { const c = add(rs, (r) => r.cache), t = c + add(rs, (r) => r.fresh + r.save); return t ? c / t * 100 : 0; };
const perSlot = (rs, f) => { const s = slots(), v = new Array(s.n).fill(0); for (const r of rs) v[s.at(r.x)] += f(r); return v; };
const whoName = (x) => WHO.find((w) => w[0] === x)[1], groupBy = (rs, key) => { const k = new Map(); for (const r of rs) k.set(key(r), (k.get(key(r)) || []).concat(r)); return [...k]; };
const mname = (m) => { const s = el("span", "mname"); s.append(el("i", "m-" + m), FAM[m]); return s; };
// null when no request was recorded for the chat or subagent.
const costOf = (c) => c.req.length ? c.cost : null;
// One bar per row, split by model. All bars share one scale. The note is a second, quieter line.
function cut(rs, key, label, f, fmt, open, note) {
  const rows = groupBy(rs, key).map(([x, l]) => [x, l, add(l, f)]).sort((a, b) => b[2] - a[2]), all = add(rs, f);
  const more = rows.slice(8), out = rows.slice(0, 8).map(([x, l, v]) => {
    const b = el(open ? "button" : "div", "brow"), bar = el("span", "bars"); for (const m in FAM) { const n = add(l.filter((r) => r.m === m), f); if (n) { const i = el("i", "m-" + m); i.style.width = n / rows[0][2] * 100 + "%"; i.title = FAM[m] + ": " + fmt(n); bar.append(i); } }
    const t = el("span", "tr", label(x)); t.title = label(x); if (note) t.append(el("small", "tr", note(x))); b.append(t, bar, el("span", "r", fmt(v)), el("span", "r mu", Math.round(v / all * 100) + "%")); if (open) b.onclick = () => open(x, b); return b;
  });
  if (more.length) out.push(el("p", "mu also", `and ${more.length} more, ${fmt(add(more, (r) => r[2]))} together`)); return out;
}
const chatPanel = (c, b) => { closePanel(); show(c); opener = b; };
function modelsPage() {
  const g = el("div", "page"), head = el("div", "top"), all = PROJ.flatMap((p) => p.req), s = slots(), { shift } = period(), rs = all.filter((r) => r.x >= s.from && r.x < s.to), prev = s.from >= shift ? all.filter((r) => r.x >= s.from - shift && r.x < s.to - shift) : [];
  head.append(el("h1", "", "Models"), periodPick()); g.append(head); $("models").replaceChildren(g); if (!rs.length) return g.append(el("p", "foot", "No model was used in this period. Pick another period."));
  const cells = el("div", "cells five"), n = add(rs, (r) => r.n), cost = add(rs, (r) => r.cost), per = perSlot(rs, (r) => r.n), ins = perSlot(rs, (r) => r.fresh + r.save + r.cache);
  const cell = (name, big, note, v, fmt) => { const c = el("div", "cell"); c.append(el("h3", "", name), bigNum(big, note), area(v, fmt, fmt, name + " over time", 44, true)); cells.append(c); };
  cell("Cost at API prices", money(cost), change(cost, add(prev, (r) => r.cost)), perSlot(rs, (r) => r.cost), money);
  cell("Requests to models", whole(n), money(cost / n) + " each", per, whole);
  cell("Tokens", short(add(rs, tokens)), short(add(rs, (r) => r.out)) + " written by models", perSlot(rs, tokens), short);
  cell("Reused from cache", hitRate(rs).toFixed(0) + "%", "of what models read", perSlot(rs, (r) => r.cache).map((v, i) => ins[i] ? v / ins[i] * 100 : null), (v) => v.toFixed(0) + "%");
  cell("Average reply time", secs(add(rs, (r) => r.ms) / n), "per request", perSlot(rs, (r) => r.ms).map((v, i) => per[i] ? v / per[i] : null), secs);
  const [mn, f, fmt, axis] = MEASURE[mBy], by = {}, leg = el("div", "leg"); for (const m in FAM) { const l = rs.filter((r) => r.m === m), x = el("span"); by[m] = perSlot(l, f); x.append(el("i", "m-" + m), `${FAM[m]}, ${Math.round(add(l, f) / add(rs, f) * 100)}%`); leg.append(x); }
  const over = pane(mn + " over time", [columns(by, fmt, axis, mn + " over time, by model", 216), leg], { side: pickSeg("Measure", Object.entries(MEASURE).map(([k, v]) => [k, v[0]]), mBy, (v) => { mBy = v; }) });
  const where = pane("Where it went", mCut === "project" ? cut(rs, (r) => r.p, (p) => p.name, f, fmt, (p) => location.hash = "project/" + encodeURIComponent(p.slug)) : mCut === "chat" ? cut(rs, (r) => r.c, (c) => c.name, f, fmt, chatPanel, (c) => c.p.name) : cut(rs, (r) => r.who, whoName, f, fmt), { side: pickSeg("Split by", [["project", "Project"], ["chat", "Chat"], ["who", "What it was for"]], mCut, (v) => { mCut = v; }) });
  const two = el("div", "split even"), tb = el("div", "tablebox"), t = el("table"), th = el("tr"), hd = el("thead"), bd = el("tbody"); two.append(over, where);
  for (const [x, c] of [["Model", ""], ["Cost", "r"], ["Requests", "r"], ["Each request", "r opt"], ["Tokens read", "r opt"], ["Tokens written", "r opt"], ["From cache", "r"], ["Reply time", "r opt"]]) th.append(el("th", c, x)); hd.append(th);
  for (const m in FAM) { const l = rs.filter((r) => r.m === m); if (!l.length) continue; const q = add(l, (r) => r.n), c = add(l, (r) => r.cost), r = el("tr"), d = el("td"), b = el("button"); b.append(mname(m)); d.append(b); r.onclick = () => { closePanel(); modelPanel(m, l); opener = b; }; r.append(d, el("td", "r", money(c)), el("td", "r", whole(q)), el("td", "r opt", "$" + (c / q).toFixed(3)), el("td", "r opt", short(add(l, (z) => z.fresh + z.save + z.cache))), el("td", "r opt", short(add(l, (z) => z.out))), el("td", "r", hitRate(l).toFixed(0) + "%"), el("td", "r opt", secs(add(l, (z) => z.ms) / q))); bd.append(r); }
  t.append(hd, bd); tb.append(t); g.append(pane("Totals", [cells], { cls: "flush" }), two, pane("Each model", [tb], { cls: "flush", note: "Pick one for its details", mt: true }), el("p", "foot", "Cost is what this use would cost at API prices. Cowork does not report its model, so it is not counted here."));
}
function modelPanel(m, l) {
  const q = add(l, (r) => r.n), c = add(l, (r) => r.cost);
  const { key } = period(), when = PRESETS[key] && key !== "all" ? PRESETS[key][0] : PERIOD().replace(/^./, (x) => x.toUpperCase());
  openPanel(FAM[m], [when, "Effort: " + (groupBy(l.filter((r) => r.effort), (r) => r.effort).sort((a, b) => b[1].length - a[1].length)[0] || ["not recorded"])[0]], (b) => {
    const part = (title, key, label, fn) => { const rows = groupBy(l, key).map(([x, z]) => [x, add(z, (r) => r.cost)]).sort((x, y) => y[1] - x[1]); b.append(el("h3", "", title)); for (const [x, v] of rows.slice(0, 6)) { const i = item(b, "", label(x), v, fn && (() => fn(x)), rows[0][1]); i.lastChild.textContent = money(v); i.querySelector(".b").className = "b mb m-" + m; } rest(b, rows.length - 6); };
    facts(b, [[money(c), "Cost"], [whole(q), "Requests"], [secs(add(l, (r) => r.ms) / q), "Reply time"]]); b.append(el("h3", "", "Cost over time"), columns({ [m]: perSlot(l, (r) => r.cost) }, money, axMoney, FAM[m] + " cost over time", 110));
    b.append(el("h3", "", "Tokens")); for (const [x, k] of [["Reused from cache", "cache"], ["Saved to cache", "save"], ["Read new", "fresh"], ["Written", "out"]]) item(b, "", x, short(add(l, (r) => r[k])));
    part("Cost by project", (r) => r.p, (p) => p.name, (p) => location.hash = "project/" + encodeURIComponent(p.slug)); part("Cost by chat", (r) => r.c, (c) => c.name, (c) => show(c)); part("Cost by what it was for", (r) => r.who, whoName);
  });
}

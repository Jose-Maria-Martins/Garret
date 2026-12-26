"use strict";
function filesPage() {
  const g = pageTop("Files", periodPick()), st = STEPS.filter((s) => s.f && inSpan(s)), sh = STEPS.filter((s) => s.k === "shell" && inSpan(s)), files1 = groupBy(st, (s) => s.file).map(([q, l]) => ({ q, l, f: l[0].f, w: l.filter((s) => s.k === "w").length, last: l[l.length - 1] })), wrote = files1.filter((x) => x.w).length, SORT = { used: (a, b) => b.n - a.n, last: (a, b) => a.t - b.t, name: (a, b) => a.f.name.localeCompare(b.f.name) };
  g.append(cellsPane("Totals", [["Files touched", whole(files1.length), PERIOD()], ["Changed by an agent", whole(wrote), whole(add(files1, (x) => x.w)) + " writes"], ["Only read", whole(files1.length - wrote), "never written"], ["Commands run", whole(sh.length), sh.filter((s) => s.fail).length + " failed"]])); const low = el("div", "split");
  const folders = groupBy(files1, (x) => x.f).map(([f, l]) => ({ f, l: l.sort((a, b) => b.l.length - a.l.length), n: add(l, (x) => x.l.length), w: add(l, (x) => x.w), t: Math.min(...l.map((x) => stepAgo(x.last))) })).sort(SORT[fSort]), top = Math.max(1, ...folders.map((x) => x.n));
  const rows = folders.map((o) => { const w = el("div", "dir"), h = el("button", "dirh"), n = el("span", "g"), id = o.f.id; n.append(el("span", "tr blk", o.f.name), el("small", "tr blk", o.f.p.name)); const bn = el("span", "bn opt"); bn.append(barOf(o.n, top, o.w ? "w" : "r"), el("span", "num", o.n)); h.append(icon("down"), el("i", "mk " + (o.w ? "w" : "r")), n, bn, el("span", "r mu", plural(o.l.length, "file")), el("span", "r mu opt", ago(o.t)));
    const fill = () => { const b = el("div", "dirb"); for (const x of o.l.slice(0, 20)) { const r = el("div", "rule"); const t = el("span", "g tr"); t.append(el("code", "", x.q.name)); r.append(el("i", "mk " + (x.w ? "w" : "r")), t, el("span", "mu", x.w ? `written ${x.w}, read ${x.l.length - x.w}` : `read ${x.l.length}`), el("span", "mu r", ago(stepAgo(x.last)))); b.append(r); } rest(b, o.l.length - 20); return b; };
    h.setAttribute("aria-expanded", String(fOpen.has(id))); w.append(h); if (fOpen.has(id)) w.append(fill()); h.onclick = () => { const on = !fOpen.has(id); on ? fOpen.add(id) : fOpen.delete(id); h.setAttribute("aria-expanded", String(on)); on ? w.append(fill()) : w.lastChild.remove(); }; return w; });
  const side = el("div", "stack"), cm = groupBy(sh, (s) => s.prog).sort((a, b) => b[1].length - a[1].length), box = el("div"); for (const [x, l] of cm.slice(0, 12)) { const bad = l.filter((s) => s.fail).length, i = item(box, "shell", x, l.length, () => { closePanel(); openPanel(x, [plural(l.length, "run") + " " + PERIOD()], (p) => { p.append(el("h3", "", "What it ran")); const q = groupBy(l, (s) => s.text).sort((a, b) => b[1].length - a[1].length); for (const [t, z] of q.slice(0, 40)) item(p, "shell", t, z.length, null, q[0][1].length); rest(p, q.length - 40); }); }, cm[0][1].length); if (bad) i.querySelector(".tr").append(el("span", "fail", "  " + bad + " failed")); }
  low.append(pane("Folders", rows.length ? limited("files", rows, 14, "folders") : [el("p", "mu pad", "No file was touched in this period.")], { cls: "flush", side: pickSeg("Sort by", [["used", "Most used"], ["last", "Latest"], ["name", "Name"]], fSort, (v) => { fSort = v; }) }), side); side.append(pane("Commands", cm.length ? [...box.children] : [el("p", "mu", "No command ran in this period.")], { cls: "list" }), changedPane()); g.append(low);
}
// Files that changed on disk with no write by an agent behind them: a command did it, or you did.
function changedPane() {
  const l = CHANGED.filter((x) => inSpan({ t: tmin(x.last) })).sort((a, b) => b.last - a.last);
  const rows = limited("changed", l, 12, "files").map((x) => {
    if (x instanceof Node) return x;
    const r = el("div", "rule"), t = el("span", "g"), h = HOME.exec(slashes(x.path)), path = h ? "~" + slashes(x.path).slice(h[1].length) : x.path;
    t.append(el("code", "", path)); t.title = path; r.append(t, el("span", "r mu", (x.n > 1 ? x.n + " times, " : "") + ago(Math.max(0, (NOW - x.last) / 60000)))); return r;
  });
  return pane("Changed by commands", l.length ? rows : [el("p", "mu", "No such change in this period.")], { cls: "list" });
}

"use strict";
// The count in the sidebar and the list on Home are about now: always the last 7 days, whatever the period.
const openFound = () => FOUND.filter((f) => !cleared.has(f.id) && f.t >= (HOURS - 168) * 60);
/* ---------- worth a look ---------- */
let kindPick = "all";
function foundPanel(f) {
  const [k, name, why, how] = RULES[f.rule], done = cleared.has(f.id);
  openPanel(name, [f.c.name + ", " + f.c.p.name, `${dayName(dayOf(f.t))} at ${clock(f.t)}`], (b) => {
    const p = el("p", "say", why); p.prepend(flagMark(f), " "); b.append(p, el("h3", "", f.rule === "free" ? "First step of the chat" : "What it did")); for (const l of bundle(f.hits)) { const r = stepRow(l, false, f.said.get(l[0])); r.querySelector(".flagb").remove(); b.append(r); }
    const a = f.hits[0].a; if (a && a.real) b.append(el("h3", "", "What you had asked"), el("p", "full", a.full));
    const i = a ? a.steps.indexOf(f.hits[0]) : 0, prev = !a ? [] : a.steps.slice(Math.max(0, i - 3), i); if (prev.length) { b.append(el("h3", "", "Just before")); for (const l of bundle(prev)) b.append(stepRow(l)); }
    const w = el("div", "acts"), ok = el("button", "btn" + (done ? "" : " go"), done ? "Put it back" : "Looks fine"), go1 = el("button", "btn", "Open the chat"); ok.onclick = () => markFine(f, !done, ok); go1.onclick = () => openChatPage(f.c); w.append(ok, go1); b.append(w, el("h3", "", "How Garret decides"), el("p", "say mt0", how + ". It only points, it never blocks an agent."));
  });
}
function foundRow(f, small) {
  const [k, name] = RULES[f.rule], r = el("button", "found"), t = el("span", "g"), n = el("span", "fn", name), L = bundle(f.hits); if (["delete", "retry", "reread", "server"].includes(f.rule) && f.hits.length > 1) n.append(el("span", "mu", "  " + f.hits.length + " times"));
  t.append(n); if (small) t.append(el("small", "tr", f.c.name)); else { const ev = el("span", "ev"); for (const l of L.slice(0, 3)) ev.append(stepText(l, f.said.get(l[0]))); t.append(ev); }
  r.append(flagMark(f), t); if (!small) { const w = el("span", "opt fw"); w.append(el("span", "tr blk", f.c.name), el("small", "tr blk", f.c.p.name)); r.append(w); } r.append(el("span", "mu r", small ? ago(stepAgo({ t: f.t })) : clock(f.t))); r.onclick = () => { closePanel(); foundPanel(f); opener = r; }; return r;
}
function lookPage() {
  const g = pageTop("Worth a look", periodPick()), all = FOUND.filter((f) => inSpan(f)), open = all.filter((f) => !cleared.has(f.id)), done = all.filter((f) => cleared.has(f.id)), of = (k) => open.filter((f) => RULES[f.rule][0] === k);
  g.append(el("p", "lead", open.length ? `${plural(open.length, "thing")} ${PERIOD()} you may want to check. Garret only points at them, it never blocks an agent.` : `Nothing to check ${PERIOD()}. New finds show up here by themselves.`));
  const two1 = el("div", "split"), list = kindPick === "done" ? done : kindPick === "all" ? open : of(kindPick), body = []; let day = -1;
  for (const f of list) { if (dayOf(f.t) !== day) { day = dayOf(f.t); body.push(el("h3", "day", dayName(day))); } body.push(foundRow(f)); }
  if (!list.length) body.push(el("p", "mu pad", kindPick === "done" ? "Nothing marked as fine yet." : "Nothing of this kind."));
  const seg1 = pickSeg("Kind", [["all", "All " + open.length], ...Object.keys(KIND).map((k) => [k, KIND[k][0] + " " + of(k).length]), ["done", "Fine " + done.length]], kindPick, (v) => { kindPick = v; });
  const rules = Object.entries(RULES).map(([id, [k, name, , how]]) => { const n = open.filter((f) => f.rule === id).length, r = el("div", "rule" + (n ? "" : " none")), t = el("span", "g", name); t.append(el("small", "", how)); r.append(t, el("span", "r", n || "None")); return r; });
  two1.append(pane("Found", body, { cls: "list", side: seg1 }), pane("What Garret looks for", rules, { cls: "list", note: "Rules, not a score" })); g.append(two1);
}
// The page changes only when the recorder has stored the mark.
async function markFine(f, fine, button) {
  button.disabled = true;
  try {
    const r = await fetch("/looks/" + encodeURIComponent(f.id) + "?fine=" + (fine ? 1 : 0), { method: "POST" });
    if (r.status !== 204) throw new Error(String(r.status));
  } catch (e) {
    button.disabled = false; button.textContent = "Could not save, try again";
    return;
  }
  if (fine) { cleared.add(f.id); REPLY.cleared.push(f.id); } else { cleared.delete(f.id); REPLY.cleared = REPLY.cleared.filter((x) => x !== f.id); }
  route();
}

"use strict";
// Agents Wrapped: a weekly recap told as full-screen story cards.
// Every value from the API is put into the page with textContent, never innerHTML.
// The cards are drawn by wrapped-cards.js; the one place that builds markup is its SVG export string.
// Nothing here talks to any server except this one. The user's own song is only an object URL in memory.

(function () {
  const G = window.Garret;
  const el = G.el;
  const cards = G.wrappedCards;
  const root = () => G.$("view-wrapped");

  const num = (n) => Math.round(Number(n) || 0).toLocaleString("en-US");

  const FONT_FILES = [
    ["Instrument Serif", "/fonts/instrument-serif.woff2", "400"],
    ["Geist", "/fonts/geist.woff2", "100 900"],
    ["Geist Mono", "/fonts/geist-mono.woff2", "100 900"],
  ];

  const TRACKS = {
    night: { file: "/music/night.ogg", name: "Midnight Drive", bpm: 0 },
    builder: { file: "/music/builder.ogg", name: "Slampe", bpm: 114 },
    quirky: { file: "/music/quirky.ogg", name: "Glitch Stairs", bpm: 100 },
  };

  const VIDEO_TIP = "For a hit song on Instagram, save it silent and add the song with Instagram's music sticker.";
  const CREDITS = "Music: Midnight Drive by congusbongus, Slampe and Glitch Stairs by Fupi. All CC0, from OpenGameArt.";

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
  ];

  function loadShare() {
    const s = { projects: false, titles: false };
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
  const SHOW_ALL = { projects: true, titles: true };
  const screenShare = () => (G.pres ? loadShare() : SHOW_ALL);

  // ---- names ----

  // A chat started without a folder goes by its title, so it needs both settings.
  const named = (p, s) => s.projects && (!p.chat || s.titles);

  // The names the cards print. A hidden project has one letter, this week's projects first and then the
  // week before's, so it keeps the letter on both sides of a card.
  function namer(share) {
    const keys = [];
    const key = (p) => (p.chat ? "c|" : "f|") + p.folder;
    for (const p of (data.projects || []).concat((data.before && data.before.projects) || [])) if (!keys.includes(key(p))) keys.push(key(p));
    return (p) => {
      if (named(p, share)) return p.folder || "(unknown folder)";
      const i = keys.indexOf(key(p));
      return "Project " + (i < 26 ? String.fromCharCode(65 + i) : String(i + 1));
    };
  }

  const scene = (id, share) => cards.draw(id, data, { name: namer(share) });

  // The cards measure their text, so the fonts have to be there first.
  let fontsP = null;
  function ensureFonts() {
    if (!fontsP) {
      const list = ['400 100px "Instrument Serif"', "400 100px Geist", "600 100px Geist", '400 100px "Geist Mono"', '700 100px "Geist Mono"'];
      fontsP = Promise.all(list.map((f) => document.fonts.load(f, "Aa0 ↑→…"))).then(() => {}, () => { /* fall back to system fonts */ });
    }
    return fontsP;
  }

  // ---- files ----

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

  // The last card's two buttons. While the video records, the status and Cancel take their place.
  function actionsDom() {
    const box = el("div", "wr-actions");
    const mk = (label, on) => {
      const b = el("button", "wr-pill", label);
      b.type = "button";
      b.addEventListener("click", (e) => { e.stopPropagation(); on(b); });
      return b;
    };
    const vid = mk("Save the video", () => recordVideo());
    vid.title = VIDEO_TIP;
    const again = mk("Replay", () => { closeMenu(); goTo(0); story.paused = false; syncPause(); });
    const msg = el("span", "wr-recmsg", "");
    msg.setAttribute("role", "status");
    const cancel = mk("Cancel", () => { if (story && story.rec) story.rec.cancel(); });
    cancel.classList.add("wr-ghost");
    const share = mk("Share the video", () => { if (story && story.video) shareFile(story.video); });
    box.append(vid, again, msg, cancel, share);
    story.ui = { vid, again, msg, cancel, share };
    syncVideoUi();
    return box;
  }

  function syncVideoUi() {
    const ui = story && story.ui;
    if (!ui) return;
    const rec = !!story.rec, video = story.video;
    ui.vid.hidden = rec;
    ui.again.hidden = rec;
    ui.msg.hidden = !rec;
    ui.cancel.hidden = !rec;
    ui.share.hidden = rec || !(video && canShare(video));
  }

  function showCard() {
    const old = story.cardEl;
    const id = story.ids[story.idx];
    const card = scene(id, screenShare());
    const rootEl = el("div", "wr-card");
    rootEl.style.background = card.bg;
    rootEl.style.color = card.fg;
    const art = G.svg("svg", { role: "img", "aria-label": card.head.map((h) => h.s).join(" ") });
    art.setAttribute("class", "wr-svg");
    cards.dom(art, card);
    rootEl.append(art);
    story.ui = null;
    if (id === "ending") rootEl.append(actionsDom());
    story.cardEl = rootEl;
    if (old) old.replaceWith(rootEl);
    else story.stage.prepend(rootEl);
    if (reduced()) rootEl.classList.add("wr-go");
    else requestAnimationFrame(() => requestAnimationFrame(() => { if (story && story.cardEl === rootEl) rootEl.classList.add("wr-go"); }));
    // The top bar and progress take the card's text colour.
    story.top.style.color = card.fg;
    story.segs.forEach((s, i) => { s.style.setProperty("--f", i < story.idx ? "1" : "0"); });
  }

  function goTo(i) {
    if (!story || story.rec) return;
    story.idx = Math.max(0, Math.min(story.ids.length - 1, i));
    story.elapsed = 0;
    showCard();
  }

  const next = () => { if (story && story.idx < story.ids.length - 1) goTo(story.idx + 1); };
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

  // The stage is 9:16, or the whole screen on a phone. The card fills it, centred, in its own colour.
  function sizeStage() {
    if (!story) return;
    const W = window.innerWidth, H = window.innerHeight;
    let w, h;
    if (W <= 600) { w = W; h = H; } else { h = Math.min(H, (W * 16) / 9); w = (h * 9) / 16; }
    const k = Math.min(w / 360, h / 640), st = story.stage.style;
    st.width = w + "px";
    st.height = h + "px";
    st.setProperty("--u", Math.min(h / 100, w / 56.25) + "px");
    // Where a scene unit is, for what lies over the drawing.
    st.setProperty("--k", k + "px");
    st.setProperty("--x", (w - 360 * k) / 2 + "px");
    st.setProperty("--y", (h - 640 * k) / 2 + "px");
  }

  function tick(now) {
    if (!story) return;
    const dt = Math.min(100, now - story.last);
    story.last = now;
    const lastCard = story.idx === story.ids.length - 1;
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

  // Pictures and video always follow the share settings.
  function exportPage(id, mode) {
    const card = scene(id, loadShare());
    return mode === "wide" ? cards.wide(card) : cards.screen(card);
  }

  // Makes the card picture. Returns { blob, page, name }.
  async function renderCard(id, mode) {
    await ensureFonts();
    const page = exportPage(id, mode);
    const assets = await exportAssets();
    const canvas = document.createElement("canvas");
    canvas.width = page.W;
    canvas.height = page.H;
    const ctx = canvas.getContext("2d");
    let done = false;
    if (PNG_VIA_SVG) {
      try {
        const svg = cards.svgString(page, FONT_FILES.map(([name, , weight]) => [name, assets.fonts[name], weight]), assets.logoUri);
        const url = URL.createObjectURL(new Blob([svg], { type: "image/svg+xml" }));
        try {
          const img = new Image();
          await new Promise((ok, no) => { img.onload = ok; img.onerror = no; img.src = url; });
          ctx.drawImage(img, 0, 0, page.W, page.H);
          done = true;
        } finally {
          URL.revokeObjectURL(url);
        }
      } catch (e) { /* draw it straight onto the canvas instead */ }
    }
    if (!done) cards.paint(ctx, page, null, assets.logoImg);
    const blob = await new Promise((ok) => canvas.toBlob(ok, "image/png"));
    if (!blob) throw new Error("no image");
    return { blob, page, name: "agents-wrapped-" + data.week + "-" + id + (mode === "wide" ? "-wide" : "") + ".png" };
  }

  async function saveCard(mode) {
    if (!story) return;
    const id = story.ids[story.idx];
    toast("Making the picture…");
    try {
      const r = await renderCard(id, mode);
      download(r.blob, r.name);
      toast("Saved " + r.page.W + " × " + r.page.H + " picture.");
    } catch (e) {
      toast("Could not save the picture.");
    }
  }

  async function shareCard() {
    const S = story;
    if (!S) return;
    if (S.rec) { toast("Wait for the video to finish."); return; }
    const id = S.ids[S.idx];
    await withPause(S, async () => {
      toast("Making the picture…");
      let r;
      try {
        r = await renderCard(id, "story");
      } catch (e) {
        toast("Could not make the picture.");
        return;
      }
      if (story !== S) return;
      S.toast.hidden = true;
      await shareFile(fileFor(r.blob, r.name));
    });
  }

  async function copyCard() {
    if (!story) return;
    const png = renderCard(story.ids[story.idx], "story").then((r) => r.blob);
    try {
      await navigator.clipboard.write([new ClipboardItem({ "image/png": png })]);
      toast("Copied. Paste it anywhere.");
    } catch (e) {
      toast("Could not copy the picture.");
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
      // The whole story, each card as it builds up.
      const share = loadShare();
      const finals = S.ids.map((id) => cards.screen(scene(id, share)));
      const moving = finals.map((page) => cards.timed(page));
      const W = 1080, H = 1920, PER = 3000, FADE = 200, total = finals.length * PER;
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
          const i = Math.min(finals.length - 1, Math.floor(el_ / PER));
          const t = el_ - i * PER;
          ctx.clearRect(0, 0, W, H);
          if (i > 0 && t < FADE) {
            cards.paint(ctx, finals[i - 1], null, assets.logoImg);
            cards.paint(ctx, moving[i], t, assets.logoImg, t / FADE);
          } else cards.paint(ctx, moving[i], t, assets.logoImg);
          if (story === S && story.rec && story.ui) story.ui.msg.textContent = "Recording… " + Math.floor(el_ / 1000) + " of " + total / 1000 + " s. Keep this tab in front.";
          rafId = requestAnimationFrame(loop);
        };
        rafId = requestAnimationFrame(loop);
      });
      cancelAnimationFrame(rafId);
      if (!cancelled) cards.paint(ctx, finals[finals.length - 1], null, assets.logoImg);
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

  async function openStory(from) {
    if (story || !data) return;
    await ensureFonts();
    if (story || !data || !(data.cards || []).length) return;
    begin(data.cards.slice(), from);
  }

  function begin(ids, returnTo) {
    const overlay = el("div", "wr-overlay");
    overlay.setAttribute("role", "dialog");
    overlay.setAttribute("aria-modal", "true");
    overlay.setAttribute("aria-label", "Agents Wrapped story");
    const stage = el("div", "wr-stage");
    const top = el("div", "wr-top");
    const prog = el("div", "wr-prog");
    const segs = ids.map(() => {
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
      overlay, stage, top, segs, toast: toastEl, file, ids, idx: 0, elapsed: 0,
      paused: false, holding: false, rec: null, menu: null, cardEl: null, ui: null, video: null, raf: 0, last: performance.now(),
      music: { track: "", audio: null, own: "", actx: null, src: null }, returnTo,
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
    window.addEventListener("resize", sizeStage);
    sizeStage();
    showCard();
    syncPause();
    closeBtn.focus();
    S.last = performance.now();
    S.raf = requestAnimationFrame(tick);
  }

  function closeStory() {
    if (!story) return;
    const S = story;
    if (S.rec) S.rec.cancel();
    cancelAnimationFrame(S.raf);
    document.removeEventListener("keydown", onKey, true);
    document.removeEventListener("keyup", onKey, true);
    window.removeEventListener("resize", sizeStage);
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
    button.textContent = "One moment…";
    button.disabled = true;
    try {
      const d = await G.api("/api/rewind?week=" + encodeURIComponent(week));
      if (my !== seq) return;
      data = d;
      if (data.moves >= 1) {
        await openStory(button);
        button.textContent = "Play";
      } else button.textContent = "Nothing recorded this week";
    } catch (e) {
      button.textContent = "Could not load the story, try again";
    } finally {
      button.disabled = false;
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

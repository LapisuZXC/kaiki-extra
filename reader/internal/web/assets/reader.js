"use strict";
// A place is a paragraph number, never a DOM offset: Jiten Reader
// rewrites the paragraphs, and their lines move while it does.
const root = document.documentElement, body = document.body;
const text = document.getElementById("text"), end = document.getElementById("end");
const nav = document.getElementById("contents"), finish = document.getElementById("finish");
const num = (name) => Number(body.dataset[name]);
const item = num("item"), last = num("last");
const look = { mode: root.dataset.mode, space: +root.dataset.space, size: +root.dataset.size, reading: root.dataset.reading };

// One name per tab, kept through its pages: its own moves never collide.
const tab = sessionStorage.tab ||= crypto.randomUUID();
let rev = num("rev"), order = 0, unsaved = false;

let page = 0, percent = 0;
let anchor = { para: 0, off: 0 }; // the first paragraph to begin on this page, and pages past it

const vertical = () => look.mode === "v";
const stride = () => (vertical() ? innerHeight : innerWidth);
const start = () => { const r = text.getBoundingClientRect(); return vertical() ? r.top : r.left; };
function pageOf(el) {
  const r = el.getClientRects()[0];
  return r ? Math.max(0, Math.floor(((vertical() ? r.top : r.left) - start() + 2) / stride())) : 0;
}
const pages = () => (body.classList.contains("picture") ? 1 : pageOf(end) + 1);

function show(n) {
  page = Math.min(Math.max(n, 0), pages() - 1);
  text.style.transform = vertical() ? `translateY(${-page * innerHeight}px)` : `translateX(${-page * innerWidth}px)`;
  const done = (num("before") + num("chars") * (page + 1) / pages()) / num("total");
  document.querySelector("#bar i").style.width = 100 * done + "%";
  percent = Math.min(100, Math.round(100 * done));
  document.getElementById("percent").dataset.t = Math.round(100 * done) + " %   " + (page + 1) + " / " + pages();
}

function remember() {
  let best = null;
  for (const el of text.querySelectorAll("[data-p]")) {
    const at = pageOf(el);
    if (at > page) break;
    if (!best || at > best.at) best = { el, at };
  }
  anchor = best ? { para: +best.el.dataset.p, off: page - best.at } : { para: 0, off: page };
  save();
}

const put = (path, value) => fetch(path, { method: "PUT", keepalive: true,
  headers: { "Content-Type": "application/json" }, body: JSON.stringify(value) });
const sendLook = () => put("/look", look).catch(() => hint("The reader does not answer: this look is not saved"));

let saving;
function save() {
  // A reload comes back here, whatever another tab does to the saved place.
  history.replaceState({ para: anchor.para }, "", location.pathname);
  unsaved = true;
  clearTimeout(saving);
  saving = setTimeout(send, 250);
}
async function send() {
  clearTimeout(saving);
  if (!unsaved) return;
  unsaved = false;
  order = Math.max(order + 1, Date.now());
  try {
    const r = await put(`/b/${body.dataset.book}/place`, { chapter: item, para: anchor.para, percent, rev, tab, order });
    if (r.status === 409) {
      rev = (await r.json()).rev;
      hint("This book went on in another tab. Turn a page to read on here instead.", 9000);
    } else if (r.ok) rev = Math.max(rev, (await r.json()).rev);
    else throw new Error(r.status);
  } catch {
    hint("The reader does not answer: the place is not saved yet");
    unsaved = true; // goes with the next page
  }
}

function settle() { // the lines moved: stay with the text being read
  const el = text.querySelector(`[data-p="${anchor.para}"]`);
  show((el ? pageOf(el) : 0) + anchor.off);
}

// The middle of the footer is where Jiten Reader puts its button, so the keys
// show for a moment and leave.
let hiding;
function hint(s, time = 4000) {
  const keys = document.getElementById("keys");
  if (s) keys.dataset.t = s;
  keys.classList.add("on");
  clearTimeout(hiding);
  hiding = setTimeout(() => keys.classList.remove("on"), time);
}

function apply() {
  root.dataset.mode = look.mode; root.dataset.space = look.space; root.dataset.reading = look.reading;
  root.style.setProperty("--size", look.size + "px");
  hint(
    `Space next   ${vertical() ? "H horizontal" : "V vertical"}   T contents   S shelf   F furigana: ${look.reading}   [ ] spacing ${look.space}/5   + − size   ? keys`);
  anchor.off = 0; // a page is another piece of text now
  settle();
}
function change() { apply(); sendLook(); } // at once: the next page is drawn from it

async function leave(to) { await send(); location.href = to; }
// ?p says the reader came here on purpose, so the page saves its place at once.
function go(n, para = 0) {
  if (n > last) return ending(true);
  if (n >= 0) return leave(`${n}?p=${para}`);
}
function turn(by) {
  if (page + by < 0) return go(item - 1, "end");
  if (page + by >= pages()) return go(item + 1);
  show(page + by); remember();
}

function ending(open) {
  finish.hidden = !open;
  if (open) finish.querySelector("a").focus(); else document.activeElement.blur();
}
function contents(open) {
  nav.hidden = !open;
  if (open) focusOn(nav.querySelector(".now a") || nav.querySelector("a"));
}
function focusOn(a) { if (a) { a.focus({ preventScroll: true }); a.scrollIntoView({ inline: "center", block: "center" }); } }
function choose(by) {
  const all = [...(finish.hidden ? nav : finish).querySelectorAll("a")];
  focusOn(all[Math.min(all.length - 1, Math.max(0, all.indexOf(document.activeElement) + by))]);
}

addEventListener("keydown", (e) => {
  if (e.ctrlKey || e.altKey || e.metaKey || e.target.matches?.("input, textarea, select, [contenteditable]")) return;
  const next = vertical() ? "ArrowLeft" : "ArrowRight", back = vertical() ? "ArrowRight" : "ArrowLeft";
  // Codes, not letters: the keys work under a Russian layout and mozc too.
  const open = {
    KeyT: () => contents(false), Escape: () => contents(false),
    KeyJ: () => choose(1), ArrowDown: () => choose(1), KeyK: () => choose(-1), ArrowUp: () => choose(-1),
    [next]: () => choose(1), [back]: () => choose(-1),
  };
  const grow = (by) => () => { look.size = Math.min(48, Math.max(14, look.size + by)); change(); };
  const spread = (by) => () => { look.space = Math.min(5, Math.max(1, look.space + by)); change(); };
  const closed = {
    Space: () => turn(e.shiftKey ? -1 : 1), PageDown: () => turn(1), PageUp: () => turn(-1),
    [next]: () => turn(1), [back]: () => turn(-1), ArrowDown: () => turn(1), ArrowUp: () => turn(-1),
    KeyV: () => { look.mode = "v"; apply(); }, KeyH: () => { look.mode = "h"; apply(); },
    KeyT: () => contents(true), KeyS: () => leave("/"),
    KeyF: () => { look.reading = { show: "hover", hover: "hide", hide: "show" }[look.reading]; change(); },
    Slash: () => hint(),
    BracketLeft: spread(-1), BracketRight: spread(1),
    Equal: grow(2), NumpadAdd: grow(2), Minus: grow(-2), NumpadSubtract: grow(-2),
  };
  const ended = {
    Space: () => leave(document.activeElement.closest("#finish a")?.href || "/"),
    Escape: () => ending(false), PageUp: () => ending(false),
    ArrowDown: () => choose(1), KeyJ: () => choose(1), ArrowUp: () => choose(-1), KeyK: () => choose(-1),
  };
  const act = (!finish.hidden ? ended : nav.hidden ? closed : open)[e.code];
  if (act) { e.preventDefault(); act(); }
});

let wheeled = 0;
addEventListener("wheel", (e) => {
  if (e.ctrlKey || !nav.hidden || !finish.hidden || !e.target.closest("#text, footer, body")) return;
  if (e.target !== body && e.target !== root && !text.contains(e.target)) return; // the dictionary scrolls itself
  if (e.timeStamp - wheeled < 250 || Math.abs(e.deltaY) < 4) return;
  wheeled = e.timeStamp;
  turn(e.deltaY > 0 ? 1 : -1);
}, { passive: true });
addEventListener("pagehide", () => { send(); });

// The theme, live, while the page is seen: a hidden tab keeps no server awake.
let events;
function listen() {
  events?.close(); events = null;
  if (document.hidden) return;
  events = new EventSource("/events");
  events.onmessage = (e) => {
    const { variant, ...colours } = JSON.parse(e.data);
    root.style.colorScheme = variant;
    for (const [k, v] of Object.entries(colours)) root.style.setProperty("--" + k, v);
  };
}
document.addEventListener("visibilitychange", listen);
listen();
addEventListener("resize", settle);
new MutationObserver(() => requestAnimationFrame(settle)).observe(text, { childList: true, subtree: true });

document.fonts.ready.then(() => {
  const p = new URLSearchParams(location.search).get("p");
  if (p !== "end") anchor.para = Number(p ?? history.state?.para ?? num("para")) || 0;
  apply();
  if (p === "end") show(pages() - 1);
  // A tab the browser brought back has no ?p and moves nothing.
  if (p !== null) remember();
});

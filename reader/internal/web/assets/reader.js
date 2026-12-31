"use strict";
// A place is a paragraph number, never a DOM offset: Jiten Reader
// rewrites the paragraphs, and their lines move while it does.
const root = document.documentElement, body = document.body;
const text = document.getElementById("text"), end = document.getElementById("end");
const nav = document.getElementById("contents"), finish = document.getElementById("finish");
const num = (name) => Number(body.dataset[name]);
const item = num("item"), last = num("last");
const look = { mode: root.dataset.mode, space: +root.dataset.space, size: +root.dataset.size, reading: root.dataset.reading };

// A page hands its name to the next one in the tab, so that its own moves never
// collide. The name is taken out at once: a duplicated tab gets another.
const tab = sessionStorage.tab || crypto.randomUUID();
delete sessionStorage.tab;
// The clock may have been set back since the last move, so the count goes on.
let rev = num("rev"), order = num("order"), unsaved = false;

for (const p of text.querySelectorAll("p[data-p]")) if (!p.textContent.trim() && !p.querySelector("img, svg")) p.classList.add("blank");

let page = 0, percent = 0;
// The first paragraph to begin on this page, or the one that runs on through it
// and how far: a part of its length, because a look changes how many pages it has.
let anchor = { para: 0, part: 0 };
let atEnd = false; // came from the next chapter: the last page, wherever it moves

const vertical = () => look.mode === "v";
const stride = () => (vertical() ? innerHeight : innerWidth);
const start = () => { const r = text.getBoundingClientRect(); return vertical() ? r.top : r.left; };
function pageOf(el) {
  const r = el.getClientRects()[0];
  return r ? Math.max(0, Math.floor(((vertical() ? r.top : r.left) - start() + 2) / stride())) : 0;
}
// Where a paragraph begins and over how many pages it runs; without one, the chapter.
function span(el) {
  if (!el) return { from: 0, count: pages() };
  const rects = el.getClientRects(), from = pageOf(el);
  if (!rects.length) return { from, count: 1 };
  const r = rects[rects.length - 1];
  return { from, count: Math.max(1, Math.floor(((vertical() ? r.top : r.left) - start() + 2) / stride()) - from + 1) };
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
  const { from, count } = span(best?.el);
  anchor = { para: best ? +best.el.dataset.p : 0, part: Math.min(0.9999, (page - from) / count) };
  save();
}

const put = (path, value) => fetch(path, { method: "PUT", keepalive: true,
  headers: { "Content-Type": "application/json" }, body: JSON.stringify(value) });
const sendLook = () => put("/look", look).catch(() => hint("The reader does not answer: this look is not saved"));

let saving;
function save() {
  // A reload comes back here, whatever another tab does to the saved place.
  history.replaceState(anchor, "", location.pathname);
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
    const r = await put(`/b/${body.dataset.book}/place`, { chapter: item, ...anchor, percent, rev, tab, order });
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
  const column = (innerWidth - 4 * 64) / 2; // 64: --side
  root.dataset.cols = !vertical() && column >= 26 * look.size ? 2 : 1;
  if (atEnd) { show(pages() - 1); remember(); return; }
  const { from, count } = span(text.querySelector(`[data-p="${anchor.para}"]`));
  show(from + Math.floor(anchor.part * count + 1e-3));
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
    `Space next   ${vertical() ? "H horizontal" : "V vertical"}   T contents   S shelf   O add   F furigana: ${look.reading}   [ ] spacing ${look.space}/5   + − size   ? keys`);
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
  atEnd = false;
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
    KeyV: () => { look.mode = "v"; change(); }, KeyH: () => { look.mode = "h"; change(); },
    KeyT: () => contents(true), KeyS: () => leave("/"), KeyO: () => pick(),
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
  if (!act) return;
  e.preventDefault();
  if (finish.hidden || !e.repeat) act(); // a held key must not run into the next volume
});

let wheeled = 0;
addEventListener("wheel", (e) => {
  if (e.ctrlKey || !nav.hidden || !finish.hidden || !e.target.closest("#text, footer, body")) return;
  if (e.target !== body && e.target !== root && !text.contains(e.target)) return; // the dictionary scrolls itself
  if (e.timeStamp - wheeled < 250 || Math.abs(e.deltaY) < 4) return;
  wheeled = e.timeStamp;
  turn(e.deltaY > 0 ? 1 : -1);
}, { passive: true });
addEventListener("pagehide", () => {
  send();
  sessionStorage.tab = tab;
  sessionStorage.left = Date.now();
});
text.addEventListener("load", settle, true); // a picture has its size only now

addEventListener("resize", settle);
new MutationObserver(() => requestAnimationFrame(settle)).observe(text, { childList: true, subtree: true });

document.fonts.ready.then(() => {
  const p = new URLSearchParams(location.search).get("p");
  const saved = { para: num("para"), part: num("part") };
  if (p === "end") atEnd = true;
  else if (p === null) anchor = history.state ?? saved;
  else anchor = p === "saved" ? saved : { para: Number(p) || 0, part: 0 };
  apply();
  // The reader came here just now, by a link or with Back. A tab the browser
  // brought back at its start did not, and moves nothing.
  const back = performance.getEntriesByType("navigation")[0]?.type === "back_forward" && Date.now() - sessionStorage.left < 5000;
  if (p !== null || back) remember();
});

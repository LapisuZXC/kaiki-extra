"use strict";
const root = document.documentElement, text = document.getElementById("text");
const calm = matchMedia("(prefers-reduced-motion: reduce)");
const shown = new Map(); // id of a line → its text and paragraph
let now = null, first = true;

function go(id, how = "smooth") {
  shown.get(now)?.p.classList.remove("now");
  now = shown.has(id) ? id : null;
  const at = shown.get(now)?.p;
  if (!at) return;
  at.classList.add("now");
  at.scrollIntoView({ block: "center", behavior: calm.matches ? "instant" : how });
}

// A line that stays keeps its paragraph: the dictionary has marked its words.
function show(all) {
  const ids = [...shown.keys()], before = ids.indexOf(now), stay = new Set(all.map((l) => l.id));
  for (const id of ids) if (!stay.has(id)) { shown.get(id).p.remove(); shown.delete(id); }
  let fresh = false;
  for (const l of all) {
    if (shown.has(l.id)) continue;
    const p = document.createElement("p");
    p.dataset.p = l.id; // what Jiten Reader waits for
    p.textContent = l.text;
    if (!first) p.classList.add("new");
    p.addEventListener("click", () => { if (now !== l.id) go(l.id); });
    text.append(p);
    shown.set(l.id, { text: l.text, p });
    fresh = true;
  }
  document.getElementById("none").hidden = shown.size > 0;
  const left = [...shown.keys()];
  if (fresh) go(left.at(-1), first ? "instant" : "smooth");
  else if (!shown.has(now)) go(left[Math.min(before, left.length - 1)]);
  first = false;
}

// Only while it is seen: a hidden tab keeps no server awake.
let coming;
function follow() {
  coming?.close(); coming = null;
  if (document.hidden) return;
  coming = new EventSource("/lines/events");
  coming.onmessage = (e) => show(JSON.parse(e.data));
}
document.addEventListener("visibilitychange", follow);
follow();

const send = (method, path, body) => fetch(path, { method, headers: { "Content-Type": "application/json" }, body });
const step = (by) => {
  const ids = [...shown.keys()];
  if (ids.length) go(ids[Math.min(ids.length - 1, Math.max(0, ids.indexOf(now) + by))]);
};
const grow = (by) => {
  const { mode, space, reading } = root.dataset, size = Math.min(48, Math.max(14, +root.dataset.size + by));
  root.dataset.size = size;
  root.style.setProperty("--size", size + "px");
  shown.get(now)?.p.scrollIntoView({ block: "center" });
  send("PUT", "/look", JSON.stringify({ mode, space: +space, size, reading }));
};
addEventListener("keydown", (e) => {
  if (e.ctrlKey || e.altKey || e.metaKey) return;
  const act = {
    KeyJ: () => step(1), ArrowDown: () => step(1), KeyK: () => step(-1), ArrowUp: () => step(-1),
    KeyC: () => now && navigator.clipboard.writeText(shown.get(now).text),
    KeyX: () => (e.shiftKey ? send("DELETE", "/lines") : now && send("DELETE", "/lines/" + now)),
    KeyS: () => { location.href = "/"; },
    Equal: () => grow(2), NumpadAdd: () => grow(2), Minus: () => grow(-2), NumpadSubtract: () => grow(-2),
  }[e.code];
  if (!act) return;
  e.preventDefault();
  act();
});

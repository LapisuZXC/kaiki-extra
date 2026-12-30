"use strict";
const links = [...document.querySelectorAll("a.book")];
(document.querySelector(".last") || links[0])?.focus();
addEventListener("keydown", (e) => {
  if (e.ctrlKey || e.altKey || e.metaKey) return;
  const by = { ArrowDown: 1, KeyJ: 1, ArrowUp: -1, KeyK: -1 }[e.code];
  if (!by || !links.length) return;
  e.preventDefault();
  const to = links[Math.min(links.length - 1, Math.max(0, links.indexOf(document.activeElement) + by))];
  to.focus({ preventScroll: true });
  to.scrollIntoView({ block: "center" });
});
document.getElementById("copy")?.addEventListener("click", async (e) => {
  await navigator.clipboard.writeText(document.getElementById("rule").textContent);
  e.target.textContent = "Copied";
});

let events;
function listen() {
  events?.close(); events = null;
  if (document.hidden) return;
  events = new EventSource("/events");
  events.onmessage = (e) => {
    const { variant, ...colours } = JSON.parse(e.data);
    document.documentElement.style.colorScheme = variant;
    for (const [k, v] of Object.entries(colours)) document.documentElement.style.setProperty("--" + k, v);
  };
}
document.addEventListener("visibilitychange", listen);
listen();

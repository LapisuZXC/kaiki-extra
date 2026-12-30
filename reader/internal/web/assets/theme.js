"use strict";
// The theme, live, while the page is seen: a hidden tab keeps no server awake.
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

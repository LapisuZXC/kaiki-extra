"use strict";
// Books come in by a drop anywhere on the page or by the file dialog.
const drop = document.createElement("div"), chooser = document.createElement("input");
drop.id = "drop"; drop.hidden = true;
chooser.type = "file"; chooser.accept = ".epub,application/epub+zip"; chooser.multiple = true; chooser.hidden = true;
document.body.append(drop, chooser);

let clearing;
function tell(text, time) {
  clearTimeout(clearing);
  drop.dataset.t = text; drop.hidden = false;
  if (time) clearing = setTimeout(() => { drop.hidden = true; }, time);
}
function pick() { chooser.value = ""; chooser.click(); }

async function add(files) {
  const books = files.filter((f) => /\.epub$/i.test(f.name)), failed = [];
  if (!books.length) return tell("Only .epub files can be added", 4000);
  let id;
  for (const [i, f] of books.entries()) {
    tell(books.length > 1 ? `Adding ${i + 1} of ${books.length}` : "Adding");
    try {
      const r = await fetch("/books?name=" + encodeURIComponent(f.name), { method: "POST", headers: { "Content-Type": "application/epub+zip" }, body: f });
      if (r.ok) id = (await r.json()).id;
      else failed.push(`${f.name}: ${(await r.text()).trim()}`);
    } catch { failed.push(`${f.name}: it could not be read, or the reader does not answer`); }
  }
  if (failed.length) { tell(failed.join("\n"), 9000); await new Promise((ok) => setTimeout(ok, id ? 4000 : 0)); }
  if (id) location.href = books.length > 1 ? "/" : "/b/" + id;
}
chooser.addEventListener("change", () => add([...chooser.files]));

const files = (e) => e.dataTransfer?.types.includes("Files");
addEventListener("dragover", (e) => {
  if (!files(e)) return;
  e.preventDefault(); // else the browser leaves the page for the file
  e.dataTransfer.dropEffect = "copy";
  tell("Drop to add to your books", 400); // dragover repeats while the file is here
});
addEventListener("drop", (e) => {
  if (!files(e)) return;
  e.preventDefault();
  add([...e.dataTransfer.files]);
});

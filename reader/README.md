# kaiki-reader

Reads Japanese light novels (`.epub`) in Firefox, for people who learn the
language. The text is real text, so the [Jiten Reader](https://jiten.moe)
extension can mark and explain its words. The colours follow the active KaikiDE
theme, Jiten's popup included; without KaikiDE the reader has its own.
A theme may bring colours for reading (`reading` in its `theme.json`); for any
other one the reader makes the palette's colours strong enough for small strokes.

## Install

It comes with the Japanese pack:

```sh
bash <(curl -fsSL https://raw.githubusercontent.com/LapisuZXC/kaiki-extra/main/install.sh) jp
```

The same command updates it. The reader alone, without the pack: `makepkg -si` in
this folder.

Then open <http://localhost:4747/setup> once: it has the steps for Jiten Reader
and the rule to paste into it. That extension sends the text you see to
jiten.moe; the reader itself opens no connection to the network.

## Use

`kaiki-reader` opens the last book where you left it, `kaiki-reader FILE.epub`
that book. If a window already shows the reader, `kaiki-reader` goes to it, on any
workspace. You can also drop `.epub` files on the page or choose them with `O`.
The library is the folder `~/Books`: files you put there appear on the
shelf, and a book opened from elsewhere is copied there. Another folder goes into
`~/.config/kaiki-reader/config.json`: `{"books": "~/Novels"}`. The page may write
to `~/Books` only; for another folder run `systemctl --user edit kaiki-reader` and
add `[Service]` and `ReadWritePaths=%h/Novels`.

| Key | |
|---|---|
| `Space`, arrows, wheel | next page; `Shift + Space` back |
| `V` / `H` | vertical / horizontal text |
| `T` | contents |
| `S` | shelf |
| `O` | add books from files |
| `F` | furigana: shown, under the mouse, hidden |
| `[` `]` | spacing, 5 steps |
| `+` `-` | size |
| `?` | shows the keys |

### Lines from outside the books

<http://localhost:4747/lines> shows single texts, the newest in the middle, for the
same dictionary. `kaiki-reader --lines` opens it in a window of its own;
`kaiki-reader --add-line` first puts the text on its input there. The screen OCR of
the Japanese pack does that. `J` and `K` move, `C` copies a line, `X` removes it,
`Shift + X` removes all. The last 200 are kept, in
`~/.local/state/kaiki-reader/lines.json`.

At the end of a volume the next one is offered when its number is certain: from
the book's own data, or from titles like 物語 2. If yours do not say, put the
series into a folder of its own and a number into the file names.

## How it works

- **Start and end.** systemd holds the address and starts the server for the
  first page. Five minutes after the last visible page the server ends.
- **Files.** Places and settings are in `~/.local/state/kaiki-reader/state.json`.
  A book is known by its content, so it may be renamed and moved inside the folder.
- **Who may read.** The address answers this user only: the reader asks the kernel
  who holds the other end of a connection. Other websites cannot read or change
  anything; a link from one can only show a page.
- **Books are not trusted.** Scripts and foreign links are dropped, nothing is
  unpacked to disk, the size is bounded, and the server can write nothing but its
  own state and `~/Books`.
- **Not read:** books with copy protection. Only one logged-in user at a time can
  have port 4747.

## Work on it

`go test ./...`; the tests make their own small books. No book belongs in the
repository.

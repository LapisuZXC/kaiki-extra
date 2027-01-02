# kaiu

怪雨, strange rain: a screen for your terminal in the manner of `cmatrix`. Short,
odd phrases fall in columns. Every few minutes an eye shows where they pass;
mostly it stays a glimpse, at times it opens whole and crumbles.

```sh
kaiu
```

Any key ends it.

| Option | What it does |
|---|---|
| `--eye on\|off\|theme` | The eye |
| `--phrases on\|off\|theme` | Phrases, or random characters |
| `--lang en\|ru` | Language of the phrases; by default that of your system, English if it has none here |
| `--every SECONDS` | Time between two eyes, about; 150 by default |
| `--speed N` | Tempo; 1 by default |

With [KaikiDE](https://github.com/LapisuZXC/KaikiDE) the rain has the colours of
the active theme and changes with it at once. `theme`, the default, leaves the
eye and the phrases to the theme: they are there when it allows `oddities`, as
Yomi does. Without KaikiDE they are on, in the colours of Yomi.

The same names in `~/.config/kaiu/config.json` set your own defaults:

```json
{"eye": "on", "phrases": "theme", "every": 60}
```

The eye needs a window of 80×24 or more, and a terminal with 24-bit colour.

## Install

`makepkg -si` in this folder.

## Phrases in another language

Add `internal/words/<language>.txt`, one phrase a line, at least 60. Write new ones
instead of translating: what is odd in one language is flat in another. Lower
case, no threats and no orders, nothing that looks like a message of the system,
and no gender for the reader. About a quarter should fit 22 characters, for small
windows. `phrase > another` says the second one the next time the first comes up.

## Work on it

`go test ./...`. The eye (`internal/rain/eyes.txt`) is the one of KaikiDE's
launcher, drawn once for each size; `#` is its white, a dot its black.

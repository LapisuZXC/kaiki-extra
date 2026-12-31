# kaiki-jp: Japanese input, fonts, screen OCR and readers

An add-on pack for [KaikiDE](https://github.com/LapisuZXC/KaikiDE) newer than 0.4.0
(pack format version 2, a plugin with `api: 2`).

```sh
bash <(curl -fsSL https://raw.githubusercontent.com/LapisuZXC/kaiki-extra/main/install.sh) jp
```

It shows the plan, asks once, and installs the packages, the reader and the pack.
The same command updates. `mcomix` is left to you, as it comes from the AUR.

## What it brings

| Part | File | Result |
|---|---|---|
| Hyprland | `wm/hypr/user.d/jp.lua` → `~/.config/hypr/user.d/jp.lua` | `XMODIFIERS=@im=fcitx`, `QT_IM_MODULE=fcitx`; `fcitx5 -d` at session start; three OCR binds and one for the reader |
| Plugin | `plugins/screen-ocr/` → `~/.config/kaiki/plugins/screen-ocr/` | a window with what was read, settings |
| OCR script | `config/kaiki-ocr/ocr.sh` → `~/.config/kaiki-ocr/ocr.sh` | what the binds and the plugin run |
| fcitx5 starter | `config/fcitx5/{profile,config}` → `~/.config/fcitx5/` | one group with `keyboard-us` and `mozc`; `SHIFT + ALT`, KaikiDE's key for all input languages, switches to Mozc and back; fcitx5's own `Ctrl + Space` is off |
| Packages | `packages/pkg_user.lst`, `packages/pkg_aur.lst` | listed with the command to install them; KaikiDE never installs packages itself |

`GTK_IM_MODULE` stays unset on purpose: GTK 3/4 apps use the Wayland text-input
protocol, as fcitx5 recommends.

### Packages

| From | Packages | For |
|---|---|---|
| `extra` (`packages/pkg_user.lst`) | `fcitx5-im` (a group: `fcitx5`, `fcitx5-configtool`, `fcitx5-gtk`, `fcitx5-qt`), `fcitx5-mozc` | input |
| `extra` (`packages/pkg_user.lst`) | `noto-fonts-cjk` | fonts |
| `extra` (`packages/pkg_user.lst`) | `tesseract`, `tesseract-data-jpn`, `tesseract-data-jpn_vert` | screen OCR |
| `extra` (`packages/pkg_user.lst`) | `jq` | the OCR history and settings |
| this repository, [`reader/`](../../reader/README.md) | `kaiki-reader` | light novels (`.epub`) |
| AUR (`packages/pkg_aur.lst`) | `mcomix` | manga and comics |
| KaikiDE's base, already installed | `grim`, `slurp`, `wl-clipboard`, `libnotify` (`notify-send`) | used by the OCR binds |

mcomix gets no config from this pack. Until 0.4.0 the pack listed `foliate`; an
installed one stays, and kaiki-reader does not need it.

`install.sh` installs them, but for the AUR one. `kaiki pack apply` alone only lists
them.

Until the packages are installed the session is not broken: the binds and the
fcitx5 autostart raise a notification that names the missing program.

### Keys

| Keys | Action |
|---|---|
| `SUPER + J` | OCR a screen area, horizontal text (`tesseract -l jpn --psm 6`) |
| `SUPER + SHIFT + J` | OCR a screen area in the other direction: vertical text (`tesseract -l jpn_vert --psm 5`) |
| `SUPER + CTRL + J` | The window with what was read |
| `SUPER + B` | The last light novel, where you left it |

Select the area; the recognized text goes to the clipboard and onto the page of
lines, with the spaces and line breaks tesseract adds removed. A
cancelled selection or an empty result leaves the clipboard as it was. The binds
show in the keybind reference (`SUPER + /`) under "Japanese", with the mark 日本.

### Light novels

`kaiki-reader` shows `.epub` files in Firefox, where the Jiten Reader extension
marks and explains the words. The command above builds it and opens `.epub` files
with it.

Once, follow <http://localhost:4747/setup> to set up Jiten Reader. Put books into
`~/Books`; more is in [its README](../../reader/README.md). The screen OCR stays
for manga, games and pictures.

### The page of lines

What `SUPER + J` reads appears in a Firefox window, the newest line in the middle,
where Jiten Reader marks and explains the words as in a book. Put the window beside
a game: while you can see it, the keyboard stays with the game. When you cannot,
`SUPER + J` goes to it, or opens it.

Jiten Reader sends the lines you see to jiten.moe. Settings → **Parts** → Screen
OCR → **Show on the page of lines** turns the page off; the text then comes in a
notification and stays on your machine.

### The window with what was read

`SUPER + CTRL + J` opens it, the newest text first. In it
`Enter` or a click copies a text again. Settings → **Parts** → Screen OCR has:

- **Language:** Japanese, or Japanese and English (needs `tesseract-data-eng`).
- **Vertical text:** swaps the two directions, for manga and novels.
- **Texts kept:** 10 to 200.

The texts are kept in `~/.local/state/kaiki-ocr/history.jsonl`, readable only by
you. **Clear** in the window empties it; removing the pack leaves it. The page of
lines keeps its own 200 lines: `X` removes one there, `Shift + X` all.

`kaiki plugin disable screen-ocr` takes the window and its key away.
`SUPER + J` keeps working: it runs the script itself.

If you have your own `SUPER + J` bind, both actions run on one key press: remove
one of the two binds.

## Good to know

- **Apply before the first fcitx5 start, or with fcitx5 stopped.** fcitx5
  rewrites `profile` when it exits, so a running fcitx5 would overwrite the
  starter file.
- **An existing `~/.config/fcitx5` is left alone.** If it holds files of your
  own, the plan says `Would skip config/fcitx5` and the rest of the pack still
  applies. `--replace-config=fcitx5` replaces them and keeps each as
  `<file>.kaiki-backup`.
- **Your own `hyprland.lua`** does not load `user.d/*.lua`; the plan says so and
  the KaikiDE docs ("A Hyprland file per pack") show the loader to add.
- **Language menu.** Once fcitx5 runs, `kaiki lang` and the bar's language
  button list Mozc next to your keyboard layouts. Other layouts stay in
  Hyprland's `kb_layout`; the pack does not set it.
- **Chromium and Electron apps** running natively on Wayland take input
  from fcitx5 only with `--enable-wayland-ime` (see
  [Using Fcitx 5 on Wayland](https://fcitx-im.org/wiki/Using_Fcitx_5_on_Wayland));
  the pack does not change their flags.
- **Log out and in** after applying: the environment variables and the fcitx5
  autostart take effect at session start.
- The fcitx5 candidate window is not themed yet.

## Removing it

`kaiki deploy rollback` right after the apply removes everything it wrote.
Later, delete `~/.config/hypr/user.d/jp.lua` and, if you want, `~/.config/fcitx5`
and the packages.

## Sources and licenses

Everything in this pack was written for it; nothing is bundled from elsewhere.
`config/fcitx5/profile` and `config/fcitx5/config` follow the file format fcitx5
itself writes ([fcitx5 configuration](https://fcitx-im.org/wiki/Configtool_(Fcitx_5))).
The packages are installed from the Arch repositories and the AUR under their
own licenses and are not redistributed here.

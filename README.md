# kaiki-extra

Add-on packs and plugins for [KaikiDE](https://github.com/LapisuZXC/KaikiDE).
They are not part of a clean install; take what you want. Fan themes live in
[kaiki-theme-extra](https://github.com/LapisuZXC/kaiki-theme-extra).

```sh
bash <(curl -fsSL https://raw.githubusercontent.com/LapisuZXC/kaiki-extra/main/install.sh) <name>
```

This one command installs a pack with its packages and programs. It shows what it
will do and asks once; the same command updates. From a checkout: `./install.sh
<name>`, with `--dry-run` to only look.

| Pack | `<name>` | What it brings |
|---|---|---|
| [kaiki-jp](packs/jp/README.md) | `jp` | Japanese input (fcitx5 + Mozc), CJK fonts, readers, and screen OCR with a history |
| [kaiki-nvim](packs/nvim/README.md) | `nvim` | LazyVim config that follows the KaikiDE theme |

`kaiki pack apply` prints its plan and asks before writing; `--dry-run` only
prints the plan. A config directory that already holds your own files is skipped.
`kaiki pack disable <name>` switches an installed pack off, `kaiki pack remove
<name>` takes it away.

## Programs

A pack carries no programs, so ours are packages of their own, built from this
checkout with `makepkg`. `install.sh` does that for the programs of
a pack; `kaiu` belongs to none: `makepkg -si` in its folder.

| Program | What it does |
|---|---|
| [kaiki-ocr](ocr/README.md) | The Japanese text of a picture, without furigana and without a network |
| [kaiki-reader](reader/README.md) | Light novels (`.epub`) in Firefox, with Jiten Reader and the colours of the theme |
| [kaiu](kaiu/README.md) | Strange rain in the terminal: odd phrases fall, and at times an eye shows in them |

## Dependencies

`install.sh` installs these. `kaiki pack apply --pack=<name>
https://github.com/LapisuZXC/kaiki-extra` alone writes only the pack's files and
lists the packages.

| Pack | KaikiDE | Packages of its own | From KaikiDE's base |
|---|---|---|---|
| `jp` | newer than 0.4.0 (plugin `api: 2`) | `fcitx5-im`, `fcitx5-mozc`, `jq`; AUR: `mcomix`; built from this repository: [`kaiki-ocr`](ocr/README.md), [`kaiki-reader`](reader/README.md) | `grim`, `slurp`, `wl-clipboard`, `libnotify`, `noto-fonts-cjk` |
| `nvim` | 0.3 (pack format 2) | `git`, `ripgrep`, `fd`, `lazygit`, `tree-sitter-cli`; at its first start LazyVim downloads its plugins from GitHub | `neovim`, the `neovim` theme target |

The packs do not depend on each other or on a theme repository.

## Layout

Each `packs/<name>/` is one pack with its own `pack.json`
([pack format](https://github.com/LapisuZXC/KaikiDE/blob/main/docs/deploy.md#pack-format),
[plugins](https://github.com/LapisuZXC/KaikiDE/blob/main/docs/plugins.md)) and a
README that records where its files come from and their licenses.

`tests/ocr.sh` runs the OCR script on pictures instead of the screen, in an empty
home. It needs `kaiki-ocr` and `jq`.

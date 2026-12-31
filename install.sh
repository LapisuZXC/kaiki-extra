#!/usr/bin/env bash
# Installs or updates one pack of kaiki-extra with all it needs: its packages,
# our own programs, the pack itself. It asks once.
set -euo pipefail

REPO=https://github.com/LapisuZXC/kaiki-extra
# Programs of this repository that belong to a pack; a pack cannot carry them.
declare -A PROGRAMS=([jp]="ocr reader")

usage() {
	cat <<'USAGE'
Usage: ./install.sh [--yes] [--dry-run] <pack>

Installs or updates a pack (jp, nvim) with its packages and programs.
  --yes      do not ask
  --dry-run  only show what would be done
USAGE
}

die() { echo "install.sh: $*" >&2; exit 1; }
step() { printf '\n\033[1m==> %s\033[0m\n' "$*"; }

# kaiki's list of packages to install by hand; here it is done.
quiet() { sed -E '/^Packages this pack needs/d; /^  (Install from the official repos|AUR \(with your helper\)|Or, from a KaikiDE checkout):/d'; }

yes='' dry='' pack=''
for arg in "$@"; do
	case $arg in
	--yes) yes=1 ;;
	--dry-run) dry=1 ;;
	-h | --help) usage; exit 0 ;;
	-*) usage >&2; exit 2 ;;
	*) [[ -z $pack ]] || { usage >&2; exit 2; }; pack=$arg ;;
	esac
done
[[ $pack =~ ^[a-z0-9-]+$ ]] || { usage >&2; exit 2; }
((EUID != 0)) || die "run it as yourself, not with sudo: it asks for the password when it needs it"
command -v pacman >/dev/null || die "this is for Arch Linux"
command -v kaiki >/dev/null || die "install KaikiDE first: https://github.com/LapisuZXC/KaikiDE"

# From a checkout its own files are used; run straight from the network, a copy
# is kept and brought up to date.
root=$(cd "$(dirname "${BASH_SOURCE[0]}")" 2>/dev/null && pwd) || root=/nowhere
if [[ ! -d $root/packs ]]; then
	root=${XDG_DATA_HOME:-$HOME/.local/share}/kaiki-extra
	if [[ -d $root/.git ]]; then
		git -C "$root" pull --quiet --ff-only || die "cannot update $root"
	else
		git clone --quiet --depth=1 "$REPO" "$root" || die "cannot download $REPO"
	fi
fi
[[ -d $root/packs/$pack ]] || die "no pack $pack; there are: $(cd "$root/packs" && echo *)"

# The names end up on a sudo command line, so only package names pass.
names() {
	[[ -f $1 ]] || return 0
	sed 's/#.*//; s/[[:space:]]//g; /^$/d' "$1" | grep -E '^[a-z0-9@_+][a-z0-9@._+-]*$' || true
}
mapfile -t packages < <(names "$root/packs/$pack/packages/pkg_user.lst")
mapfile -t aur < <(names "$root/packs/$pack/packages/pkg_aur.lst")
read -ra programs <<<"${PROGRAMS[$pack]:-}"

step "This is what the pack $pack changes"
kaiki pack apply --dry-run --pack="$pack" "$root" | quiet
echo
[[ ${#packages[@]} -eq 0 ]] || echo "Arch packages (sudo pacman): ${packages[*]}"
[[ ${#programs[@]} -eq 0 ]] || echo "Our programs, built here: ${programs[*]/#/kaiki-}"
[[ $pack != jp ]] || echo ".epub files will open in kaiki-reader"
[[ -z $dry ]] || exit 0
if [[ -z $yes ]]; then
	[[ -t 0 ]] || die "nobody to ask here: pass --yes"
	read -r -p "Go on? [Y/n] " answer
	[[ ${answer,,} =~ ^(y|yes|)$ ]] || exit 0
fi

if [[ ${#packages[@]} -gt 0 ]]; then
	step "Packages"
	sudo pacman -S --needed --noconfirm "${packages[@]}" ||
		die "pacman failed. Often the system is out of date: run 'sudo pacman -Syu', then this again"
fi

for program in "${programs[@]}"; do
	step "kaiki-$program"
	(cd "$root/$program" && makepkg --syncdeps --install --force --noconfirm) || die "kaiki-$program was not installed"
done

step "The pack"
kaiki pack apply --yes --pack="$pack" "$root" | quiet

if [[ $pack == jp ]]; then
	mkdir -p ~/Books # the reader may write only there, and only if it exists
	xdg-mime default kaiki-reader.desktop application/epub+zip
	# An update brings a new program: the next page starts it.
	systemctl --user daemon-reload
	systemctl --user stop kaiki-reader.service 2>/dev/null || true
	if ! systemctl --user start kaiki-reader.socket kaiki-reader-ipv6.socket 2>/dev/null; then
		die "all is installed, but another program holds port 4747 of the reader. End it, then press SUPER + B"
	fi
fi

step "Done"
[[ ${#aur[@]} -eq 0 ]] || echo "Not installed, from the AUR, if you want it: ${aur[*]}"
if [[ $pack == jp ]]; then
	echo "Put light novels into ~/Books and press SUPER + B. Japanese input starts with your next login."
	if [[ ! -e ${XDG_STATE_HOME:-$HOME/.local/state}/kaiki-reader/state.json ]]; then
		echo "One thing is yours to do, once: Jiten Reader, at http://localhost:4747/setup"
		[[ -z ${WAYLAND_DISPLAY:-} ]] || (setsid firefox http://localhost:4747/setup >/dev/null 2>&1 &)
	fi
fi

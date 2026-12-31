#!/bin/sh
# Screen OCR of the kaiki-jp pack. It is run by the screen-ocr plugin and by the
# keybinds in hypr/user.d/jp.lua:
#
#   ocr.sh read           select an area and read it, lines or columns
#   ocr.sh read other     the same, when the direction was taken wrongly
#   ocr.sh clear          forget what was read
set -u
umask 077

dir=${XDG_STATE_HOME:-$HOME/.local/state}/kaiki-ocr
history=$dir/history.jsonl

# A notification body is markup, and text read off the screen must not become
# links or images in it.
say() {
	notify-send -a kaiki -- "OCR" "$(printf %s "$1" | sed 's/&/\&amp;/g; s/</\&lt;/g; s/>/\&gt;/g')"
}

need() {
	command -v "$1" >/dev/null 2>&1 && return
	say "$1 is not installed, see the kaiki pack apply output"
	exit 0
}

settings() {
	# KaikiDE hands them over; a keybind has to ask.
	if [ -n "${KAIKI_PLUGIN_SETTINGS:-}" ]; then
		printf %s "$KAIKI_PLUGIN_SETTINGS"
	else
		kaiki plugin --json settings screen-ocr 2>/dev/null
	fi | jq -r "$1" 2>/dev/null
}

read_area() {
	for program in jq slurp grim kaiki-ocr wl-copy; do need "$program"; done
	area=$(slurp) || { say "Cancelled, clipboard unchanged"; exit 0; }
	# An empty argument would be one too many.
	text=$(grim -g "$area" - | kaiki-ocr ${1:+--other}) || { say "Could not read, clipboard unchanged"; exit 0; }
	[ -n "$text" ] || { say "No text recognized, clipboard unchanged"; exit 0; }
	printf %s "$text" | wl-copy --type text/plain
	remember "$text"
	# The page of the reader shows it, where a dictionary can mark the words. The
	# notification is for those who have no reader, an old one or no wish for it.
	if [ "$(settings '.page != false')" != false ] && command -v kaiki-reader >/dev/null 2>&1; then
		printf %s "$text" | kaiki-reader --add-line >/dev/null 2>&1 && return
	fi
	say "$text"
}

remember() {
	mkdir -p "$dir"
	keep=$(settings '.history // 50')
	(
		flock 9 # two reads at once would cut each other's lines off
		jq -cn --arg text "$1" '{text: $text, at: (now | floor)}' >>"$history"
		if [ "$(wc -l <"$history")" -gt "${keep:-50}" ]; then
			tail -n "${keep:-50}" "$history" >"$history.new" && mv "$history.new" "$history"
		fi
	) 9>"$dir/lock"
}

case "${1:-}" in
read) read_area "${2:-}" ;;
clear) mkdir -p "$dir" && : >"$history" ;;
*) sed -n '2,/^set/s/^# \{0,1\}//p' "$0" >&2; exit 2 ;;
esac

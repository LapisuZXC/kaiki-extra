#!/bin/sh
# Screen OCR of the kaiki-jp pack. It is run by the screen-ocr plugin and by the
# keybinds in hypr/user.d/jp.lua:
#
#   ocr.sh read           select an area and read it in the usual direction
#   ocr.sh read other     the same in the other direction
#   ocr.sh follow         print the last text for the bar, again after each change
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
	for program in jq slurp grim tesseract wl-copy; do need "$program"; done
	vertical=$(settings '.vertical // false')
	if [ "${1:-}" = other ]; then
		[ "$vertical" = true ] && vertical=false || vertical=true
	fi
	lang=jpn psm=6
	[ "$vertical" = true ] && lang=jpn_vert psm=5
	[ "$(settings '.language // "jpn"')" = jpn+eng ] && lang=$lang+eng
	have=$(tesseract --list-langs 2>/dev/null)
	for one in $(printf %s "$lang" | tr + ' '); do
		printf '%s\n' "$have" | grep -qx "$one" || {
			say "tesseract-data-$one is not installed, see the kaiki pack apply output"
			exit 0
		}
	done

	area=$(slurp) || { say "Cancelled, clipboard unchanged"; exit 0; }
	# Japanese has no spaces between words: those tesseract puts between glyphs
	# and lines go, and only the ones between Latin words stay.
	text=$(grim -g "$area" - | tesseract - - -l "$lang" --psm "$psm" 2>/dev/null |
		jq -Rrs 'gsub("\\s+"; " ") | gsub("(?<=[^!-~]) | (?=[^!-~])"; "") | gsub("^ | $"; "")')
	[ -n "$text" ] || { say "No text recognized, clipboard unchanged"; exit 0; }
	printf %s "$text" | wl-copy --type text/plain
	remember "$text"
	say "$text"
}

remember() {
	mkdir -p "$dir"
	jq -cn --arg text "$1" '{text: $text, at: (now | floor)}' >>"$history"
	keep=$(settings '.history // 50')
	if [ "$(wc -l <"$history")" -gt "${keep:-50}" ]; then
		tail -n "${keep:-50}" "$history" >"$history.new" && mv "$history.new" "$history"
	fi
}

follow() {
	mkdir -p "$dir"
	[ -e "$history" ] || : >"$history"
	# The bar cell is narrow; the tooltip has the whole text.
	tail -n 1 -F "$history" 2>/dev/null | jq -Rc --unbuffered 'fromjson? | .text // ""
		| {text: (if length > 12 then .[:12] + "…" else . end), tooltip: .}'
}

case "${1:-}" in
read) read_area "${2:-}" ;;
follow) follow ;;
# An entry without a text empties the bar cell; the panel does not show it.
clear) mkdir -p "$dir" && printf '{"text":""}\n' >"$history" ;;
*) sed -n '2,/^set/s/^# \{0,1\}//p' "$0" >&2; exit 2 ;;
esac

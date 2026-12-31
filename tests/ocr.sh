#!/bin/bash
# Runs the OCR script of the jp pack with the real kaiki-ocr and jq, on pictures
# instead of the screen, in an empty home.
set -u
here=$(cd "$(dirname "$0")" && pwd)
script=$here/../packs/jp/config/kaiki-ocr/ocr.sh
tmp=$(mktemp -d); trap 'rm -rf "$tmp"' EXIT
mkdir -p "$tmp/bin"
fake() { printf '#!/bin/sh\n%s\n' "$2" >"$tmp/bin/$1"; chmod +x "$tmp/bin/$1"; }
fake slurp '[ -n "${CANCEL:-}" ] && exit 1; echo "0,0 10x10"'
fake grim 'cat "$PICTURE"'
fake wl-copy "cat >$tmp/clip"
fake notify-send "shift 4; printf '%s' \"\$1\" >$tmp/said"
fake kaiki "cat $tmp/settings"
# Never the installed one: it would show these texts on the person's own page.
fake kaiki-reader 'exit 2'
export PATH=$tmp/bin:$PATH HOME=$tmp XDG_STATE_HOME=$tmp/state
unset KAIKI_PLUGIN_SETTINGS
history=$tmp/state/kaiki-ocr/history.jsonl
fails=0
is() { if [ "$2" = "$3" ]; then echo "ok   $1"; else echo "FAIL $1: got '$2', want '$3'"; fails=$((fails + 1)); fi; }
set_to() { printf '{"history":%s}' "$1" >"$tmp/settings"; }

text=何をしているんだ早く逃げろ
set_to 10
for picture in lines columns; do
	PICTURE=$here/$picture.png sh "$script" read
	is "$picture" "$(cat "$tmp/clip")" "$text"
done
PICTURE=$here/furigana.png sh "$script" read
is "furigana is left out" "$(cat "$tmp/clip")" "「起きなさい」と母の声が階段の下から響く。味噌汁の香りもする。"
PICTURE=$here/long.png sh "$script" read
is "a line longer than the model takes" "$(cat "$tmp/clip")" "$(cat "$here/long.txt")"
PICTURE=$here/lines.png sh "$script" read other
[ "$(cat "$tmp/clip")" != "$(cat "$here/long.txt")" ] && is "the other direction runs" ok ok
echo keep >"$tmp/clip"
PICTURE=$here/ocr.sh sh "$script" read
is "a broken picture" "$(cat "$tmp/clip")" keep
PICTURE=$here/lines.png sh "$script" read
is "the notification" "$(cat "$tmp/said")" "$text"
is "the history" "$(tail -n 1 "$history" | jq -r .text)" "$text"
is "only the user reads it" "$(stat -c %a "$history")" 600

set_to 10
PICTURE=$here/markup.png sh "$script" read
case $(cat "$tmp/said") in *'<'*) is "markup in a notification" "$(cat "$tmp/said")" "no <" ;; *) is "markup in a notification" ok ok ;; esac

echo keep >"$tmp/clip"
CANCEL=1 sh "$script" read
is "a cancelled selection" "$(cat "$tmp/clip")" keep

for _ in $(seq 12); do PICTURE=$here/lines.png sh "$script" read & reads="${reads:-} $!"; done; wait $reads
PICTURE=$here/lines.png sh "$script" read
is "the history keeps ten" "$(wc -l <"$history")" 10

fake kaiki-reader "[ \"\$1\" = --add-line ] && [ -z \"\${OLD:-}\" ] && cat >$tmp/page"
rm "$tmp/said"
PICTURE=$here/lines.png sh "$script" read
is "the page of lines" "$(cat "$tmp/page")" "$text"
is "no notification beside the page" "$(cat "$tmp/said" 2>/dev/null)" ""
OLD=1 PICTURE=$here/lines.png sh "$script" read
is "a reader without the page" "$(cat "$tmp/said")" "$text"
rm "$tmp/page" "$tmp/said"
printf '{"history":10,"page":false}' >"$tmp/settings"
PICTURE=$here/lines.png sh "$script" read
is "the page is switched off" "$(ls "$tmp/page" 2>/dev/null)$(cat "$tmp/said")" "$text"

sh "$script" clear
is "nothing is left after a clear" "$(wc -c <"$history")" 0
exit "$fails"

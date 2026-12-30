-- KaikiDE Japanese pack (kaiki-jp): fcitx5 input method, screen OCR and the reader.
-- Loaded by the default hyprland.lua from ~/.config/hypr/user.d/ after user.lua.

-- XWayland and Qt apps find fcitx5 through these. GTK_IM_MODULE stays unset on
-- purpose: GTK 3/4 use the Wayland text-input protocol, as fcitx5 recommends.
hl.env("XMODIFIERS", "@im=fcitx")
hl.env("QT_IM_MODULE", "fcitx")

-- The pack only lists its packages; until they are installed nothing here may
-- break the session, so a missing program is reported and nothing else happens.
local function missing(program)
	return [[notify-send -a kaiki "Japanese pack" "]]
		.. program
		.. [[ is not installed, see the kaiki pack apply output"]]
end

hl.on("hyprland.start", function()
	hl.exec_cmd("if command -v fcitx5 >/dev/null 2>&1; then fcitx5 -d; else " .. missing("fcitx5") .. "; fi")
end)

-- The script comes with the pack, and the screen-ocr plugin shows what it read.
-- SUPER + J reads in the direction set there, with SHIFT in the other one.
local function ocr(args)
	return [[sh "${XDG_CONFIG_HOME:-$HOME/.config}/kaiki-ocr/ocr.sh" read]] .. args
end

hl.bind("SUPER + J", hl.dsp.exec_cmd(ocr("")), { description = "[Japanese:日本] OCR area" })
hl.bind("SUPER + SHIFT + J", hl.dsp.exec_cmd(ocr(" other")), { description = "[Japanese:日本] OCR area (other direction, vertical text)" })
hl.bind("SUPER + CTRL + J", hl.dsp.exec_cmd("kaiki ui plugin:screen-ocr"), { description = "[Japanese:日本] OCR history" })

-- The reader is a package of its own, built from kaiki-extra: a pack carries no programs.
hl.bind(
	"SUPER + B",
	hl.dsp.exec_cmd(
		"if command -v kaiki-reader >/dev/null 2>&1; then kaiki-reader; else "
			.. [[notify-send -a kaiki "Japanese pack" "kaiki-reader is not installed: run makepkg -si in the folder reader of kaiki-extra"; fi]]
	),
	{ description = "[Japanese:日本] Light novels: read on" }
)

# kaiki-ocr

Prints the Japanese text of a picture:

```sh
grim -g "$(slurp)" - | kaiki-ocr
```

It finds the direction of the text by itself (`--other` takes the opposite one),
leaves furigana out, and needs no network.

## How it works

- The models of [MeikiOCR](https://github.com/rtr46/meikiocr), made for Japanese
  games, find the lines and read the horizontal ones.
- Lines much thinner than the others are furigana and are left out. Read as text
  of its own, furigana ruins the result.
- `tesseract` reads columns, which it does better than MeikiOCR.

On 35 drawn pictures (five texts; serif, sans, small print, game boxes, columns; with
and without furigana) 2.5 % of the characters were wrong, and 25 % with `tesseract`
alone. Numbers in columns are still read badly.

## Install

It comes with the [Japanese pack](../packs/jp/README.md). Alone: `makepkg -si` in
this folder. That downloads the two models (33 MB) from Hugging Face, at a fixed
version and with a checksum.

## Licenses

The program is MIT; its way of using the models follows MeikiOCR (Apache-2.0, by
rtr46). The models are LGPL-3.0, by rtr46:
[detection](https://huggingface.co/rtr46/meiki.text.detect.v0),
[recognition](https://huggingface.co/rtr46/meiki.txt.recognition.v0).

## Work on it

`go test .` needs no models. To run it without installing, point
`KAIKI_OCR_MODELS` at the folder with the models and `KAIKI_OCR_RUNTIME` at
`libonnxruntime.so`. `../tests/ocr.sh` reads real pictures.

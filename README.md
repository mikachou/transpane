# transpane

A transparent, always-on-top window that you place over any text on screen
(subtitles, images, apps) to translate it with DeepL in one click.

**Status: work in progress.** The OCR and DeepL building blocks are ready;
the GUI (Wails) is next.

## Requirements

- [Tesseract](https://github.com/tesseract-ocr/tesseract) with the
  languages you read (for example `tesseract-ocr-deu` on Debian/Ubuntu).
  On Windows: the UB Mannheim installer.
- A [DeepL API](https://www.deepl.com/pro-api) key (the Free plan is
  enough).
- Linux: an X11 session with a compositor running (on Xfce: Window Manager
  Tweaks → Compositor).

## Configuration

transpane has its own settings file, separate from deepl-cli's:

- Linux: `~/.config/transpane/config.json`
- Windows: `%AppData%\transpane\config.json`

## Try the OCR + translation pipeline without the GUI

```sh
go run ./cmd/transpane-cli -image capture.png -lang deu
go run ./cmd/transpane-cli -image capture.png -translate -target FR
```

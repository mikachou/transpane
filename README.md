# transpane

> **This prototype is no longer developed.** It works on the author's Linux
> desktop (Xfce, X11) and was never tested on Windows. Its successor is
> [Sottovoce](https://github.com/mikachou/sottovoce), a browser extension
> that fits the same need better.

![transpane over a scene of Tears of Steel: the English subtitle is read and translated into French](docs/screenshot.png)

<sub>Screenshot: *Tears of Steel* © Blender Foundation
([mango.blender.org](https://mango.blender.org)), CC BY 3.0.</sub>

A transparent, always-on-top window that you place over any text on screen
(subtitles, images, apps) to translate it with DeepL in one click.

Translate (button or Super+Shift+T, which works while another window has
the focus) captures the area, reads its text with Tesseract and shows
DeepL's translation under the window. The settings window (gear button, or
the language chip) holds the DeepL key (with a Test button showing this
month's usage), the languages, formality, glossary, the OCR language and
the Translate shortcut. The window's position and size are remembered.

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

## Build and run the GUI

Linux needs Go with cgo, GTK 3 and WebKitGTK 4.1 (`webkit2gtk-4.1` on
Arch/Manjaro, `libgtk-3-dev libwebkit2gtk-4.1-dev` on Debian/Ubuntu), and a
running compositor. Use the Makefile:

```sh
make run     # run the GUI (development build)
make         # build bin/transpane (release build)
make cli     # build bin/transpane-cli
make test    # run the tests
make vet     # vet the code (on Linux, the Windows code too)
```

On Linux these targets pass `-tags gtk3`, which Wails needs: without it
Wails builds for GTK4, where the window interior is not transparent (the
program then prints a warning). With plain `go` commands, add the tag
yourself: `go run -tags gtk3 .`.

Captures stay in memory. To keep them for debugging, set
`"debug": {"save_captures": true}` in the config: they are then saved to
`~/.cache/transpane/captures/` (`%LocalAppData%\transpane\captures\` on
Windows).

On Windows: `go run .` (WebView2 is part of Windows 10/11), or `make` if
GNU make is installed.

## Try the OCR + translation pipeline without the GUI

```sh
go run ./cmd/transpane-cli -image capture.png -lang deu
go run ./cmd/transpane-cli -image capture.png -translate -target FR
```

## Licence

[MIT](LICENSE) © 2026 Michael Schuh.

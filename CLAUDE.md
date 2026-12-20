# transpane — notes for Claude

**Development has stopped** (December 2026): the author moved on to
[Sottovoce](https://github.com/mikachou/sottovoce). The repository is kept
as a finished prototype (steps 1–4 done on Xfce; steps 5–6 and the Windows
tests were never done). The mockup link below is private to the author.

This file sums up the decisions made with the author (mikachou) while
designing the app, in a claude.ai conversation you cannot read. Follow it;
when in doubt, ask rather than guess.

## What we are building

A small desktop app that translates text shown on screen (video subtitles,
images, apps that do not allow copy-paste).

- A **transparent window** of which only the **border** and the **title
  bar** are visible. The user places it over the text to translate.
- It is **moved** with the mouse by its title bar and **resized** by its
  edges and corners.
- It stays **always on top**, but can be **minimised to the taskbar** (the
  "panel" on Xfce) to hide it.
- Title bar, left to right: drag handle, title "Capture & Traduction",
  language chip ("DE → FR", opens the settings), **settings** button (gear),
  **Translate** button (capture-frame icon with lines of text, plus the label
  "Traduire"), separator, minimise, close.
- **Translate**: capture the transparent area (without the title bar or the
  borders) → OCR → DeepL call → show the result.
- **Result**: by default a dark panel attached under the window, showing
  "Allemand (détecté) → Français", the OCR/DeepL timings, the recognised text
  in small type, the translation in large type, copy and hide buttons.
- **Settings** (window or modal panel):
  - DeepL: API key (+ a Test button showing this month's usage), source
    language (auto-detect by default), target language, formality (default /
    more formal / less formal, only when the target language supports it),
    glossary, server (auto from the key / free / pro);
  - OCR: OCR language (follows the source language by default),
    preprocessing (subtitles / auto / none);
  - Window: result display mode (panel under the area, tooltip, over the
    text), always on top, copy to clipboard, re-translate when the text
    changes, tray icon, keyboard shortcut for Translate (Super+Shift+T by
    default: Ctrl+Shift+T is taken by browsers and terminals), interface language (see Internationalisation).

The labels quoted above are the French UI text from the mockup; with
internationalisation they become the `fr` translations.

Mockup (private, visible to the author only):
https://claude.ai/artifact/77hcmrQfgrTMfLzEQWc9py — three screens: idle
window, after a capture, settings. Dark theme, blue accent `#5B9DFF`, Inter
font, 2 px border, 8 px corner radius.

## Technical decisions

- **Language: Go.** One binary per OS.
- **GUI: Wails v3** (Go + HTML/CSS in the system WebView). Frameless
  window, transparent background, always on top. Check the current version
  and the v3 docs before writing the GUI: option names (`Frameless`,
  `AlwaysOnTop`, transparent background, Linux translucency,
  `--wails-draggable`) must be confirmed, do not make them up. Plain
  HTML/CSS/JS front end (no framework) unless there is a real need.
  - Pinned to **Wails v3.1.0**. No npm, no bundler, no generated bindings:
    the page imports `/wails/runtime.js` (served by
    `application.BundledAssetFileServer`) and calls Go with
    `Call.ByName("main.App.<Method>", …)`.
  - **Linux builds need `-tags gtk3`** (WebKitGTK 4.1): Wails v3.1 defaults
    to GTK4, whose `setTransparent` is a no-op, so the interior is opaque.
    `gtk_linux.go` logs a warning in a build without the tag.
  - On Linux, Wails ignores `SetTitle` for frameless windows: the panel
    shows the app name (`transpane`), not the translated title.
  - Frameless resizing is done by the Wails JS runtime (5 px edges, corners
    +10 px).
- **Platforms:** Linux first (Xfce, **X11**, xfwm4 with its compositor on),
  Windows 10/11 next. **Wayland is out of scope.** macOS is not targeted.
  **Xfce is the priority**: each step must work there. The author will
  test Windows only at the end of the project, so keep the Windows code
  compiling (`GOOS=windows go vet ./...`) but do not block on it.
- **OCR: the Tesseract command-line tool** (no cgo / gosseract). Done in
  `internal/ocr`.
- **DeepL:** `internal/deepl`, adapted from
  https://github.com/mikachou/deepl-cli (the author's repo, **read-only:
  never write to it**).
- **Configuration: transpane's own.** `internal/config`, a JSON file at
  `os.UserConfigDir()/transpane/config.json`, mode 0600. **Never read or
  write deepl-cli's configuration** (the author does not want them shared).
- Wails uses cgo: build the Windows version on Windows (or in CI), not by
  cross-compiling from Linux.

## Internationalisation (i18n)

The UI is translated from day one. Languages: **English (`en`), French
(`fr`), German (`de`)**; more can be added later by adding one file.

- **No hard-coded UI text**, in HTML, JS or Go: every visible string goes
  through a translation key, from the very first prototype (cheap now,
  costly to retrofit).
- **One source of truth:** locale files `locales/en.json`, `fr.json`,
  `de.json` (flat `"section.key": "text"` maps, `{name}` placeholders),
  embedded in the Go binary with `embed`. The front end gets its messages
  from a bound Go method; Go itself uses them for the tray menu,
  notifications and native dialogs. Keep this lookup in a small
  `internal/i18n` package, free of Wails.
- **English is the reference and the fallback**: a key missing in `fr` or
  `de` shows the English text. Add a test that fails when a locale has
  missing or extra keys compared with `en.json`.
- **Language choice:** `Display.Language` in the config, `"auto"` by
  default (follow the OS: `LANGUAGE` / `LC_ALL` / `LC_MESSAGES` / `LANG` on Linux, the
  user UI language on Windows; anything else → `en`), overridable in the
  settings. Switching language applies at once, without restarting.
- **Errors:** Go returns error codes (the sentinel errors of
  `internal/deepl`, `internal/ocr`…), the UI turns them into translated
  messages. Never show raw English error text to the user except as a
  "details" line.
- **Language names** (DeepL source/target lists, OCR languages): DeepL
  returns English names only, so display them with
  `Intl.DisplayNames([uiLang], {type: "language"})` from their codes.
  Format numbers (usage counter, timings) with `Intl.NumberFormat`.
- German text is often ~30% longer than English: the title bar and
  settings must not break with `de` (test the layout in all three).

## What already exists

| Path | Purpose | State |
|---|---|---|
| `internal/deepl` | DeepL client: `Translate`, `Languages`, `Usage`, `Glossaries`, typed errors (key, quota, 429) | tested (httptest) |
| `internal/ocr` | `Preprocess` (grayscale, upscaling, subtitles mode that keeps only white text), `Run` (tesseract in TSV mode), `FilterWords` (drops low-confidence words/lines), `CleanText` (lines → paragraph, hyphenation), `TesseractLang` (DeepL code → Tesseract pack), `FindTesseract` (PATH, then Windows folders) | tested, including with the real Tesseract |
| `internal/config` | `Load`/`Save`/`Default`/`Path` | tested |
| `cmd/transpane-cli` | dev tool: OCR (+ translation) of an image file, no GUI | — |
| `internal/i18n` + `locales/` | `Load`/`Default`, `Messages` (English fills the gaps), `T`, `Format`, `Resolve` (`auto` → `DetectOS`: first supported `LANGUAGE` entry then `LC_ALL`/`LC_MESSAGES`/`LANG` on Linux, first supported preferred UI language on Windows) | tested, including key/placeholder parity of the locale files |
| `internal/capture` | `Viewport.ToPhysical` (CSS px → physical screen px, edges rounded inwards), `Grab` (clips to the monitors, hides the window ~80 ms when needed: `window.hide_on_capture` = auto / always / never), `Rect`, `SavePNG`; screen layout from Xinerama + `_NET_WM_CM_Sn` compositor check on X11 | tested with fakes (no screen needed) |
| `internal/hotkey` | X11 global shortcut without cgo (xgb): `Parse` ("Super+Shift+T"), `New` grabs the key's keycode in **every layout group** on the default screen's root (sync grab: a press that is not the shortcut in the active group, read with `XkbGetState`, is replayed to the focused window), every CapsLock/NumLock variant, re-grab on `MappingNotify`; `ErrTaken`, `ErrInvalid` | tested (keymap fixture of us + fr bépo; real X server: double grab, XTEST press with `TRANSPANE_X11_KEYS=1`) |
| `internal/pipeline` | `Pipeline.Run` = `Recognize` (OCR, `ErrNoText`) + `Translate` (DeepL), with timings; `SameText`, `OCROptions` (OCR language from the config / DeepL source), `TranslateOptions`; shared by the GUI and the CLI | tested (fake OCR + httptest) |
| `main.go`, `app.go`, `hotkey.go`, `focus_gtk3.go`, `window_*.go`, `frontend/` | GUI (steps 1–3): frameless transparent window, Translate = capture in memory → pipeline → result panel (Go grows the window for it, below the area or above the title bar near the bottom of the screen: `ShowPanel`/`HidePanel`), copy/hide buttons, busy state, translated errors (`errors.go`: `captureError`, `translateError`, `withCode`; `err.cause.code` → `error.<code>`), global shortcut, no focus stealing | steps 1–3 done on the author's Xfce; Windows untested |
| `settings.go`, `settings_window.go`, `placement.go`, `frontend/settings.*`, `frontend/common.js`, `frontend/base.css` | Step 4: settings window, shortcut editor, saved window position and size | done on the author's Xfce; Windows untested |

OCR settings validated on a real YouTube subtitle capture: `subtitles` mode,
`--psm 6`, confidence thresholds 35 (word) / 50 (line mean). The
`subtitles` mode cleans the mask in two passes, because bright scenery
that survives it (a window, a horizon line, sunlit texture) either glues
to the first word or pulls a line's mean confidence under 50, and the
whole line is dropped:
- `framed.go`: a bright pixel is kept only if a dark pixel (luma < 110:
  the subtitle box, an outline or a shadow) lies within `framedRadius`
  (capture height / 20, 4-12 px) **on both sides** along one of four
  directions (horizontal, vertical, two diagonals, the latter for joins
  inside letters). A bright area has no dark inside and dark on one side
  only at its border, also where it meets the box. Assumes subtitles have
  a box, outline or shadow (white text straight on a white scene is lost).
- `despeckle.go`, after the upscale: connected components; letter bodies
  are at least half the text height (median of the components ≥ 4 units)
  and not long thin bars; smaller ones stay only if solid (dots, periods,
  commas, quotes, dashes) and within half a text height of a letter. This
  removes the strip of scenery left between two subtitle boxes.
Fixtures: `testdata/subtitle_de.png` (synthetic) and `subtitle_video_de.png`
(generated by `testdata/make_video_subtitle.py`: YouTube-style subtitles
over a bright window, a horizon line, sunlit texture and JPEG artefacts; no
real video capture in the repo, they are not ours to publish); the test
checks keywords of each line, not the exact text. `subtitle_outline_de.png`
is the same frame with a 2 px black outline and no box (VLC, mpv,
streaming services; script option `outline`). Known limit: white text with
only a drop shadow (option `shadow`) over a bright sky is lost in
`subtitles` mode (and mostly in `auto`); over darker scenery it reads fine.
With Tesseract 5.5.4
both come out exactly, punctuation included, and so do the author's real
captures (`-mode subtitles -save-pre`); the tests also pass with
Tesseract 5.3.4.

## Steps

1. **Window prototype (the riskiest part, do it first)**: frameless Wails
   window, transparent interior, always on top, draggable by the title bar,
   resizable, can be minimised to the panel. One button that captures the
   interior area and saves it as a PNG. **Done**: tested by the author on
   Xfce (Windows is tested at the end of the project).
   Set up `internal/i18n` and the three locale files here already, even
   for the few labels of the prototype.
2. **`internal/capture`**: capture a screen rectangle (X11 + Windows), for
   example with `github.com/kbinani/screenshot`.
   - Convert window coordinates (logical pixels) to physical pixels when
     the screen is scaled (HiDPI); handle several monitors.
   - Capture the interior only: no title bar, no borders.
   - If the window itself shows up in the capture (depends on the
     compositor), hide it for ~80 ms while capturing.
   - The author has **3 monitors**: test with the window on each of them
     and straddling two.
   - Also fix these review notes from step 1 (**done**):
     - `i18n.DetectOS` on Linux must honour `LANGUAGE` first (GNU
       gettext order: `LANGUAGE` — a colon-separated list such as
       `fr:en`, take the first supported entry — then `LC_ALL`,
       `LC_MESSAGES`, `LANG`; `LANGUAGE` is ignored when the locale is
       `C`/`POSIX`).
     - Add a `Makefile` (or Taskfile) with `run`, `build`, `test`, `vet`
       targets that pass `-tags gtk3` on Linux, so the tag cannot be
       forgotten; document it in the README.
   **Done**: tested by the author on Xfce (each of the 3 monitors, the
   window straddling two monitors, another monitor as primary, compositor
   off); not tested yet: a GDK scale of 2. How it works: the page sends the
   area's rectangle and the viewport size in CSS px; Go maps one onto the
   window's physical bounds (`window_windows.go`: `PhysicalBounds`;
   `window_other.go`: GTK bounds × GDK scale, since Wails'
   `PhysicalBounds` is unscaled on Linux). Pitfall: on X11
   kbinani/screenshot measures from the first Xinerama screen (the
   primary monitor), not from the root window — `Layout.Origin` corrects
   it.
3. **Full pipeline + keyboard shortcut**: Translate button → capture →
   `ocr.Recognize` → `deepl.Translate` → result panel. Run it in a
   goroutine, with a "busy" state on the button and readable errors
   (missing key, Tesseract not found, DeepL quota…).
   **Done** (PR #1): tested by the author on Xfce with his `us,fr(bepo)`
   keyboard, the global shortcut used while the video player has the
   focus; Windows and a GDK scale of 2 untested.
   - **No text found** (OCR returns nothing, e.g. dark text in `subtitles`
     mode, or no text at all): do not call DeepL; show a translated
     message ("No text found in the area") that suggests another
     preprocessing mode. Today the CLI only prints `deepl.ErrEmptyText`
     ("nothing to translate").
   - Keep the capture **in memory**; do not write it to disk any more
     (everything the user translates would pile up in the cache). Saving
     the capture stays available as a debug option only (off by default).
   - **Global keyboard shortcut** for Translate (`Display.Hotkey`,
     Super+Shift+T by default): it must work while another window (the
     video player) has the focus, so a page `keydown` listener is not
     enough. Use a system-wide hotkey (X11 key grab / Windows
     `RegisterHotKey`), for example `golang.design/x/hotkey`; check that
     it works on Xfce/X11 and how it behaves with cgo + Wails' GTK main
     loop. If the shortcut is already taken by another app, show a
     translated error instead of failing silently. Also accept the
     shortcut when transpane's own window has the focus.
   - **Do not steal the focus**: when the shortcut is used, the video
     player has the focus and must keep it. Check that capturing (including
     when `Grab` hides and shows the window again) and showing the result
     never activate transpane's window; the user must be able to keep
     using the player's own keys (space to pause…) right after.
   How it works (step 3):
   - The capture stays in memory; `debug.save_captures` (config, off by
     default) also writes it to `UserCacheDir/transpane/captures/`. No
     DeepL key yet in the settings (step 4): the error details give the
     config path.
   - Shortcut: `internal/hotkey` on Linux (`hotkey_linux.go`), Wails'
     `app.GlobalShortcut` (`RegisterHotKey`, "Super" = `MOD_WIN`) elsewhere
     (`hotkey_other.go`), registered by Go on `ApplicationStarted`. The
     status is in `UIState.hotkeyStatus` and sent as the `transpane:hotkey`
     event; a press emits `transpane:translate` and the page runs the same
     code as the button. A page `keydown` matches the shortcut too, for
     when the grab failed and our window is focused.
     **Why not Wails on X11**: it grabs only `XKeysymToKeycode(key)`, the
     key's place in the first layout group. The author types with
     `us,fr(bepo)`: in bépo, `t` is keycode 44 (us `j`), so the real press
     went to Firefox (reopen tab) while an `xdotool` test (keycode 28)
     passed. Also learnt: an xgb connection is not XKB-aware, and the
     server leaves the layout group out of grabbed events even after
     `XkbUseExtension`, hence `XkbGetState` at each press. XTEST has its
     own device state: to test group 2, lock it with XKB `LatchLockState`
     on the core keyboard (pushed to the XTEST device). Debug:
     `debug.log_hotkey` logs keycode, state, group and shortcut/replayed.
     The old default `Ctrl+Shift+T` in a config is upgraded on load (no
     shortcut editor yet, so it was never chosen).
     Windows: Explorer may own Win+Shift+T (taskbar); untested.
   - Toggle: when the shortcut is pressed with the panel open and the new
     OCR text is the panel's (`pipeline.SameText`), Go skips DeepL
     (`TranslateResult.same`) and the page closes the panel. Escape closes
     it too when transpane has the focus.
   - Focus, checked with `xdotool getactivewindow` on xfwm4: before any
     remap, `focus_gtk3.go` sets `focus_on_map` FALSE, `_NET_WM_USER_TIME`
     0 and `accept_focus` FALSE (back to TRUE after 500 ms). Pitfalls
     found: a plain `gtk_window_deiconify` of the iconic window still gets
     the focus from xfwm4, so restoring from the panel = hide (withdraw) +
     deiconify while unmapped + inactive show, then re-apply keep-above
     (lost on the way); xfwm4 also re-places a remapped window near the
     bottom of the screen (19 px up) while GTK still reports the old
     position, so the saved position is always set again after a show.
     Windows: `SW_HIDE` / `SW_SHOWNA` / `SW_SHOWNOACTIVATE` on the HWND
     (untested).
4. **Settings**: language lists filled by `Languages` (formality disabled
   when `SupportsFormality` is false), Test button (`Usage`), glossaries
   (`Glossaries`, they need an explicit source language), installed
   Tesseract languages (`ocr.Languages`), shortcut editor. Save the window
   position and size.
   - Save the size **without** the result panel (`App.panel` holds its
     height while it is shown).
   - With the shortcut editor, **remove the `oldDefaultHotkey` upgrade**
     in `internal/config` (`Load` turns `Ctrl+Shift+T` into
     `Super+Shift+T`): once users can choose their shortcut, someone who
     picks Ctrl+Shift+T on purpose would see it replaced at every launch.
   - Restoring the position: `main.go` only restores it when X and Y are
     ≥ 0, but with several monitors a monitor left of or above the primary
     one has negative coordinates. Replace the `-1` sentinel with an
     explicit "position saved" flag (or pointer), and if the saved
     position is no longer on any connected monitor, centre the window.
   **Done** (PR #2, squash-merged); Windows untested. How it works:
   - The settings are a **second Wails window** (`settings.html`,
     decorated, `AlwaysOnTop` so the main window does not cover it),
     created on demand by `App.OpenSettings` (gear or chip), single
     instance. Closing it does not quit; closing the main window quits
     (`WindowClosing` → `app.Quit`). Changes apply at once: the page sends
     the whole `Settings` object to `SetSettings` (checked by the pure
     `normalize`: glossary dropped when the source is auto), and Go emits
     `transpane:ui` with the new `UIState` to every window.
   - Formality is offered as default / `prefer_more` / `prefer_less`
     (DeepL never fails on those), the select disabled when the target's
     `supports_formality` is false. Glossaries listed are those of the
     language pair (base codes: EN-GB ↔ en).
   - DeepL lists are cached in memory per key + server; the Test button
     checks the key as typed (`TestDeepL` → `Usage`).
   - Shortcut editor: clicking it calls `SuspendHotkey` (the grab is
     released so the current shortcut reaches the page), keydown builds
     the accelerator (letters from `e.key`, so the active layout counts,
     like `internal/hotkey`; digits/F-keys/Space from `e.code`; Super from
     `metaKey`, `getModifierState("Meta"|"OS"|"Super")` or a tracked
     Super keydown; `console.debug` logs what WebKitGTK reports), then
     `SetHotkey` (canonicalised with `hotkey.Parse`; the old grab is
     released **before** binding, and bound again if the new one fails).
     A hint shows when modifiers came without a key (xfwm4 keeps some
     Super combinations) or nothing came in 5 s. Escape, blur or closing
     the window resume the old shortcut. `oldDefaultHotkey` is gone.
   - Position: `Window.PositionSaved` replaces the `-1` sentinel (an old
     config starts centred). Moves and resizes (`events.Common.WindowDidMove`
     / `WindowDidResize`) are saved 1 s after the last one, without the
     result panel (`withoutPanel`, panel above or below), and flushed in
     `OnShutdown`; ignored while minimised or hidden for a capture/restore
     (`App.hidden`). At `ApplicationStarted`, `checkPlacement` centres the
     window when its title bar is on no screen (`titleBarVisible`).
   - **Locking rule** (PR #2 review): never call a Wails window method
     (nor a helper that does) while holding `App.mu`: on Linux they wait
     for the GTK main thread (`InvokeSync`), and code that may run there
     (`OnShutdown`) takes `a.mu`. Window geometry (result panel, frame
     read) is serialised by `App.winMu`, and the settings window by
     `settingsMu`; both may be held across window calls because they are
     only taken off the main thread (bound methods; `OnWindowEvent`
     listeners run in goroutines), and before `a.mu`, never under it.
     `lock_test.go` checks it by parsing the sources.
5. **Comfort**: tray icon, copy to clipboard, other display modes.
   - Optional auto-close of the result panel after N seconds (setting, off
     by default).
6. **Packaging**: Linux binary (+ maybe .deb / AppImage), Windows binary.
   GitHub Actions CI if useful.

Idea to suggest later, not to implement without approval: make the window
interior click-through (X11 input shape / Windows window region) so the
user can click the video underneath.

## Commands

Prefer the Makefile: on Linux it always passes `-tags gtk3`.

```sh
make test                           # tests (the Tesseract test is skipped when deu is not installed)
make run                            # GUI, development build
make                                # bin/transpane, release build (Wails `production` tag)
make vet                            # go vet, plus GOOS=windows go vet on Linux
make cli                            # bin/transpane-cli
go run ./cmd/transpane-cli -image capture.png -crop x,y,w,h -lang deu -save-pre /tmp/pre.png
go run ./cmd/transpane-cli -image capture.png -translate -target FR   # key in transpane's config
```

## Conventions

- Everything in the repository is in English: docs, code, identifiers,
  comments, commit messages.
- User-facing text lives only in the locale files (see
  Internationalisation); `en.json` is written first, then `fr` and `de`.
- No secrets in the repo (the DeepL key lives in the user config).
- Keep `internal/*` free of any Wails dependency: the GUI calls these
  packages, never the other way round.
- Add tests for any logic outside the GUI.
- Watch out for: xfwm4 compositor turned off → black interior; Tesseract
  not in PATH on Windows (UB Mannheim installer, path configurable in the
  settings); DeepL Free keys end with `:fx`.

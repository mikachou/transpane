package main

import (
	"context"
	"errors"
	"image"
	"log"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/mikachou/transpane/internal/capture"
	"github.com/mikachou/transpane/internal/config"
	"github.com/mikachou/transpane/internal/i18n"
	"github.com/mikachou/transpane/internal/ocr"
	"github.com/mikachou/transpane/internal/pipeline"
)

// translateTimeout bounds one OCR + DeepL run.
const translateTimeout = 30 * time.Second

// ocrModes are the preprocessing modes offered in the settings.
var ocrModes = []string{string(ocr.ModeSubtitles), string(ocr.ModeAuto), string(ocr.ModeNone)}

// App is the service bound to the front end (called as "main.App.<Method>").
type App struct {
	app    *application.App
	window *application.WebviewWindow
	i18n   *i18n.Bundle
	pipe   pipeline.Pipeline

	busy          atomic.Bool // a translation is running
	hotkeyPending atomic.Bool // the shortcut was pressed, the page not told yet
	// hidden is true while the window is hidden for a capture or being
	// restored from the panel: its moves then are not saved.
	hidden atomic.Bool

	// bind binds a shortcut system-wide; nil means bindHotkey (tests fake it).
	bind func(accel string, fire func(), debug bool) (func(), error)
	// hotkeyMu serialises binding, releasing and suspending the shortcut.
	hotkeyMu sync.Mutex

	// Locking rule: no Wails window method is called while a.mu is held.
	// On Linux they run on the GTK main thread (InvokeSync), so a.mu must
	// stay free for code that may run there (OnShutdown, event hooks).
	// winMu and settingsMu may be held across window calls instead: they
	// are only ever taken off the main thread (bound methods, OnWindowEvent
	// listeners, which Wails runs in goroutines), and before a.mu, never
	// under it.

	// winMu serialises the window's geometry: the result panel and the
	// frame read for saving the position.
	winMu sync.Mutex
	panel panelState // guarded by winMu

	settingsMu  sync.Mutex                 // serialises OpenSettings
	settingsWin *application.WebviewWindow // nil while closed

	mu              sync.Mutex
	cfg             config.Config
	hotkey          string                    // accelerator bound system-wide, "" if none
	hotkeyStatus    *HotkeyStatus             // nil until registerHotkey has run
	hotkeySuspended bool                      // released while the settings record a new one
	unbindHotkey    func()                    // releases the bound shortcut
	langCache       map[string]DeepLLanguages // by server + key
	place           placement
}

// eventUI carries the new UIState to every window after a settings change.
const eventUI = "transpane:ui"

// emit sends an event to every window (a no-op in tests, without an app).
func (a *App) emit(name string, data any) {
	if a.app != nil {
		a.app.Event.Emit(name, data)
	}
}

// applyTitles translates the windows' titles. On Linux the frameless main
// window keeps the app name in the panel; the settings window is decorated.
func (a *App) applyTitles(lang string) {
	if a.window != nil {
		a.window.SetTitle(a.i18n.T(lang, "app.title", nil))
	}
	a.settingsMu.Lock()
	w := a.settingsWin
	a.settingsMu.Unlock()
	if w != nil {
		w.SetTitle(a.i18n.T(lang, "settings.window_title", nil))
	}
}

// UIState is what the front end needs to render its text.
type UIState struct {
	Setting      string            `json:"setting"`       // "auto" or a language code
	Lang         string            `json:"lang"`          // resolved language
	OSLang       string            `json:"osLang"`        // language "auto" resolves to
	Supported    []string          `json:"supported"`     // available UI languages
	Messages     map[string]string `json:"messages"`      // key → text, English filling the gaps
	SourceLang   string            `json:"sourceLang"`    // DeepL source ("auto" or a code)
	TargetLang   string            `json:"targetLang"`    // DeepL target code
	OCRMode      string            `json:"ocrMode"`       // preprocessing: subtitles | auto | none
	OCRModes     []string          `json:"ocrModes"`      // the modes offered
	Hotkey       string            `json:"hotkey"`        // Display.Hotkey ("" = none)
	HotkeyDef    string            `json:"defaultHotkey"` // config.DefaultHotkey
	HotkeyStatus *HotkeyStatus     `json:"hotkeyStatus"`  // null while not registered yet
}

func (a *App) state() UIState {
	setting := a.cfg.Display.Language
	lang := a.i18n.Resolve(setting)
	return UIState{
		Setting:      setting,
		Lang:         lang,
		OSLang:       a.i18n.Resolve(i18n.Auto),
		Supported:    a.i18n.Supported(),
		Messages:     a.i18n.Messages(lang),
		SourceLang:   a.cfg.DeepL.SourceLang,
		TargetLang:   a.cfg.DeepL.TargetLang,
		OCRMode:      a.cfg.OCR.Mode,
		OCRModes:     slices.Clone(ocrModes),
		Hotkey:       a.cfg.Display.Hotkey,
		HotkeyDef:    config.DefaultHotkey,
		HotkeyStatus: a.hotkeyStatus,
	}
}

// UI returns the current language and messages.
func (a *App) UI() UIState {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.state()
}

// hider adapts the Wails window to capture.Window. Show puts the window
// back where it was, since the window manager may place it anew (xfwm4
// moves it up near the bottom of the screen) while GTK still reports the
// old position, and never activates it (the video player keeps the focus).
type hider struct {
	a    *App
	x, y int
}

func (h *hider) Hide() {
	h.a.hidden.Store(true)
	h.x, h.y = h.a.window.Position()
	hideWindow(h.a.window)
}

func (h *hider) Show() {
	showInactive(h.a.window)
	h.a.window.SetPosition(h.x, h.y)
	h.a.hidden.Store(false)
}

// TranslateResult is one translation, as the page shows it.
type TranslateResult struct {
	Text           string `json:"text"`           // recognised text
	Translation    string `json:"translation"`    // DeepL's translation
	DetectedSource string `json:"detectedSource"` // DeepL code, e.g. "DE"
	SourceLang     string `json:"sourceLang"`     // configured: "auto" or a code
	TargetLang     string `json:"targetLang"`
	Mode           string `json:"mode"`        // OCR preprocessing used
	OCRMillis      int64  `json:"ocrMs"`       // preprocessing + Tesseract
	DeepLMillis    int64  `json:"deeplMs"`     // DeepL round trip
	BilledChars    int    `json:"billedChars"` // characters DeepL counted
	// Same is true when the text is the one already shown (Translate's
	// shown argument): DeepL was not called and the page closes the panel.
	Same bool `json:"same"`
}

// Translate captures the area at (x, y, w, h), in CSS pixels relative to
// the viewport, whose size is (viewW, viewH) CSS pixels, recognises its
// text and translates it. The capture stays in memory (Debug.SaveCaptures
// also writes it to disk). The window may be hidden for a moment if it
// would show up in the capture (Window.HideOnCapture).
//
// shown is the recognised text of the open result panel when the shortcut
// was pressed, "" otherwise: if the new text is the same, Translate
// returns Same without calling DeepL (the shortcut toggles the panel).
func (a *App) Translate(x, y, w, h, viewW, viewH float64, shown string) (TranslateResult, error) {
	if !a.busy.CompareAndSwap(false, true) {
		return TranslateResult{}, &uiError{code: "busy", err: errors.New("a translation is already running")}
	}
	defer a.busy.Store(false)

	img, err := a.capture(x, y, w, h, viewW, viewH)
	if err != nil {
		return TranslateResult{}, captureError(err)
	}
	a.mu.Lock()
	cfg := a.cfg
	a.mu.Unlock()
	if cfg.Debug.SaveCaptures {
		saveCapture(img)
	}

	ctx, cancel := context.WithTimeout(context.Background(), translateTimeout)
	defer cancel()
	res, err := a.pipe.Recognize(ctx, img, cfg)
	if err != nil {
		return TranslateResult{}, translateError(err)
	}
	if shown != "" && pipeline.SameText(res.Text, shown) {
		out := toResult(res)
		out.Same = true
		return out, nil
	}
	res, err = a.pipe.Translate(ctx, res, cfg)
	if err != nil {
		return TranslateResult{}, translateError(err)
	}
	return toResult(res), nil
}

func toResult(res pipeline.Result) TranslateResult {
	return TranslateResult{
		Text:           res.Text,
		Translation:    res.Translation,
		DetectedSource: res.DetectedSource,
		SourceLang:     res.SourceLang,
		TargetLang:     res.TargetLang,
		Mode:           string(res.Mode),
		OCRMillis:      res.OCRTime.Milliseconds(),
		DeepLMillis:    res.TranslateTime.Milliseconds(),
		BilledChars:    res.BilledChars,
	}
}

func (a *App) capture(x, y, w, h, viewW, viewH float64) (*image.RGBA, error) {
	if a.window == nil {
		return nil, errors.New("no window")
	}
	a.mu.Lock()
	hide := capture.HideMode(a.cfg.Window.HideOnCapture)
	a.mu.Unlock()

	vp := capture.Viewport{CSSWidth: viewW, CSSHeight: viewH, Window: physicalBounds(a.window)}
	r, err := vp.ToPhysical(capture.Area{X: x, Y: y, Width: w, Height: h})
	if err != nil {
		return nil, err
	}
	return capture.Grab(r, capture.Options{Hide: hide, Window: &hider{a: a}})
}

// saveCapture writes img to the cache folder (debug option only).
func saveCapture(img image.Image) {
	dir, err := os.UserCacheDir()
	if err != nil {
		log.Printf("debug.save_captures: %v", err)
		return
	}
	path := filepath.Join(dir, config.AppName, "captures",
		"capture-"+time.Now().Format("20060102-150405.000")+".png")
	if err := capture.SavePNG(img, path); err != nil {
		log.Printf("debug.save_captures: %v", err)
		return
	}
	log.Printf("debug.save_captures: %s", path)
}

// panelState is the result panel's share of the window.
type panelState struct {
	height int  // window pixels added for the panel, 0 when hidden
	above  bool // the panel is above the title bar
}

// withoutPanel returns the window bounds b minus the panel p.
func withoutPanel(b application.Rect, p panelState) application.Rect {
	b.Height -= p.height
	if p.above {
		b.Y += p.height
	}
	return b
}

// placePanel returns the window bounds that add a panel of height h to the
// window base, leaving the area where it is: below the window when it fits
// in the work area, otherwise above it (subtitles sit near the bottom of
// the screen) when that fits, otherwise below anyway.
func placePanel(base, work application.Rect, h int) (application.Rect, panelState) {
	b := base
	b.Height += h
	p := panelState{height: h}
	fitsBelow := work.Height == 0 || base.Y+base.Height+h <= work.Y+work.Height
	if !fitsBelow && base.Y-h >= work.Y {
		b.Y -= h
		p.above = true
	}
	return b, p
}

// ShowPanel grows the window by height (CSS pixels) for the result panel
// and returns where the page must draw it: "below" or "above". Calling it
// again while the panel is shown adjusts the window to the new height.
func (a *App) ShowPanel(height int) (string, error) {
	if a.window == nil {
		return "", errors.New("no window")
	}
	if height < 0 {
		height = 0
	}
	a.winMu.Lock()
	defer a.winMu.Unlock()
	base := withoutPanel(a.window.Bounds(), a.panel)
	var work application.Rect
	if s, err := a.window.GetScreen(); err == nil && s != nil {
		work = s.WorkArea
	}
	b, p := placePanel(base, work, height)
	a.window.SetBounds(b)
	a.panel = p
	if p.above {
		return "above", nil
	}
	return "below", nil
}

// HidePanel shrinks the window back to the title bar and the area.
func (a *App) HidePanel() {
	if a.window == nil {
		return
	}
	a.winMu.Lock()
	defer a.winMu.Unlock()
	if a.panel.height == 0 {
		return
	}
	a.window.SetBounds(withoutPanel(a.window.Bounds(), a.panel))
	a.panel = panelState{}
}

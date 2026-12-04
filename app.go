package main

import (
	"context"
	"errors"
	"fmt"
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
	"github.com/mikachou/transpane/internal/deepl"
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

	mu           sync.Mutex
	cfg          config.Config
	hotkey       string        // accelerator bound system-wide, "" if none
	hotkeyStatus *HotkeyStatus // nil until registerHotkey has run
	unbindHotkey func()        // releases the bound shortcut
	panel        panelState
}

// UIState is what the front end needs to render its text.
type UIState struct {
	Setting      string            `json:"setting"`      // "auto" or a language code
	Lang         string            `json:"lang"`         // resolved language
	OSLang       string            `json:"osLang"`       // language "auto" resolves to
	Supported    []string          `json:"supported"`    // available UI languages
	Messages     map[string]string `json:"messages"`     // key → text, English filling the gaps
	SourceLang   string            `json:"sourceLang"`   // DeepL source ("auto" or a code)
	TargetLang   string            `json:"targetLang"`   // DeepL target code
	OCRMode      string            `json:"ocrMode"`      // preprocessing: subtitles | auto | none
	OCRModes     []string          `json:"ocrModes"`     // the modes offered
	Hotkey       string            `json:"hotkey"`       // Display.Hotkey ("" = none)
	HotkeyStatus *HotkeyStatus     `json:"hotkeyStatus"` // null while not registered yet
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
		HotkeyStatus: a.hotkeyStatus,
	}
}

// UI returns the current language and messages.
func (a *App) UI() UIState {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.state()
}

// SetLanguage changes the UI language ("auto" or a supported code), saves
// it and returns the new state. It applies at once, without a restart.
func (a *App) SetLanguage(setting string) (UIState, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if setting != i18n.Auto && !slices.Contains(a.i18n.Supported(), setting) {
		return a.state(), fmt.Errorf("unsupported language %q", setting)
	}
	a.cfg.Display.Language = setting
	if a.window != nil {
		a.window.SetTitle(a.i18n.T(a.i18n.Resolve(setting), "app.title", nil))
	}
	if err := config.Save(a.cfg); err != nil {
		return a.state(), err
	}
	return a.state(), nil
}

// SetOCRMode changes the OCR preprocessing (subtitles | auto | none), saves
// it and returns the new state.
func (a *App) SetOCRMode(mode string) (UIState, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if !slices.Contains(ocrModes, mode) {
		return a.state(), fmt.Errorf("unknown OCR mode %q", mode)
	}
	a.cfg.OCR.Mode = mode
	if err := config.Save(a.cfg); err != nil {
		return a.state(), err
	}
	return a.state(), nil
}

// hider adapts the Wails window to capture.Window. Show puts the window
// back where it was, since the window manager may place it anew (xfwm4
// moves it up near the bottom of the screen) while GTK still reports the
// old position, and never activates it (the video player keeps the focus).
type hider struct {
	w    *application.WebviewWindow
	x, y int
}

func (h *hider) Hide() {
	h.x, h.y = h.w.Position()
	hideWindow(h.w)
}

func (h *hider) Show() {
	showInactive(h.w)
	h.w.SetPosition(h.x, h.y)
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
	if errors.Is(err, deepl.ErrNoAPIKey) {
		// Until the settings have a key field (step 4), say where it goes.
		if p, perr := config.Path(); perr == nil {
			err = fmt.Errorf("%w: set deepl.api_key in %s", err, p)
		}
	}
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
	return capture.Grab(r, capture.Options{Hide: hide, Window: &hider{w: a.window}})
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
	a.mu.Lock()
	defer a.mu.Unlock()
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
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.panel.height == 0 {
		return
	}
	a.window.SetBounds(withoutPanel(a.window.Bounds(), a.panel))
	a.panel = panelState{}
}

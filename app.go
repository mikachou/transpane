package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/mikachou/transpane/internal/capture"
	"github.com/mikachou/transpane/internal/config"
	"github.com/mikachou/transpane/internal/i18n"
)

// App is the service bound to the front end (called as "main.App.<Method>").
type App struct {
	app    *application.App
	window *application.WebviewWindow
	i18n   *i18n.Bundle

	mu  sync.Mutex
	cfg config.Config
}

// UIState is what the front end needs to render its text.
type UIState struct {
	Setting    string            `json:"setting"`    // "auto" or a language code
	Lang       string            `json:"lang"`       // resolved language
	OSLang     string            `json:"osLang"`     // language "auto" resolves to
	Supported  []string          `json:"supported"`  // available UI languages
	Messages   map[string]string `json:"messages"`   // key → text, English filling the gaps
	SourceLang string            `json:"sourceLang"` // DeepL source ("auto" or a code)
	TargetLang string            `json:"targetLang"` // DeepL target code
}

func (a *App) state() UIState {
	setting := a.cfg.Display.Language
	lang := a.i18n.Resolve(setting)
	return UIState{
		Setting:    setting,
		Lang:       lang,
		OSLang:     a.i18n.Resolve(i18n.Auto),
		Supported:  a.i18n.Supported(),
		Messages:   a.i18n.Messages(lang),
		SourceLang: a.cfg.DeepL.SourceLang,
		TargetLang: a.cfg.DeepL.TargetLang,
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

// hider adapts the Wails window to capture.Window. Show puts the window
// back where it was, in case the window manager places it anew.
type hider struct {
	w    *application.WebviewWindow
	x, y int
}

func (h *hider) Hide() {
	h.x, h.y = h.w.Position()
	h.w.Hide()
}

func (h *hider) Show() {
	h.w.Show()
	if x, y := h.w.Position(); x != h.x || y != h.y {
		h.w.SetPosition(h.x, h.y)
	}
}

// CaptureResult describes a saved capture.
type CaptureResult struct {
	Path   string `json:"path"`
	Width  int    `json:"width"`  // physical pixels
	Height int    `json:"height"` // physical pixels
}

// Capture grabs the area at (x, y, w, h), in CSS pixels relative to the
// viewport, whose size is (viewW, viewH) CSS pixels, and saves it as a PNG.
// The window may be hidden for a moment if it would show up in the capture
// (Window.HideOnCapture).
func (a *App) Capture(x, y, w, h, viewW, viewH float64) (CaptureResult, error) {
	if a.window == nil {
		return CaptureResult{}, captureError(errors.New("no window"))
	}
	a.mu.Lock()
	hide := capture.HideMode(a.cfg.Window.HideOnCapture)
	a.mu.Unlock()

	vp := capture.Viewport{CSSWidth: viewW, CSSHeight: viewH, Window: physicalBounds(a.window)}
	r, err := vp.ToPhysical(capture.Area{X: x, Y: y, Width: w, Height: h})
	if err != nil {
		return CaptureResult{}, captureError(err)
	}
	img, err := capture.Grab(r, capture.Options{Hide: hide, Window: &hider{w: a.window}})
	if err != nil {
		return CaptureResult{}, captureError(err)
	}
	dir, err := os.UserCacheDir()
	if err != nil {
		return CaptureResult{}, captureError(err)
	}
	path := filepath.Join(dir, config.AppName, "captures",
		"capture-"+time.Now().Format("20060102-150405")+".png")
	if err := capture.SavePNG(img, path); err != nil {
		return CaptureResult{}, captureError(err)
	}
	return CaptureResult{Path: path, Width: img.Rect.Dx(), Height: img.Rect.Dy()}, nil
}

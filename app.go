package main

import (
	"fmt"
	"image"
	"math"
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

// Capture grabs the area at (x, y, w, h), in CSS pixels relative to the
// window, and saves it as a PNG. It returns the file path.
func (a *App) Capture(x, y, w, h float64) (string, error) {
	if a.window == nil {
		return "", fmt.Errorf("no window")
	}
	// The window is frameless: its bounds are those of the web view.
	b := a.window.Bounds()
	dip := application.Rect{
		X:      b.X + int(math.Round(x)),
		Y:      b.Y + int(math.Round(y)),
		Width:  int(math.Round(w)),
		Height: int(math.Round(h)),
	}
	phys := dip
	if a.app.Screen != nil {
		phys = a.app.Screen.DipToPhysicalRect(dip)
	}
	img, err := capture.Rect(image.Rect(phys.X, phys.Y, phys.X+phys.Width, phys.Y+phys.Height))
	if err != nil {
		return "", err
	}
	dir, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	path := filepath.Join(dir, config.AppName, "captures",
		"capture-"+time.Now().Format("20060102-150405")+".png")
	if err := capture.SavePNG(img, path); err != nil {
		return "", err
	}
	return path, nil
}

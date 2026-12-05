package main

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/mikachou/transpane/internal/capture"
	"github.com/mikachou/transpane/internal/config"
	"github.com/mikachou/transpane/internal/deepl"
	"github.com/mikachou/transpane/internal/i18n"
	"github.com/mikachou/transpane/internal/ocr"
)

// listTimeout bounds one call that fills the settings' lists.
const listTimeout = 10 * time.Second

// Values the settings accept.
var (
	deeplServers = []string{string(deepl.ServerAuto), string(deepl.ServerFree), string(deepl.ServerPro)}
	hideModes    = []string{string(capture.HideAuto), string(capture.HideAlways), string(capture.HideNever)}
)

// Settings is what the settings window edits. The page sends the whole
// object back on every change.
type Settings struct {
	DeepL    config.DeepL   `json:"deepl"`
	OCR      OCRSettings    `json:"ocr"`
	Window   WindowSettings `json:"window"`
	Language string         `json:"language"` // UI language: "auto" or a code
}

type OCRSettings struct {
	TesseractPath string `json:"tesseract_path"` // "" = search PATH
	Lang          string `json:"lang"`           // "" = follow the DeepL source
	Mode          string `json:"mode"`           // subtitles | auto | none
}

type WindowSettings struct {
	AlwaysOnTop   bool   `json:"always_on_top"`
	HideOnCapture string `json:"hide_on_capture"` // auto | always | never
}

func settingsOf(cfg config.Config) Settings {
	return Settings{
		DeepL:    cfg.DeepL,
		OCR:      OCRSettings{TesseractPath: cfg.OCR.TesseractPath, Lang: cfg.OCR.Lang, Mode: cfg.OCR.Mode},
		Window:   WindowSettings{AlwaysOnTop: cfg.Window.AlwaysOnTop, HideOnCapture: cfg.Window.HideOnCapture},
		Language: cfg.Display.Language,
	}
}

// normalize checks s and returns cfg with it applied. Empty choices take
// their default; a glossary is dropped when the source language is
// auto-detected, since DeepL needs an explicit one for it.
func normalize(cfg config.Config, s Settings, uiLangs []string) (config.Config, error) {
	d := s.DeepL
	d.APIKey = strings.TrimSpace(d.APIKey)
	d.GlossaryID = strings.TrimSpace(d.GlossaryID)
	d.Server = orDefault(d.Server, string(deepl.ServerAuto))
	d.Formality = orDefault(d.Formality, "default")
	d.SourceLang = strings.ToUpper(orDefault(strings.TrimSpace(d.SourceLang), "auto"))
	if d.SourceLang == "AUTO" {
		d.SourceLang = "auto"
		d.GlossaryID = ""
	}
	d.TargetLang = strings.ToUpper(strings.TrimSpace(d.TargetLang))
	lang := orDefault(s.Language, i18n.Auto)
	hide := orDefault(s.Window.HideOnCapture, string(capture.HideAuto))

	switch {
	case !slices.Contains(deeplServers, d.Server):
		return cfg, fmt.Errorf("unknown DeepL server %q", d.Server)
	case !slices.Contains(deepl.Formalities, d.Formality):
		return cfg, fmt.Errorf("unknown formality %q", d.Formality)
	case d.TargetLang == "":
		return cfg, errors.New("no target language")
	case !slices.Contains(ocrModes, s.OCR.Mode):
		return cfg, fmt.Errorf("unknown OCR mode %q", s.OCR.Mode)
	case !slices.Contains(hideModes, hide):
		return cfg, fmt.Errorf("unknown hide mode %q", hide)
	case lang != i18n.Auto && !slices.Contains(uiLangs, lang):
		return cfg, fmt.Errorf("unsupported language %q", lang)
	}

	cfg.DeepL = d
	cfg.OCR.TesseractPath = strings.TrimSpace(s.OCR.TesseractPath)
	cfg.OCR.Lang = strings.TrimSpace(s.OCR.Lang)
	cfg.OCR.Mode = s.OCR.Mode
	cfg.Window.AlwaysOnTop = s.Window.AlwaysOnTop
	cfg.Window.HideOnCapture = hide
	cfg.Display.Language = lang
	return cfg, nil
}

func orDefault(v, def string) string {
	if v == "" {
		return def
	}
	return v
}

// Settings returns the current settings.
func (a *App) Settings() Settings {
	a.mu.Lock()
	defer a.mu.Unlock()
	return settingsOf(a.cfg)
}

// SetSettings checks, saves and applies s, tells every window (the
// transpane:ui event) and returns the settings as saved.
func (a *App) SetSettings(s Settings) (Settings, error) {
	a.mu.Lock()
	old := a.cfg
	cfg, err := normalize(old, s, a.i18n.Supported())
	if err == nil {
		if err = config.Save(cfg); err != nil {
			err = &uiError{code: "config_save", err: err}
		}
	} else {
		err = &uiError{code: "settings_invalid", err: err}
	}
	if err == nil {
		a.cfg = cfg
	}
	st := a.state()
	a.mu.Unlock()
	if err != nil {
		return settingsOf(old), err
	}
	onTop := cfg.Window.AlwaysOnTop != old.Window.AlwaysOnTop

	if onTop && a.window != nil {
		a.window.SetAlwaysOnTop(cfg.Window.AlwaysOnTop)
	}
	a.applyTitles(st.Lang)
	a.emit(eventUI, st)
	return settingsOf(cfg), nil
}

// DeepLLanguages are the languages DeepL offers.
type DeepLLanguages struct {
	Source []deepl.Language `json:"source"`
	Target []deepl.Language `json:"target"`
}

// deeplClient returns a client for the saved key and server.
func (a *App) deeplClient() (*deepl.Client, string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	c := deepl.New(a.cfg.DeepL.APIKey, deepl.Server(a.cfg.DeepL.Server))
	return c, string(c.Server) + "\x00" + c.APIKey
}

// DeepLLanguages lists DeepL's source and target languages for the saved
// key. They are kept in memory for that key and server.
func (a *App) DeepLLanguages() (DeepLLanguages, error) {
	c, cacheKey := a.deeplClient()
	a.mu.Lock()
	cached, ok := a.langCache[cacheKey]
	a.mu.Unlock()
	if ok {
		return cached, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), listTimeout)
	defer cancel()
	src, err := c.Languages(ctx, "source")
	if err != nil {
		return DeepLLanguages{}, withCode(err, "deepl_lists_failed")
	}
	dst, err := c.Languages(ctx, "target")
	if err != nil {
		return DeepLLanguages{}, withCode(err, "deepl_lists_failed")
	}
	out := DeepLLanguages{Source: src, Target: dst}
	a.mu.Lock()
	if a.langCache == nil {
		a.langCache = map[string]DeepLLanguages{}
	}
	a.langCache[cacheKey] = out
	a.mu.Unlock()
	return out, nil
}

// TestDeepL checks a key, as typed (it may not be saved yet), and returns
// this month's usage.
func (a *App) TestDeepL(key, server string) (deepl.Usage, error) {
	ctx, cancel := context.WithTimeout(context.Background(), listTimeout)
	defer cancel()
	u, err := deepl.New(key, deepl.Server(server)).Usage(ctx)
	if err != nil {
		return deepl.Usage{}, withCode(err, "deepl_test_failed")
	}
	return *u, nil
}

// Glossaries lists the glossaries of the saved key's account.
func (a *App) Glossaries() ([]deepl.Glossary, error) {
	c, _ := a.deeplClient()
	ctx, cancel := context.WithTimeout(context.Background(), listTimeout)
	defer cancel()
	g, err := c.Glossaries(ctx)
	if err != nil {
		return nil, withCode(err, "deepl_lists_failed")
	}
	if g == nil {
		g = []deepl.Glossary{}
	}
	return g, nil
}

// OCRLanguages lists the Tesseract language packs installed for the
// executable at path ("" = search PATH).
func (a *App) OCRLanguages(path string) ([]string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), listTimeout)
	defer cancel()
	langs, err := ocr.Languages(ctx, strings.TrimSpace(path))
	if err != nil {
		return nil, withCode(err, "ocr_list_failed")
	}
	if langs == nil {
		langs = []string{}
	}
	return langs, nil
}

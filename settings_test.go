package main

import (
	"strings"
	"testing"

	"github.com/mikachou/transpane/internal/config"
)

var uiLangs = []string{"de", "en", "fr"}

func validSettings() Settings {
	return settingsOf(config.Default())
}

func TestNormalize(t *testing.T) {
	s := validSettings()
	s.DeepL.APIKey = "  abc:fx \n"
	s.DeepL.SourceLang = "de"
	s.DeepL.TargetLang = "en-gb"
	s.DeepL.GlossaryID = "g1"
	s.DeepL.Formality = "prefer_more"
	s.DeepL.Server = ""
	s.OCR.TesseractPath = " /usr/bin/tesseract "
	s.OCR.Lang = "deu+eng"
	s.OCR.Mode = "auto"
	s.Window.AlwaysOnTop = false
	s.Window.HideOnCapture = "always"
	s.Language = "fr"

	before := config.Default()
	before.Window.X, before.Display.Hotkey = 42, "Ctrl+Alt+Y"
	cfg, err := normalize(before, s, uiLangs)
	if err != nil {
		t.Fatal(err)
	}
	d := cfg.DeepL
	if d.APIKey != "abc:fx" || d.SourceLang != "DE" || d.TargetLang != "EN-GB" || d.GlossaryID != "g1" ||
		d.Formality != "prefer_more" || d.Server != "auto" {
		t.Errorf("deepl: %+v", d)
	}
	if cfg.OCR.TesseractPath != "/usr/bin/tesseract" || cfg.OCR.Lang != "deu+eng" || cfg.OCR.Mode != "auto" {
		t.Errorf("ocr: %+v", cfg.OCR)
	}
	if cfg.Window.AlwaysOnTop || cfg.Window.HideOnCapture != "always" || cfg.Display.Language != "fr" {
		t.Errorf("window/display: %+v %+v", cfg.Window, cfg.Display)
	}
	// What the settings do not edit is kept.
	if cfg.Window.X != 42 || cfg.Display.Hotkey != "Ctrl+Alt+Y" || cfg.OCR.PSM != 6 {
		t.Errorf("untouched fields changed: %+v", cfg)
	}
}

// DeepL needs an explicit source language for a glossary.
func TestNormalizeDropsGlossaryOnAuto(t *testing.T) {
	for _, src := range []string{"auto", "AUTO", ""} {
		s := validSettings()
		s.DeepL.SourceLang = src
		s.DeepL.GlossaryID = "g1"
		cfg, err := normalize(config.Default(), s, uiLangs)
		if err != nil {
			t.Fatal(err)
		}
		if cfg.DeepL.GlossaryID != "" || cfg.DeepL.SourceLang != "auto" {
			t.Errorf("source %q: %+v", src, cfg.DeepL)
		}
	}
}

func TestNormalizeRejects(t *testing.T) {
	tests := []struct {
		name string
		edit func(*Settings)
	}{
		{"server", func(s *Settings) { s.DeepL.Server = "beta" }},
		{"formality", func(s *Settings) { s.DeepL.Formality = "polite" }},
		{"no target", func(s *Settings) { s.DeepL.TargetLang = " " }},
		{"ocr mode", func(s *Settings) { s.OCR.Mode = "magic" }},
		{"hide mode", func(s *Settings) { s.Window.HideOnCapture = "sometimes" }},
		{"ui language", func(s *Settings) { s.Language = "it" }},
	}
	for _, tt := range tests {
		s := validSettings()
		tt.edit(&s)
		before := config.Default()
		cfg, err := normalize(before, s, uiLangs)
		if err == nil {
			t.Errorf("%s: no error", tt.name)
		}
		if cfg != before {
			t.Errorf("%s: config changed on error", tt.name)
		}
	}
}

// The page never sees more than the settings it edits, but it does get the
// key it shows.
func TestSettingsOf(t *testing.T) {
	cfg := config.Default()
	cfg.DeepL.APIKey = "k"
	s := settingsOf(cfg)
	if s.DeepL.APIKey != "k" || s.Language != "auto" || s.OCR.Mode != "subtitles" || !s.Window.AlwaysOnTop {
		t.Errorf("%+v", s)
	}
	if got, _ := normalize(cfg, s, uiLangs); got != cfg {
		t.Errorf("round trip changed the config:\n%+v\n%+v", got, cfg)
	}
	if !strings.EqualFold(s.DeepL.TargetLang, "FR") {
		t.Errorf("target %q", s.DeepL.TargetLang)
	}
}

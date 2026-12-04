// Package config loads and saves transpane's settings.
//
// The file lives in transpane's OWN folder and is never shared with
// deepl-cli or any other program:
//
//	Linux:   $XDG_CONFIG_HOME/transpane/config.json (~/.config/transpane/…)
//	Windows: %AppData%\transpane\config.json
//	macOS:   ~/Library/Application Support/transpane/config.json
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

const AppName = "transpane"

// Config holds every user setting. JSON keys are stable: renaming one
// loses the user's value.
type Config struct {
	DeepL   DeepL   `json:"deepl"`
	OCR     OCR     `json:"ocr"`
	Window  Window  `json:"window"`
	Display Display `json:"display"`
	Debug   Debug   `json:"debug"`
}

type DeepL struct {
	APIKey     string `json:"api_key"`
	Server     string `json:"server"`      // auto | free | pro
	SourceLang string `json:"source_lang"` // "auto" or a DeepL code
	TargetLang string `json:"target_lang"`
	Formality  string `json:"formality"` // default | more | less | prefer_more | prefer_less
	GlossaryID string `json:"glossary_id"`
}

type OCR struct {
	TesseractPath string `json:"tesseract_path"` // "" = search PATH
	// Lang is a Tesseract spec ("deu", "deu+eng"); "" = follow the DeepL
	// source language, or FallbackLang when it is "auto".
	Lang         string `json:"lang"`
	FallbackLang string `json:"fallback_lang"`
	Mode         string `json:"mode"` // subtitles | auto | none
	PSM          int    `json:"psm"`
}

type Window struct {
	// X and Y are the window's position (logical pixels; negative on a
	// monitor left of or above the primary one). They mean nothing until
	// PositionSaved is true: the window then starts centred.
	X             int  `json:"x"`
	Y             int  `json:"y"`
	PositionSaved bool `json:"position_saved"`
	// Width and Height are the frame's size, without the result panel.
	Width       int  `json:"width"`
	Height      int  `json:"height"`
	AlwaysOnTop bool `json:"always_on_top"`
	// HideOnCapture says when the window is hidden (~80 ms) while the area
	// is captured: auto (no compositor, or the window shows up in the
	// capture) | always | never.
	HideOnCapture string `json:"hide_on_capture"`
}

type Display struct {
	// Language is the UI language: "auto" (follow the OS) or en | fr | de.
	Language        string `json:"language"`
	Result          string `json:"result"` // panel | tooltip | overlay
	CopyToClipboard bool   `json:"copy_to_clipboard"`
	AutoRetranslate bool   `json:"auto_retranslate"`
	TrayIcon        bool   `json:"tray_icon"`
	Hotkey          string `json:"hotkey"`
}

// Debug holds developer options, all off by default.
type Debug struct {
	// SaveCaptures writes every capture as a PNG to the cache folder
	// (UserCacheDir/transpane/captures). Off by default: what the user
	// translates must not pile up on disk.
	SaveCaptures bool `json:"save_captures"`
	// LogHotkey logs every press of the shortcut's keys (keycode, modifier
	// state, layout group, taken or passed on).
	LogHotkey bool `json:"log_hotkey"`
}

// DefaultHotkey is the Translate shortcut on first launch. Super+Shift is
// left alone by browsers and terminals (Ctrl+Shift+T reopens a tab).
const DefaultHotkey = "Super+Shift+T"

// Default returns the settings used on first launch.
func Default() Config {
	return Config{
		DeepL:   DeepL{Server: "auto", SourceLang: "auto", TargetLang: "FR", Formality: "default"},
		OCR:     OCR{FallbackLang: "eng+deu+fra", Mode: "subtitles", PSM: 6},
		Window:  Window{Width: 760, Height: 170, AlwaysOnTop: true, HideOnCapture: "auto"},
		Display: Display{Language: "auto", Result: "panel", TrayIcon: true, Hotkey: DefaultHotkey},
	}
}

// Path returns the absolute path of the config file.
func Path() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("could not find the config folder: %w", err)
	}
	return filepath.Join(dir, AppName, "config.json"), nil
}

// Load reads the config file. A missing file is not an error: the
// defaults are returned. Keys missing from the file keep their default.
func Load() (Config, error) {
	cfg := Default()
	p, err := Path()
	if err != nil {
		return cfg, err
	}
	data, err := os.ReadFile(p)
	if errors.Is(err, fs.ErrNotExist) {
		return cfg, nil
	}
	if err != nil {
		return cfg, err
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		return Default(), fmt.Errorf("invalid config file %s: %w", p, err)
	}
	return cfg, nil
}

// Save writes the config atomically, readable by the user only (it holds
// the API key).
func Save(cfg Config) error {
	p, err := Path()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(p), "config-*.json")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) // no-op once renamed
	// os.CreateTemp creates the file with mode 0600, so the key stays private.
	if _, err := tmp.Write(append(data, '\n')); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), p)
}

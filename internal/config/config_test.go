package config

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func useTempConfigDir(t *testing.T) string {
	t.Helper()
	if runtime.GOOS != "linux" {
		t.Skip("relies on XDG_CONFIG_HOME")
	}
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	return dir
}

func TestPathIsOwnFolder(t *testing.T) {
	dir := useTempConfigDir(t)
	p, err := Path()
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(dir, "transpane", "config.json"); p != want {
		t.Errorf("Path() = %q, want %q", p, want)
	}
	if strings.Contains(p, "deepl-cli") {
		t.Error("must never share deepl-cli's config")
	}
}

func TestLoadMissingReturnsDefaults(t *testing.T) {
	useTempConfigDir(t)
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg != Default() {
		t.Errorf("got %+v", cfg)
	}
}

func TestSaveLoadRoundTrip(t *testing.T) {
	useTempConfigDir(t)
	cfg := Default()
	cfg.DeepL.APIKey = "secret:fx"
	cfg.DeepL.TargetLang = "EN-GB"
	cfg.Window.X, cfg.Window.Y = 315, 656
	cfg.Debug.SaveCaptures = true
	if err := Save(cfg); err != nil {
		t.Fatal(err)
	}
	got, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if got != cfg {
		t.Errorf("round trip: got %+v, want %+v", got, cfg)
	}
	p, _ := Path()
	st, err := os.Stat(p)
	if err != nil {
		t.Fatal(err)
	}
	if st.Mode().Perm() != 0o600 {
		t.Errorf("config mode = %v, want 0600", st.Mode().Perm())
	}
}

func TestLoadKeepsDefaultsForMissingKeys(t *testing.T) {
	dir := useTempConfigDir(t)
	p := filepath.Join(dir, "transpane", "config.json")
	os.MkdirAll(filepath.Dir(p), 0o700)
	os.WriteFile(p, []byte(`{"deepl":{"api_key":"k"}}`), 0o600)
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.DeepL.APIKey != "k" || cfg.DeepL.TargetLang != "FR" || cfg.OCR.Mode != "subtitles" || cfg.Debug.SaveCaptures {
		t.Errorf("got %+v", cfg)
	}
}

// The shortcut is the user's choice: Load keeps it as written, including
// Ctrl+Shift+T (the default until step 3) and "" (no shortcut).
func TestLoadKeepsHotkey(t *testing.T) {
	dir := useTempConfigDir(t)
	p := filepath.Join(dir, "transpane", "config.json")
	os.MkdirAll(filepath.Dir(p), 0o700)
	for _, in := range []string{"Ctrl+Shift+T", "Ctrl+Alt+Y", ""} {
		os.WriteFile(p, []byte(`{"display":{"hotkey":"`+in+`"}}`), 0o600)
		cfg, err := Load()
		if err != nil {
			t.Fatal(err)
		}
		if cfg.Display.Hotkey != in {
			t.Errorf("hotkey %q → %q", in, cfg.Display.Hotkey)
		}
	}
}

// A config from before position_saved (x and y at -1) starts centred, and a
// saved negative position (monitor left of the primary one) is kept.
func TestWindowPosition(t *testing.T) {
	dir := useTempConfigDir(t)
	p := filepath.Join(dir, "transpane", "config.json")
	os.MkdirAll(filepath.Dir(p), 0o700)
	os.WriteFile(p, []byte(`{"window":{"x":-1,"y":-1,"width":800}}`), 0o600)
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Window.PositionSaved || cfg.Window.Width != 800 || cfg.Window.Height != Default().Window.Height {
		t.Errorf("old config: got %+v", cfg.Window)
	}
	cfg.Window.X, cfg.Window.Y, cfg.Window.PositionSaved = -1920, -40, true
	if err := Save(cfg); err != nil {
		t.Fatal(err)
	}
	got, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if got.Window != cfg.Window {
		t.Errorf("round trip: got %+v, want %+v", got.Window, cfg.Window)
	}
}

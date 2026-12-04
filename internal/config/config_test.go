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

func TestLoadUpgradesOldDefaultHotkey(t *testing.T) {
	dir := useTempConfigDir(t)
	p := filepath.Join(dir, "transpane", "config.json")
	os.MkdirAll(filepath.Dir(p), 0o700)
	for in, want := range map[string]string{
		"Ctrl+Shift+T": DefaultHotkey,
		"Ctrl+Alt+Y":   "Ctrl+Alt+Y",
		"":             "",
	} {
		os.WriteFile(p, []byte(`{"display":{"hotkey":"`+in+`"}}`), 0o600)
		cfg, err := Load()
		if err != nil {
			t.Fatal(err)
		}
		if cfg.Display.Hotkey != want {
			t.Errorf("hotkey %q → %q, want %q", in, cfg.Display.Hotkey, want)
		}
	}
}

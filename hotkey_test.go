package main

import (
	"fmt"
	"runtime"
	"slices"
	"testing"
	"time"

	"github.com/mikachou/transpane/internal/config"
	"github.com/mikachou/transpane/internal/hotkey"
	"github.com/mikachou/transpane/internal/i18n"
)

// fakeWindow is minimised until it has been restored and polled
// restoredAfter times.
type fakeWindow struct {
	minimised     bool
	restored      bool
	restoredAfter int
	log           *[]string
}

func (w *fakeWindow) IsMinimised() bool {
	if w.restored && w.minimised {
		if w.restoredAfter == 0 {
			w.minimised = false
		} else {
			w.restoredAfter--
		}
	}
	return w.minimised
}

func (w *fakeWindow) RestoreInactive() {
	w.restored = true
	*w.log = append(*w.log, "restore")
}

func TestWhenShown(t *testing.T) {
	tests := []struct {
		name          string
		minimised     bool
		restoredAfter int
		wantSlept     time.Duration
		wantLog       []string
	}{
		{"visible: fire at once", false, 0, 0, []string{"fire"}},
		{"minimised: restore, wait, fire", true, 3, 3*restorePoll + restoreSettle, []string{"restore", "fire"}},
		{"never restored: give up after the timeout", true, 1000, restoreTimeout + restoreSettle, []string{"restore", "fire"}},
	}
	for _, tt := range tests {
		var log []string
		var slept time.Duration
		w := &fakeWindow{minimised: tt.minimised, restoredAfter: tt.restoredAfter, log: &log}
		whenShown(w, func(d time.Duration) { slept += d }, func() { log = append(log, "fire") })
		if slept != tt.wantSlept {
			t.Errorf("%s: slept %v, want %v", tt.name, slept, tt.wantSlept)
		}
		if len(log) != len(tt.wantLog) || (len(log) > 0 && log[0] != tt.wantLog[0]) {
			t.Errorf("%s: log %v, want %v", tt.name, log, tt.wantLog)
		}
	}
}

// fakeGrabs stands for the X server: a key can be grabbed once, and keys in
// taken belong to another application.
type fakeGrabs struct {
	bound map[string]bool
	taken map[string]bool
	log   []string
}

func (g *fakeGrabs) bind(accel string, _ func(), _ bool) (func(), error) {
	if g.taken[accel] || g.bound[accel] {
		g.log = append(g.log, "refused "+accel)
		return nil, fmt.Errorf("%w: %s", hotkey.ErrTaken, accel)
	}
	g.bound[accel] = true
	g.log = append(g.log, "bind "+accel)
	return func() {
		delete(g.bound, accel)
		g.log = append(g.log, "release "+accel)
	}, nil
}

func newHotkeyApp(t *testing.T, accel string) (*App, *fakeGrabs) {
	t.Helper()
	if runtime.GOOS != "linux" {
		t.Skip("relies on XDG_CONFIG_HOME")
	}
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	bundle, err := i18n.Default()
	if err != nil {
		t.Fatal(err)
	}
	g := &fakeGrabs{bound: map[string]bool{}, taken: map[string]bool{}}
	cfg := config.Default()
	cfg.Display.Hotkey = accel
	a := &App{i18n: bundle, cfg: cfg, bind: g.bind}
	a.registerHotkey()
	g.log = nil
	return a, g
}

func TestSetHotkey(t *testing.T) {
	a, g := newHotkeyApp(t, "Super+Shift+T")
	// Binding the same key again works: the old grab is released first.
	st, err := a.SetHotkey("super+shift+t")
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"release Super+Shift+T", "bind Super+Shift+T"}; !slices.Equal(g.log, want) {
		t.Errorf("log %v, want %v", g.log, want)
	}
	if st.Hotkey != "Super+Shift+T" || st.HotkeyStatus == nil || !st.HotkeyStatus.OK {
		t.Errorf("state %+v", st)
	}

	// A new shortcut is canonicalised, bound and saved.
	if _, err := a.SetHotkey("shift+ctrl+y"); err != nil {
		t.Fatal(err)
	}
	saved, _ := config.Load()
	if saved.Display.Hotkey != "Ctrl+Shift+Y" || !g.bound["Ctrl+Shift+Y"] || g.bound["Super+Shift+T"] {
		t.Errorf("saved %q, bound %v", saved.Display.Hotkey, g.bound)
	}

	// "" turns it off.
	if _, err := a.SetHotkey(""); err != nil {
		t.Fatal(err)
	}
	if len(g.bound) != 0 || a.UI().Hotkey != "" {
		t.Errorf("still bound: %v", g.bound)
	}
}

// A shortcut another application owns is refused: the old one is bound
// again and the config is left as it was.
func TestSetHotkeyTakenRestoresOld(t *testing.T) {
	a, g := newHotkeyApp(t, "Super+Shift+T")
	g.taken["Ctrl+Alt+T"] = true
	_, err := a.SetHotkey("Ctrl+Alt+T")
	if code, _ := causeOf(t, err); code != "hotkey_unavailable" {
		t.Errorf("code %q (%v)", code, err)
	}
	if !g.bound["Super+Shift+T"] || a.UI().Hotkey != "Super+Shift+T" {
		t.Errorf("old shortcut not restored: %v %v", g.bound, g.log)
	}
	if st := a.UI().HotkeyStatus; st == nil || !st.OK {
		t.Errorf("status %+v", st)
	}

	_, err = a.SetHotkey("Hyper+T")
	if code, _ := causeOf(t, err); code != "hotkey_invalid" {
		t.Errorf("invalid: code %q", code)
	}
	if !g.bound["Super+Shift+T"] {
		t.Error("an invalid shortcut released the old one")
	}
}

func TestSuspendResumeHotkey(t *testing.T) {
	a, g := newHotkeyApp(t, "Super+Shift+T")
	a.SuspendHotkey()
	a.SuspendHotkey() // twice: still one release
	if g.bound["Super+Shift+T"] {
		t.Fatal("still bound while suspended")
	}
	a.ResumeHotkey()
	a.ResumeHotkey() // twice: still one bind
	if want := []string{"release Super+Shift+T", "bind Super+Shift+T"}; !slices.Equal(g.log, want) {
		t.Errorf("log %v, want %v", g.log, want)
	}

	// Recording ends with SetHotkey: it binds the new one and ends the
	// suspension, so a later Resume (the window closing) binds nothing more.
	a.SuspendHotkey()
	if _, err := a.SetHotkey("Ctrl+Alt+Y"); err != nil {
		t.Fatal(err)
	}
	g.log = nil
	a.ResumeHotkey()
	if len(g.log) != 0 || !g.bound["Ctrl+Alt+Y"] || len(g.bound) != 1 {
		t.Errorf("after SetHotkey: log %v bound %v", g.log, g.bound)
	}
}

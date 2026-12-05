package main

import (
	"errors"
	"log"
	"strings"
	"time"

	"github.com/mikachou/transpane/internal/config"
	"github.com/mikachou/transpane/internal/hotkey"
)

// Events sent to the page.
const (
	eventTranslate = "transpane:translate" // the shortcut was pressed
	eventHotkey    = "transpane:hotkey"    // HotkeyStatus changed
)

// HotkeyStatus says whether the global shortcut is active. Code is the
// "error.<code>" message to show when it is not; Details the Go text.
type HotkeyStatus struct {
	OK      bool   `json:"ok"`
	Code    string `json:"code,omitempty"`
	Details string `json:"details,omitempty"`
}

// hotkeyStatus turns a binding error into a status.
func hotkeyStatus(err error) HotkeyStatus {
	switch {
	case err == nil:
		return HotkeyStatus{OK: true}
	case errors.Is(err, hotkey.ErrInvalid),
		strings.HasPrefix(err.Error(), "invalid global shortcut"): // Wails (Windows)
		return HotkeyStatus{Code: "hotkey_invalid", Details: err.Error()}
	}
	// Refused by the OS: taken by another application.
	return HotkeyStatus{Code: "hotkey_unavailable", Details: err.Error()}
}

// registerHotkey binds Display.Hotkey system-wide (bindHotkey: X11 grab
// on Linux, Wails' RegisterHotKey elsewhere). It runs once the application
// is started (ApplicationStarted). An empty Hotkey disables it.
func (a *App) registerHotkey() {
	a.hotkeyMu.Lock()
	defer a.hotkeyMu.Unlock()
	a.mu.Lock()
	accel := a.cfg.Display.Hotkey
	a.mu.Unlock()
	a.releaseHotkey()
	a.setHotkeyStatus(a.bindNow(accel))
}

// releaseHotkey releases the bound shortcut, if any. hotkeyMu is held.
func (a *App) releaseHotkey() {
	a.mu.Lock()
	unbind := a.unbindHotkey
	a.unbindHotkey, a.hotkey = nil, ""
	a.mu.Unlock()
	if unbind != nil {
		unbind()
	}
}

// bindNow binds accel ("" binds nothing) while none is bound. hotkeyMu is
// held.
func (a *App) bindNow(accel string) error {
	accel = strings.TrimSpace(accel)
	if accel == "" {
		return nil
	}
	a.mu.Lock()
	debug := a.cfg.Debug.LogHotkey
	a.mu.Unlock()
	bind := a.bind
	if bind == nil {
		bind = a.bindHotkey
	}
	unbind, err := bind(accel, a.onHotkey, debug)
	if err != nil {
		log.Printf("hotkey %q: %v", accel, err)
		return err
	}
	a.mu.Lock()
	a.unbindHotkey, a.hotkey = unbind, accel
	a.mu.Unlock()
	return nil
}

// setHotkeyStatus records the outcome of a binding and tells the page.
func (a *App) setHotkeyStatus(err error) {
	st := hotkeyStatus(err)
	a.mu.Lock()
	a.hotkeyStatus = &st
	a.mu.Unlock()
	a.emit(eventHotkey, st)
}

// SetHotkey binds accel as the Translate shortcut ("" turns it off) and
// saves it. The old shortcut is released first, so that binding the same
// key again does not collide with ourselves. If accel cannot be bound, the
// old one is bound again, the config is left as it was and the error says
// why (hotkey_invalid, hotkey_unavailable). It ends a SuspendHotkey.
func (a *App) SetHotkey(accel string) (UIState, error) {
	accel = strings.TrimSpace(accel)
	if accel != "" {
		parsed, err := hotkey.Parse(accel)
		if err != nil {
			return a.UI(), &uiError{code: "hotkey_invalid", err: err}
		}
		accel = parsed.Text
	}
	a.hotkeyMu.Lock()
	defer a.hotkeyMu.Unlock()
	a.mu.Lock()
	old := a.cfg.Display.Hotkey
	a.mu.Unlock()

	a.releaseHotkey()
	if err := a.bindNow(accel); err != nil {
		a.setHotkeyStatus(a.bindNow(old))
		a.mu.Lock()
		a.hotkeySuspended = false
		a.mu.Unlock()
		st := hotkeyStatus(err)
		return a.UI(), &uiError{code: st.Code, err: err}
	}

	a.mu.Lock()
	a.hotkeySuspended = false
	cfg := a.cfg
	cfg.Display.Hotkey = accel
	saveErr := config.Save(cfg)
	if saveErr == nil {
		a.cfg = cfg
	}
	a.mu.Unlock()
	if saveErr != nil {
		// Keep what is bound and what is saved the same.
		a.releaseHotkey()
		a.setHotkeyStatus(a.bindNow(old))
		return a.UI(), &uiError{code: "config_save", err: saveErr}
	}
	a.setHotkeyStatus(nil)
	st := a.UI()
	a.emit(eventUI, st)
	return st, nil
}

// SuspendHotkey releases the shortcut while the settings record a new
// one, so that pressing the current shortcut reaches the page instead of
// starting a translation. ResumeHotkey or SetHotkey ends it; so does
// closing the settings window.
func (a *App) SuspendHotkey() {
	a.hotkeyMu.Lock()
	defer a.hotkeyMu.Unlock()
	a.mu.Lock()
	already := a.hotkeySuspended
	a.hotkeySuspended = true
	a.mu.Unlock()
	if !already {
		a.releaseHotkey()
	}
}

// ResumeHotkey binds the saved shortcut again after SuspendHotkey.
func (a *App) ResumeHotkey() {
	a.hotkeyMu.Lock()
	defer a.hotkeyMu.Unlock()
	a.mu.Lock()
	suspended := a.hotkeySuspended
	a.hotkeySuspended = false
	accel := a.cfg.Display.Hotkey
	a.mu.Unlock()
	if suspended {
		a.setHotkeyStatus(a.bindNow(accel))
	}
}

// onHotkey runs (on its own goroutine) when the shortcut is pressed,
// whichever window has the focus. The page does the translation, since it
// knows where the area is.
func (a *App) onHotkey() {
	if a.busy.Load() || !a.hotkeyPending.CompareAndSwap(false, true) {
		return // a translation is already on its way
	}
	defer a.hotkeyPending.Store(false)
	whenShown(wailsWindow{a}, time.Sleep, func() { a.emit(eventTranslate, nil) })
}

// minimisable is the part of the window whenShown needs.
type minimisable interface {
	IsMinimised() bool
	RestoreInactive()
}

type wailsWindow struct{ a *App }

func (w wailsWindow) IsMinimised() bool { return w.a.window.IsMinimised() }

func (w wailsWindow) RestoreInactive() {
	w.a.mu.Lock()
	onTop := w.a.cfg.Window.AlwaysOnTop
	w.a.mu.Unlock()
	w.a.hidden.Store(true)
	defer w.a.hidden.Store(false)
	restoreInactive(w.a.window, onTop)
}

const (
	restorePoll    = 25 * time.Millisecond
	restoreTimeout = 500 * time.Millisecond
	// restoreSettle lets the compositor paint the screen under the area
	// again once the window is back.
	restoreSettle = 100 * time.Millisecond
)

// whenShown calls fire, first bringing w back from the panel (without
// activating it) if it is minimised: what is under a minimised window
// cannot be captured.
func whenShown(w minimisable, sleep func(time.Duration), fire func()) {
	if w.IsMinimised() {
		w.RestoreInactive()
		for waited := time.Duration(0); waited < restoreTimeout && w.IsMinimised(); waited += restorePoll {
			sleep(restorePoll)
		}
		sleep(restoreSettle)
	}
	fire()
}

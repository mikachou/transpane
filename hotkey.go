package main

import (
	"errors"
	"log"
	"strings"
	"time"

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
	a.mu.Lock()
	accel := strings.TrimSpace(a.cfg.Display.Hotkey)
	debug := a.cfg.Debug.LogHotkey
	a.mu.Unlock()

	var err error
	var unbind func()
	if accel != "" {
		unbind, err = a.bindHotkey(accel, a.onHotkey, debug)
	}
	st := hotkeyStatus(err)
	if err != nil {
		log.Printf("hotkey %q: %v", accel, err)
	}

	a.mu.Lock()
	if a.unbindHotkey != nil {
		a.unbindHotkey()
	}
	a.unbindHotkey = unbind
	if st.OK {
		a.hotkey = accel
	}
	a.hotkeyStatus = &st
	a.mu.Unlock()
	a.app.Event.Emit(eventHotkey, st)
}

// onHotkey runs (on its own goroutine) when the shortcut is pressed,
// whichever window has the focus. The page does the translation, since it
// knows where the area is.
func (a *App) onHotkey() {
	if a.busy.Load() || !a.hotkeyPending.CompareAndSwap(false, true) {
		return // a translation is already on its way
	}
	defer a.hotkeyPending.Store(false)
	whenShown(wailsWindow{a}, time.Sleep, func() { a.app.Event.Emit(eventTranslate) })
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

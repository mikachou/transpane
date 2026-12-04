package main

import (
	"log"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"github.com/mikachou/transpane/internal/config"
)

// saveDelay is how long the window must stay still before its position
// and size are saved: a drag sends a stream of moves.
const saveDelay = time.Second

// Minimum part of the title bar that must lie on a monitor for a saved
// position to be used: enough to grab it and drag the window back.
const (
	titleBarHeight = 36 // --bar-h in style.css
	minVisibleW    = 40
	minVisibleH    = 20
)

// placement is the window frame waiting to be saved.
type placement struct {
	timer   *time.Timer
	pending bool
	frame   application.Rect // bounds without the result panel
}

// titleBarVisible reports whether enough of the title bar of a window at
// frame lies on one of the screens to drag it.
func titleBarVisible(frame application.Rect, screens []application.Rect) bool {
	bar := application.Rect{X: frame.X, Y: frame.Y, Width: frame.Width, Height: min(titleBarHeight, frame.Height)}
	for _, s := range screens {
		w := min(bar.X+bar.Width, s.X+s.Width) - max(bar.X, s.X)
		h := min(bar.Y+bar.Height, s.Y+s.Height) - max(bar.Y, s.Y)
		if w >= min(minVisibleW, bar.Width) && h >= min(minVisibleH, bar.Height) {
			return true
		}
	}
	return false
}

// frameToConfig stores frame as the window's saved position and size.
func frameToConfig(w config.Window, frame application.Rect) config.Window {
	w.X, w.Y, w.Width, w.Height = frame.X, frame.Y, frame.Width, frame.Height
	w.PositionSaved = true
	return w
}

// trackWindow saves the window's position and size (without the result
// panel) once it has stopped moving.
func (a *App) trackWindow() {
	a.window.OnWindowEvent(events.Common.WindowDidMove, func(*application.WindowEvent) { a.windowChanged() })
	a.window.OnWindowEvent(events.Common.WindowDidResize, func(*application.WindowEvent) { a.windowChanged() })
}

// currentFrame returns the window's frame, or false when it must not be
// saved: minimised, or hidden for a capture or a restore. It calls the
// window, so a.winMu is held and a.mu is not (see App).
func (a *App) currentFrame() (application.Rect, bool) {
	if a.hidden.Load() || a.window.IsMinimised() {
		return application.Rect{}, false
	}
	f := withoutPanel(a.window.Bounds(), a.panel)
	return f, f.Width > 0 && f.Height > 0
}

// frame reads the window's frame (see currentFrame) under a.winMu.
func (a *App) frame() (application.Rect, bool) {
	a.winMu.Lock()
	defer a.winMu.Unlock()
	return a.currentFrame()
}

func (a *App) windowChanged() {
	f, ok := a.frame()
	if !ok {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.place.frame, a.place.pending = f, true
	if a.place.timer != nil {
		a.place.timer.Stop()
	}
	a.place.timer = time.AfterFunc(saveDelay, a.savePlacement)
}

// savePlacement saves the frame once the window is still. It reads the
// bounds again (before taking a.mu): GTK reports them late after SetBounds.
func (a *App) savePlacement() {
	f, ok := a.frame()
	a.mu.Lock()
	defer a.mu.Unlock()
	if !a.place.pending {
		return
	}
	if ok {
		a.place.frame = f
	}
	a.flushPlacement()
}

// flushPlacement writes the pending frame, if any. a.mu is held. It runs
// at shutdown too, when the window may be gone: it uses the last frame and
// never calls the window.
func (a *App) flushPlacement() {
	if !a.place.pending {
		return
	}
	if a.place.timer != nil {
		a.place.timer.Stop()
	}
	a.place.pending = false
	cfg := a.cfg
	cfg.Window = frameToConfig(cfg.Window, a.place.frame)
	if err := config.Save(cfg); err != nil {
		log.Printf("saving the window position: %v", err)
		return
	}
	a.cfg = cfg
}

// shutdown saves what is pending (Options.OnShutdown).
func (a *App) shutdown() {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.flushPlacement()
}

// checkPlacement centres the window when its saved position is on no
// connected monitor any more (ApplicationStarted).
func (a *App) checkPlacement() {
	a.mu.Lock()
	saved := a.cfg.Window.PositionSaved
	a.mu.Unlock()
	if !saved || a.window == nil {
		return
	}
	var screens []application.Rect
	for _, s := range a.app.Screen.GetAll() {
		if s != nil {
			screens = append(screens, s.Bounds)
		}
	}
	if len(screens) == 0 {
		return // unknown layout: leave it
	}
	if b := a.window.Bounds(); !titleBarVisible(b, screens) {
		log.Printf("window at %d,%d is on no monitor: centring it", b.X, b.Y)
		a.window.Center()
	}
}

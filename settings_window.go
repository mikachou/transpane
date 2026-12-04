package main

import (
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

// OpenSettings shows the settings window, creating it the first time. It
// is a normal, decorated window that takes the focus (the key is typed in
// it) and stays above the main window, which is always on top too.
// Closing it does not quit; closing the main window closes it.
// settingsMu is held across window calls, a.mu only to read the title
// (see the locking rule on App).
func (a *App) OpenSettings() {
	if a.app == nil {
		return
	}
	a.settingsMu.Lock()
	defer a.settingsMu.Unlock()
	if w := a.settingsWin; w != nil {
		w.Show()
		w.Focus()
		return
	}
	a.mu.Lock()
	title := a.i18n.T(a.i18n.Resolve(a.cfg.Display.Language), "settings.window_title", nil)
	a.mu.Unlock()

	opts := application.WebviewWindowOptions{
		Name:             "settings",
		Title:            title,
		Width:            500,
		Height:           720,
		MinWidth:         380,
		MinHeight:        420,
		AlwaysOnTop:      true,
		URL:              "/settings.html",
		BackgroundColour: application.NewRGB(0x16, 0x18, 0x1d),
		InitialPosition:  application.WindowCentered,
	}
	if a.window != nil {
		if s, err := a.window.GetScreen(); err == nil && s != nil {
			opts.Screen = s // centred on the main window's monitor
		}
	}
	w := a.app.Window.NewWithOptions(opts)
	w.OnWindowEvent(events.Common.WindowClosing, func(*application.WindowEvent) {
		a.settingsMu.Lock()
		if a.settingsWin == w {
			a.settingsWin = nil
		}
		a.settingsMu.Unlock()
		// Closed while recording a shortcut: bind the saved one again.
		a.ResumeHotkey()
	})
	a.settingsWin = w
}

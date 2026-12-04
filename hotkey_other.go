//go:build !linux

package main

// bindHotkey registers accel with Wails' GlobalShortcut (RegisterHotKey on
// Windows; "Super" is MOD_WIN).
func (a *App) bindHotkey(accel string, fire func(), _ bool) (func(), error) {
	if err := a.app.GlobalShortcut.Register(accel, fire); err != nil {
		return nil, err
	}
	return func() { _ = a.app.GlobalShortcut.Unregister(accel) }, nil
}

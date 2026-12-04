//go:build linux

package main

import (
	"log"

	"github.com/mikachou/transpane/internal/hotkey"
)

// bindHotkey grabs accel on the X11 root window with internal/hotkey,
// which handles several keyboard layouts (Wails' X11 backend only grabs the
// key's position in the first layout). debug logs every press.
func (a *App) bindHotkey(accel string, fire func(), debug bool) (func(), error) {
	var o hotkey.Options
	if debug {
		o.Logf = log.Printf
	}
	g, info, err := hotkey.New(accel, fire, o)
	log.Printf("hotkey %q: %s", accel, info)
	if err != nil {
		return nil, err
	}
	return g.Close, nil
}

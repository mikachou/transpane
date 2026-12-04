//go:build !windows

package main

import (
	"image"
	"math"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// physicalBounds returns the window's bounds in physical screen pixels (X11
// root window coordinates).
//
// GTK reports logical pixels, and Wails' PhysicalBounds does not scale them
// on Linux. On X11 the GDK scale factor (GDK_SCALE, Xfce's window scaling)
// is one integer for every monitor, and root coordinates are the logical
// ones times that factor.
func physicalBounds(w *application.WebviewWindow) image.Rectangle {
	b := w.Bounds()
	scale := 1.0
	if s, err := w.GetScreen(); err == nil && s != nil && s.ScaleFactor > 0 {
		scale = float64(s.ScaleFactor)
	}
	px := func(v int) int { return int(math.Round(float64(v) * scale)) }
	return image.Rect(px(b.X), px(b.Y), px(b.X+b.Width), px(b.Y+b.Height))
}

package main

import (
	"image"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// physicalBounds returns the window's bounds in physical screen pixels
// (virtual-screen coordinates): GetWindowRect, exact even on a monitor with
// a fractional scale, since Wails makes the process per-monitor DPI aware.
// The window is frameless, so this is also the web view's rectangle.
func physicalBounds(w *application.WebviewWindow) image.Rectangle {
	b := w.PhysicalBounds()
	return image.Rect(b.X, b.Y, b.X+b.Width, b.Y+b.Height)
}

package main

import (
	"image"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/w32"
)

// physicalBounds returns the window's bounds in physical screen pixels
// (virtual-screen coordinates): GetWindowRect, exact even on a monitor with
// a fractional scale, since Wails makes the process per-monitor DPI aware.
// The window is frameless, so this is also the web view's rectangle.
func physicalBounds(w *application.WebviewWindow) image.Rectangle {
	b := w.PhysicalBounds()
	return image.Rect(b.X, b.Y, b.X+b.Width, b.Y+b.Height)
}

// Wails' Show and UnMinimise use SW_SHOW / SW_RESTORE, which activate the
// window and take the focus from the video player. These work on the HWND
// directly. The WebView2 controller is never hidden, so it needs no Show.

func nativeHWND(w *application.WebviewWindow) w32.HWND {
	return w32.HWND(uintptr(w.NativeWindow()))
}

// hideWindow hides w (capture.Grab, while the area is captured).
func hideWindow(w *application.WebviewWindow) {
	if h := nativeHWND(w); h != 0 {
		application.InvokeSync(func() { w32.ShowWindow(h, w32.SW_HIDE) })
	}
}

// showInactive shows w again without activating it.
func showInactive(w *application.WebviewWindow) {
	if h := nativeHWND(w); h != 0 {
		application.InvokeSync(func() { w32.ShowWindow(h, w32.SW_SHOWNA) })
	}
}

// restoreInactive brings w back from the taskbar without activating it
// (HWND_TOPMOST is kept, so alwaysOnTop needs no work).
func restoreInactive(w *application.WebviewWindow, _ bool) {
	if h := nativeHWND(w); h != 0 {
		application.InvokeSync(func() { w32.ShowWindow(h, w32.SW_SHOWNOACTIVATE) })
	}
}

//go:build linux && gtk3

package main

/*
#cgo pkg-config: gtk+-3.0
#include <gtk/gtk.h>
#include <gdk/gdkx.h>

// Before the window is mapped again: it must not take the focus from the
// window the user is working in (the video player). focus_on_map FALSE and
// a _NET_WM_USER_TIME of 0 ask the window manager not to focus it; xfwm4
// honours both. accept_focus FALSE (WM_HINTS input = False) is a belt and
// braces for the remap, undone shortly after by tp_accept_focus.
static void tp_no_focus(void *p) {
	GtkWindow *w = GTK_WINDOW(p);
	gtk_window_set_focus_on_map(w, FALSE);
	gtk_window_set_accept_focus(w, FALSE);
	GdkWindow *g = gtk_widget_get_window(GTK_WIDGET(w));
	if (g != NULL && GDK_IS_X11_WINDOW(g)) {
		gdk_x11_window_set_user_time(g, 0);
	}
}

static void tp_accept_focus(void *p) {
	gtk_window_set_accept_focus(GTK_WINDOW(p), TRUE);
}

static void tp_deiconify(void *p) {
	gtk_window_deiconify(GTK_WINDOW(p));
}
*/
import "C"

import (
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// acceptFocusDelay is how long after a remap the window accepts the focus
// again (so that clicking it still focuses it, e.g. for the settings).
const acceptFocusDelay = 500 * time.Millisecond

var (
	acceptMu    sync.Mutex
	acceptTimer *time.Timer
)

// noFocus prepares w to be mapped without taking the focus, and gives the
// focus back to it acceptFocusDelay later.
func noFocus(w *application.WebviewWindow) {
	p := w.NativeWindow()
	if p == nil {
		return
	}
	application.InvokeSync(func() { C.tp_no_focus(p) })
	acceptMu.Lock()
	defer acceptMu.Unlock()
	if acceptTimer != nil {
		acceptTimer.Stop()
	}
	acceptTimer = time.AfterFunc(acceptFocusDelay, func() {
		application.InvokeSync(func() { C.tp_accept_focus(p) })
	})
}

// hideWindow hides w (capture.Grab, while the area is captured).
func hideWindow(w *application.WebviewWindow) { w.Hide() }

// showInactive shows w again without activating it. On GTK3 Wails' Show is
// gtk_widget_show_all, which maps the window: noFocus comes first.
func showInactive(w *application.WebviewWindow) {
	noFocus(w)
	w.Show()
}

// restoreInactive brings w back from the panel (minimised) without
// activating it. Wails' UnMinimise is gtk_window_present, which does, and
// even a plain gtk_window_deiconify of the mapped, iconic window gets the
// focus from xfwm4. So the window takes the same path as a capture's
// hide/show, which xfwm4 does not focus: it is withdrawn, de-iconified
// while unmapped (GTK only clears its "iconify on map" flag then), and
// mapped again as a normal window, where it was. GTK forgets "keep above"
// on the way (the WM drops the state of a withdrawn window), so it is set
// again.
func restoreInactive(w *application.WebviewWindow, alwaysOnTop bool) {
	p := w.NativeWindow()
	if p == nil {
		return
	}
	x, y := w.Position()
	w.Hide()
	application.InvokeSync(func() { C.tp_deiconify(p) })
	showInactive(w)
	w.SetPosition(x, y) // the WM may place it anew (see hider.Show)
	w.SetAlwaysOnTop(alwaysOnTop)
}

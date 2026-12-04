//go:build !windows && !(linux && gtk3)

package main

import "github.com/wailsapp/wails/v3/pkg/application"

// Builds without -tags gtk3 (GTK4, unsupported: see gtk_linux.go) use the
// plain Wails calls, which may give the window the focus.

func hideWindow(w *application.WebviewWindow)              { w.Hide() }
func showInactive(w *application.WebviewWindow)            { w.Show() }
func restoreInactive(w *application.WebviewWindow, _ bool) { w.UnMinimise() }

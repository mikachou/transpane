//go:build linux && !gtk3

package main

import "log"

// Wails v3.1 defaults to GTK4 on Linux, where it does not implement
// transparent windows (setTransparent is a no-op): the interior would be
// opaque. Build with -tags gtk3 (WebKitGTK 4.1).
func init() {
	log.Println("warning: built without -tags gtk3; the window interior will not be transparent (go run -tags gtk3 .)")
}

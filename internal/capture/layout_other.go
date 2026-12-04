//go:build !linux

package capture

import (
	"image"

	"github.com/kbinani/screenshot"
)

// platformLayout lists the monitors. On Windows they are in virtual-screen
// coordinates, the same space as GetWindowRect and kbinani/screenshot (the
// process is per-monitor DPI aware, so these are physical pixels), and the
// desktop window manager always composites.
func platformLayout() (Layout, error) {
	l := Layout{Composited: true}
	for i := range screenshot.NumActiveDisplays() {
		if b := screenshot.GetDisplayBounds(i); !b.Empty() {
			l.Displays = append(l.Displays, b)
		}
	}
	l.Origin = image.Point{}
	return l, nil
}

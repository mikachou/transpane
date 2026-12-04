// Package capture grabs a rectangle of the screen.
//
// Screen coordinates are physical pixels in the desktop's own space: the X11
// root window on Linux, the virtual screen on Windows (both span every
// monitor). Viewport converts the web view's CSS pixels into that space.
package capture

import (
	"errors"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"time"

	"github.com/kbinani/screenshot"
)

var (
	// ErrEmptyRect is returned for a rectangle with no area.
	ErrEmptyRect = errors.New("capture: empty rectangle")
	// ErrOffScreen is returned when the rectangle lies on no monitor.
	ErrOffScreen = errors.New("capture: the area is outside every screen")
)

// DefaultHideDelay is how long Grab waits after hiding the window, so that
// the screen is repainted without it.
const DefaultHideDelay = 80 * time.Millisecond

// Layout describes the screens.
type Layout struct {
	// Displays are the monitors' bounds, in screen coordinates.
	Displays []image.Rectangle
	// Origin is the point screenshot.CaptureRect calls (0, 0): on X11 it is
	// the first Xinerama screen (the primary monitor), not the root window.
	Origin image.Point
	// Composited is true when a compositor draws the windows, so that the
	// transparent interior shows what is under it. Without one (xfwm4's
	// compositor off), the interior is opaque black.
	Composited bool
}

// HideMode says when Grab hides the window during the capture.
type HideMode string

const (
	// HideAuto hides the window when there is no compositor, or when a first
	// capture comes out uniform (what an opaque window gives).
	HideAuto   HideMode = "auto"
	HideAlways HideMode = "always"
	HideNever  HideMode = "never"
)

// Window is the application window, as far as Grab needs it.
type Window interface {
	Hide()
	Show()
}

// Options control Grab.
type Options struct {
	Hide   HideMode      // "" means HideAuto
	Window Window        // nil: the window is never hidden
	Delay  time.Duration // 0 means DefaultHideDelay
}

// Seams for the tests.
var (
	screenLayout = platformLayout
	shoot        = screenshot.CaptureRect
	sleep        = time.Sleep
)

// Rect captures the screen rectangle r (screen coordinates) without ever
// hiding a window.
func Rect(r image.Rectangle) (*image.RGBA, error) {
	return Grab(r, Options{Hide: HideNever})
}

// Grab captures the screen rectangle r (screen coordinates). The part of r
// outside the monitors is cut off. If the window may show up in the capture
// (see HideMode), it is hidden while the capture is taken.
func Grab(r image.Rectangle, o Options) (*image.RGBA, error) {
	r = r.Canon()
	if r.Empty() {
		return nil, ErrEmptyRect
	}
	l, err := screenLayout()
	if err != nil {
		return nil, err
	}
	r, err = clip(r, l.Displays)
	if err != nil {
		return nil, err
	}
	r = r.Sub(l.Origin)

	mode := o.Hide
	if mode != HideAlways && mode != HideNever {
		mode = HideAuto
	}
	if o.Window == nil {
		mode = HideNever
	}
	if mode == HideAlways || (mode == HideAuto && !l.Composited) {
		return grabHidden(r, o)
	}
	img, err := shoot(r)
	if err != nil || mode != HideAuto || !uniform(img) {
		return img, err
	}
	// Probably our own opaque interior: try again from under the window.
	return grabHidden(r, o)
}

func grabHidden(r image.Rectangle, o Options) (*image.RGBA, error) {
	delay := o.Delay
	if delay <= 0 {
		delay = DefaultHideDelay
	}
	o.Window.Hide()
	defer o.Window.Show()
	sleep(delay)
	return shoot(r)
}

// clip returns the part of r that lies on the displays (the bounding box of
// its intersections with each of them). With no known display, r is kept.
func clip(r image.Rectangle, displays []image.Rectangle) (image.Rectangle, error) {
	if len(displays) == 0 {
		return r, nil
	}
	var out image.Rectangle
	for _, d := range displays {
		out = out.Union(r.Intersect(d))
	}
	if out.Empty() {
		return image.Rectangle{}, ErrOffScreen
	}
	return out, nil
}

// uniform reports whether every pixel of img has the same colour.
func uniform(img *image.RGBA) bool {
	if img == nil || img.Rect.Empty() {
		return false
	}
	b := img.Rect
	first := img.Pix[img.PixOffset(b.Min.X, b.Min.Y):]
	for y := b.Min.Y; y < b.Max.Y; y++ {
		row := img.Pix[img.PixOffset(b.Min.X, y) : img.PixOffset(b.Max.X-1, y)+4]
		for i := 0; i < len(row); i += 4 {
			if row[i] != first[0] || row[i+1] != first[1] || row[i+2] != first[2] {
				return false
			}
		}
	}
	return true
}

// SavePNG writes img to path, creating the parent folders.
func SavePNG(img image.Image, path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	if err := png.Encode(f, img); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

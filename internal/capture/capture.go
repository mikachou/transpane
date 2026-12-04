// Package capture grabs a rectangle of the screen.
//
// Coordinates are physical pixels in the virtual desktop (all monitors).
// This is the minimal version used by the window prototype; HiDPI and
// multi-monitor handling come with step 2.
package capture

import (
	"errors"
	"image"
	"image/png"
	"os"
	"path/filepath"

	"github.com/kbinani/screenshot"
)

// ErrEmptyRect is returned for a rectangle with no area.
var ErrEmptyRect = errors.New("capture: empty rectangle")

// Rect captures the screen rectangle r (physical pixels).
func Rect(r image.Rectangle) (*image.RGBA, error) {
	r = r.Canon()
	if r.Empty() {
		return nil, ErrEmptyRect
	}
	return screenshot.CaptureRect(r)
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

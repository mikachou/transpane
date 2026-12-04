package capture

import (
	"fmt"
	"image"
	"math"
)

// Area is a rectangle in CSS pixels, relative to the web view's viewport
// (what getBoundingClientRect returns).
type Area struct {
	X, Y, Width, Height float64
}

// Viewport maps the web view's CSS pixels onto the screen. The window is
// frameless, so the web view fills it: the ratio between the two sizes is the
// scale (HiDPI factor times any zoom of the page).
type Viewport struct {
	CSSWidth, CSSHeight float64         // window.innerWidth, window.innerHeight
	Window              image.Rectangle // the window's bounds, physical screen pixels
}

// edgeSlack absorbs floating-point noise when rounding (2.0000001 is 2).
const edgeSlack = 0.01

// ToPhysical converts a into screen coordinates. The edges are rounded
// inwards, so that a pixel only partly inside a (a border at a fractional
// scale) is left out. a is clipped to the viewport.
func (v Viewport) ToPhysical(a Area) (image.Rectangle, error) {
	for _, f := range []float64{v.CSSWidth, v.CSSHeight, a.X, a.Y, a.Width, a.Height} {
		if math.IsNaN(f) || math.IsInf(f, 0) {
			return image.Rectangle{}, fmt.Errorf("capture: invalid geometry %+v in %+v", a, v)
		}
	}
	if v.CSSWidth <= 0 || v.CSSHeight <= 0 || v.Window.Empty() {
		return image.Rectangle{}, fmt.Errorf("capture: invalid viewport %+v", v)
	}
	sx := float64(v.Window.Dx()) / v.CSSWidth
	sy := float64(v.Window.Dy()) / v.CSSHeight
	x0 := math.Max(a.X, 0)
	y0 := math.Max(a.Y, 0)
	x1 := math.Min(a.X+a.Width, v.CSSWidth)
	y1 := math.Min(a.Y+a.Height, v.CSSHeight)
	// Not image.Rect, which would swap the edges of an inverted (empty) area.
	r := image.Rectangle{
		Min: v.Window.Min.Add(image.Pt(int(math.Ceil(x0*sx-edgeSlack)), int(math.Ceil(y0*sy-edgeSlack)))),
		Max: v.Window.Min.Add(image.Pt(int(math.Floor(x1*sx+edgeSlack)), int(math.Floor(y1*sy+edgeSlack)))),
	}
	if r.Dx() <= 0 || r.Dy() <= 0 {
		return image.Rectangle{}, ErrEmptyRect
	}
	return r, nil
}

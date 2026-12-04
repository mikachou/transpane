package ocr

import "image"

// despeckle removes from a black-on-white image the specks and bars that
// are not text, so that they do not lower Tesseract's confidence in the
// line next to them (in subtitles mode, bright background details such as
// a white horizon line or a sunlit texture survive the mask).
//
// unit is the upscale factor applied before (one source pixel). Components
// at least 4 units tall (letter bodies) are kept unless they are long thin
// bars. Smaller ones are kept only when they look like i/ü dots, periods,
// commas or hyphens: at least 2 units in each direction, solid (60 % of
// their box is ink), not much wider than tall, and next to a letter body
// (within 5 units). Real noise is sparse or isolated.
func despeckle(g *image.Gray, unit int) {
	if unit < 1 {
		unit = 1
	}
	comps := components(g)
	var bodies []component
	for _, c := range comps {
		if c.body(unit) {
			bodies = append(bodies, c)
		}
	}
	w := g.Bounds().Dx()
	for _, c := range comps {
		if c.body(unit) || (c.mark(unit) && c.near(bodies, 5*unit)) {
			continue
		}
		for _, p := range c.pixels {
			g.Pix[(p/w)*g.Stride+p%w] = 255
		}
	}
}

// component is one 8-connected group of ink pixels.
type component struct {
	box    image.Rectangle
	pixels []int // indexes y*width+x
}

// body: a letter body or a large mark, but not a long thin bar.
func (c component) body(unit int) bool {
	cw, ch := c.box.Dx(), c.box.Dy()
	return ch >= 4*unit && cw < 8*ch
}

// mark: small and solid enough to be a dot, period, comma or hyphen.
func (c component) mark(unit int) bool {
	cw, ch := c.box.Dx(), c.box.Dy()
	solid := len(c.pixels)*10 >= cw*ch*6
	return ch < 4*unit && ch >= 2*unit && cw >= 2*unit && solid && cw < 6*ch
}

// near reports whether c is within d pixels of one of the bodies.
func (c component) near(bodies []component, d int) bool {
	grown := image.Rect(c.box.Min.X-d, c.box.Min.Y-d, c.box.Max.X+d, c.box.Max.Y+d)
	for _, b := range bodies {
		if grown.Overlaps(b.box) {
			return true
		}
	}
	return false
}

// components labels the ink (< 128) pixels of g.
func components(g *image.Gray) []component {
	w, h := g.Bounds().Dx(), g.Bounds().Dy()
	ink := func(i int) bool { return g.Pix[(i/w)*g.Stride+i%w] < 128 }
	seen := make([]bool, w*h)
	var comps []component
	var stack []int
	for start := range seen {
		if seen[start] || !ink(start) {
			continue
		}
		seen[start] = true
		stack = append(stack[:0], start)
		var pixels []int
		x0, y0, x1, y1 := w, h, -1, -1
		for len(stack) > 0 {
			p := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			pixels = append(pixels, p)
			px, py := p%w, p/w
			x0, x1 = min(x0, px), max(x1, px)
			y0, y1 = min(y0, py), max(y1, py)
			for dy := -1; dy <= 1; dy++ {
				for dx := -1; dx <= 1; dx++ {
					nx, ny := px+dx, py+dy
					if nx < 0 || ny < 0 || nx >= w || ny >= h {
						continue
					}
					if n := ny*w + nx; !seen[n] && ink(n) {
						seen[n] = true
						stack = append(stack, n)
					}
				}
			}
		}
		comps = append(comps, component{box: image.Rect(x0, y0, x1+1, y1+1), pixels: pixels})
	}
	return comps
}

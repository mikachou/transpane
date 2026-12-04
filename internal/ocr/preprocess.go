// Package ocr turns a screen capture into text using the Tesseract CLI.
package ocr

import (
	"image"
	"image/color"
)

// Mode selects how a capture is cleaned up before OCR.
type Mode string

const (
	// ModeNone only converts to grayscale and upscales.
	ModeNone Mode = "none"
	// ModeAuto binarises with Otsu's threshold and makes the text dark on light.
	ModeAuto Mode = "auto"
	// ModeSubtitles keeps only bright, colourless pixels (white subtitles)
	// and draws them black on white. Best for video subtitles.
	ModeSubtitles Mode = "subtitles"
)

// Preprocess returns a grayscale image ready for Tesseract: dark text on a
// light background, upscaled so that glyphs are large enough, with a margin.
func Preprocess(src image.Image, mode Mode) *image.Gray {
	var g *image.Gray
	switch mode {
	case ModeSubtitles:
		g = subtitleMask(src)
	default:
		g = toGray(src)
	}

	scale := scaleFor(g.Bounds().Dy())
	g = upscale(g, scale)

	switch mode {
	case ModeSubtitles:
		threshold(g, 128)
		despeckle(g, scale)
	case ModeAuto:
		threshold(g, otsu(g))
		if darkMajority(g) {
			invert(g)
		}
	}
	return pad(g, 16, 255)
}

// scaleFor picks an integer upscale factor: Tesseract reads best when
// capital letters are roughly 30-40 px high.
func scaleFor(h int) int {
	switch {
	case h < 60:
		return 4
	case h < 160:
		return 3
	case h < 400:
		return 2
	default:
		return 1
	}
}

func toGray(src image.Image) *image.Gray {
	b := src.Bounds()
	g := image.NewGray(image.Rect(0, 0, b.Dx(), b.Dy()))
	for y := 0; y < b.Dy(); y++ {
		for x := 0; x < b.Dx(); x++ {
			g.SetGray(x, y, color.GrayModel.Convert(src.At(b.Min.X+x, b.Min.Y+y)).(color.Gray))
		}
	}
	return g
}

// subtitleMask maps "white-ish" pixels (bright and unsaturated) that have
// something dark close by on both sides (see framed) to black, and
// everything else to white, with a soft ramp to keep glyph edges smooth.
func subtitleMask(src image.Image) *image.Gray {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	g := image.NewGray(image.Rect(0, 0, w, h))
	dark := make([]bool, w*h)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			r16, g16, b16, _ := src.At(b.Min.X+x, b.Min.Y+y).RGBA()
			r, gg, bb := int(r16>>8), int(g16>>8), int(b16>>8)
			hi, lo := max(r, gg, bb), min(r, gg, bb)
			luma := (299*r + 587*gg + 114*bb) / 1000
			dark[y*w+x] = luma < darkLuma
			// textness in [0,255]: 255 = certainly subtitle text.
			t := clamp((luma-185)*255/50, 0, 255) // 185 → 0, 235 → 255
			if chroma := hi - lo; chroma > 40 {
				t = t * clamp(255-(chroma-40)*255/50, 0, 255) / 255 // fade out coloured pixels
			}
			g.Pix[y*g.Stride+x] = uint8(255 - t)
		}
	}
	keep := framed(dark, w, h, framedRadius(h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			if !keep[y*w+x] {
				g.Pix[y*g.Stride+x] = 255
			}
		}
	}
	return g
}

// upscale enlarges g by an integer factor with bilinear interpolation.
func upscale(g *image.Gray, f int) *image.Gray {
	if f <= 1 {
		return g
	}
	w, h := g.Bounds().Dx(), g.Bounds().Dy()
	out := image.NewGray(image.Rect(0, 0, w*f, h*f))
	for y := 0; y < h*f; y++ {
		sy := (float64(y)+0.5)/float64(f) - 0.5
		y0 := clamp(int(sy), 0, h-1)
		y1 := clamp(y0+1, 0, h-1)
		fy := sy - float64(y0)
		if fy < 0 {
			fy = 0
		}
		for x := 0; x < w*f; x++ {
			sx := (float64(x)+0.5)/float64(f) - 0.5
			x0 := clamp(int(sx), 0, w-1)
			x1 := clamp(x0+1, 0, w-1)
			fx := sx - float64(x0)
			if fx < 0 {
				fx = 0
			}
			p00 := float64(g.Pix[y0*g.Stride+x0])
			p01 := float64(g.Pix[y0*g.Stride+x1])
			p10 := float64(g.Pix[y1*g.Stride+x0])
			p11 := float64(g.Pix[y1*g.Stride+x1])
			v := p00*(1-fx)*(1-fy) + p01*fx*(1-fy) + p10*(1-fx)*fy + p11*fx*fy
			out.Pix[y*out.Stride+x] = uint8(v + 0.5)
		}
	}
	return out
}

// otsu computes the threshold that best separates the two pixel classes.
func otsu(g *image.Gray) uint8 {
	var hist [256]int
	for _, p := range g.Pix {
		hist[p]++
	}
	total := len(g.Pix)
	var sum float64
	for i, n := range hist {
		sum += float64(i * n)
	}
	var sumB, best float64
	var wB int
	var thr uint8
	for i, n := range hist {
		wB += n
		if wB == 0 {
			continue
		}
		wF := total - wB
		if wF == 0 {
			break
		}
		sumB += float64(i * n)
		mB := sumB / float64(wB)
		mF := (sum - sumB) / float64(wF)
		between := float64(wB) * float64(wF) * (mB - mF) * (mB - mF)
		if between > best {
			best, thr = between, uint8(i)
		}
	}
	return thr
}

func threshold(g *image.Gray, t uint8) {
	for i, p := range g.Pix {
		if p > t {
			g.Pix[i] = 255
		} else {
			g.Pix[i] = 0
		}
	}
}

// darkMajority reports whether most pixels are black, i.e. the background
// is dark and the text light.
func darkMajority(g *image.Gray) bool {
	dark := 0
	for _, p := range g.Pix {
		if p < 128 {
			dark++
		}
	}
	return dark*2 > len(g.Pix)
}

func invert(g *image.Gray) {
	for i, p := range g.Pix {
		g.Pix[i] = 255 - p
	}
}

func pad(g *image.Gray, m int, v uint8) *image.Gray {
	w, h := g.Bounds().Dx(), g.Bounds().Dy()
	out := image.NewGray(image.Rect(0, 0, w+2*m, h+2*m))
	for i := range out.Pix {
		out.Pix[i] = v
	}
	for y := 0; y < h; y++ {
		copy(out.Pix[(y+m)*out.Stride+m:], g.Pix[y*g.Stride:y*g.Stride+w])
	}
	return out
}

func clamp(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

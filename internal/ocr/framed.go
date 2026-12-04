package ocr

// Subtitles are white strokes with something dark right next to them on
// both sides: the box behind them, an outline or a shadow. Bright scenery
// (a window, the sky, a sunlit wall, a horizon line) is not: the inside of
// a bright area has no dark pixel nearby, and its border has dark on one
// side only (also where it meets the subtitle box).

// darkLuma is the luma below which a pixel counts as dark: YouTube's box
// (black at 75 %) stays under ~75 even over a white scene.
const darkLuma = 110

// framedRadius is how far (source pixels) a dark pixel may be from a text
// pixel, on each side: about a stroke width plus the anti-aliasing. It
// grows with the capture height, as the text does.
func framedRadius(h int) int {
	return clamp(h/20, 4, 12)
}

// framed reports, for each pixel of a w × h image, whether a dark pixel
// (dark[i]) lies within r pixels on both sides of it along at least one
// of four directions: horizontal, vertical or one of the diagonals (the
// diagonals keep the joins inside letters such as T or E, which are dark
// on neither side horizontally or vertically).
func framed(dark []bool, w, h, r int) []bool {
	dirs := [8][2]int{{-1, 0}, {1, 0}, {0, -1}, {0, 1}, {-1, -1}, {1, 1}, {1, -1}, {-1, 1}}
	var dist [8][]uint8
	limit := uint8(min(r+1, 255))
	for d, dir := range dirs {
		dist[d] = steps(dark, w, h, dir[0], dir[1], limit)
	}
	out := make([]bool, w*h)
	r8 := uint8(min(r, 255))
	for i := range out {
		for p := 0; p < 8; p += 2 { // opposite directions are paired
			if dist[p][i] <= r8 && dist[p+1][i] <= r8 {
				out[i] = true
				break
			}
		}
	}
	return out
}

// steps returns, for each pixel, how many steps of (dx, dy) lead to the
// nearest dark pixel (0 when it is dark itself), capped at limit.
func steps(dark []bool, w, h, dx, dy int, limit uint8) []uint8 {
	out := make([]uint8, w*h)
	// Visit (x+dx, y+dy) before (x, y).
	y0, y1, sy := 0, h, 1
	if dy > 0 {
		y0, y1, sy = h-1, -1, -1
	}
	x0, x1, sx := 0, w, 1
	if dx > 0 {
		x0, x1, sx = w-1, -1, -1
	}
	for y := y0; y != y1; y += sy {
		for x := x0; x != x1; x += sx {
			i := y*w + x
			if dark[i] {
				continue // 0
			}
			nx, ny := x+dx, y+dy
			if nx < 0 || ny < 0 || nx >= w || ny >= h {
				out[i] = limit
				continue
			}
			out[i] = min(out[ny*w+nx]+1, limit)
		}
	}
	return out
}

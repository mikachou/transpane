package capture

import (
	"errors"
	"image"
	"math"
	"testing"
)

func TestToPhysical(t *testing.T) {
	// The prototype's area: 2 px frame border, 36 px title bar + its 2 px border.
	area := Area{X: 2, Y: 40, Width: 756, Height: 128}
	tests := []struct {
		name string
		v    Viewport
		a    Area
		want image.Rectangle
	}{
		{
			"scale 1",
			Viewport{760, 170, image.Rect(100, 200, 860, 370)},
			area,
			image.Rect(102, 240, 858, 368),
		},
		{
			"scale 2 (GDK_SCALE=2), second monitor",
			Viewport{760, 170, image.Rect(3840+200, 400, 3840+200+1520, 400+340)},
			area,
			image.Rect(3840+204, 480, 3840+200+1516, 736),
		},
		{
			"negative origin (monitor left of the primary)",
			Viewport{760, 170, image.Rect(-1500, -300, -740, -130)},
			area,
			image.Rect(-1498, -260, -742, -132),
		},
		{
			// 1.25: the border ends at 2.5 px, the bar at 50 px, the area at
			// 947.5 and 207.5 px; half pixels go to the border.
			"fractional scale rounds inwards",
			Viewport{760, 168, image.Rect(0, 0, 950, 210)},
			Area{X: 2, Y: 40, Width: 756, Height: 126},
			image.Rect(3, 50, 947, 207),
		},
		{
			"page zoom (CSS px larger than window px)",
			Viewport{380, 85, image.Rect(0, 0, 760, 170)},
			Area{X: 1, Y: 20, Width: 378, Height: 64},
			image.Rect(2, 40, 758, 168),
		},
		{
			"float noise is absorbed",
			Viewport{760, 170, image.Rect(0, 0, 760, 170)},
			Area{X: 1.9999999, Y: 40.0000001, Width: 756.0000002, Height: 127.9999998},
			image.Rect(2, 40, 758, 168),
		},
		{
			"clipped to the viewport",
			Viewport{760, 170, image.Rect(0, 0, 760, 170)},
			Area{X: -10, Y: 100, Width: 1000, Height: 1000},
			image.Rect(0, 100, 760, 170),
		},
	}
	for _, tt := range tests {
		got, err := tt.v.ToPhysical(tt.a)
		if err != nil || got != tt.want {
			t.Errorf("%s: ToPhysical = %v, %v; want %v", tt.name, got, err, tt.want)
		}
	}
}

func TestToPhysicalErrors(t *testing.T) {
	ok := Viewport{760, 170, image.Rect(0, 0, 760, 170)}
	empty := []Area{
		{X: 10, Y: 10, Width: 0, Height: 50},
		{X: 10, Y: 10, Width: 0.4, Height: 50}, // less than one whole pixel
		{X: 800, Y: 10, Width: 50, Height: 50}, // outside the viewport
		{X: 10, Y: 10, Width: -5, Height: 50},
	}
	for _, a := range empty {
		if _, err := ok.ToPhysical(a); !errors.Is(err, ErrEmptyRect) {
			t.Errorf("ToPhysical(%+v): err = %v, want ErrEmptyRect", a, err)
		}
	}
	bad := []struct {
		v Viewport
		a Area
	}{
		{Viewport{0, 170, image.Rect(0, 0, 760, 170)}, Area{0, 0, 10, 10}},
		{Viewport{760, 170, image.Rectangle{}}, Area{0, 0, 10, 10}},
		{ok, Area{math.NaN(), 0, 10, 10}},
		{Viewport{math.Inf(1), 170, image.Rect(0, 0, 760, 170)}, Area{0, 0, 10, 10}},
	}
	for _, b := range bad {
		if _, err := b.v.ToPhysical(b.a); err == nil || errors.Is(err, ErrEmptyRect) {
			t.Errorf("ToPhysical(%+v) in %+v: err = %v, want an invalid-geometry error", b.a, b.v, err)
		}
	}
}

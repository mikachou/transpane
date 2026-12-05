package main

import (
	"testing"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/mikachou/transpane/internal/config"
)

func TestTitleBarVisible(t *testing.T) {
	// The author's kind of layout: a monitor left of the primary one (negative
	// X) and one above it.
	left := application.Rect{X: -1920, Y: 0, Width: 1920, Height: 1080}
	primary := application.Rect{X: 0, Y: 0, Width: 2560, Height: 1440}
	above := application.Rect{X: 0, Y: -1080, Width: 1920, Height: 1080}
	all := []application.Rect{left, primary, above}
	win := func(x, y int) application.Rect { return application.Rect{X: x, Y: y, Width: 760, Height: 170} }

	tests := []struct {
		name    string
		frame   application.Rect
		screens []application.Rect
		want    bool
	}{
		{"primary", win(100, 200), all, true},
		{"left monitor, negative X", win(-1500, 800), all, true},
		{"monitor above, negative Y", win(300, -600), all, true},
		{"straddling two monitors", win(-380, 500), all, true},
		{"left monitor unplugged", win(-1500, 800), []application.Rect{primary}, false},
		{"only a sliver of the title bar shows", win(2560-30, 100), []application.Rect{primary}, false},
		{"title bar off the top, body on screen", win(100, -100), []application.Rect{primary}, false},
		{"title bar just reachable", win(-760+50, 0), []application.Rect{primary}, true},
	}
	for _, tt := range tests {
		if got := titleBarVisible(tt.frame, tt.screens); got != tt.want {
			t.Errorf("%s: got %v, want %v", tt.name, got, tt.want)
		}
	}
}

// The saved size and position are the frame's, without the result panel,
// whether the panel is below the area or above the title bar.
func TestFrameWithoutPanel(t *testing.T) {
	frame := application.Rect{X: 100, Y: 850, Width: 760, Height: 170}
	work := application.Rect{X: 0, Y: 0, Width: 1920, Height: 1050}
	for _, y := range []int{200, 850} { // panel below, panel above
		frame.Y = y
		grown, p := placePanel(frame, work, 120)
		got := frameToConfig(config.Default().Window, withoutPanel(grown, p))
		if got.X != frame.X || got.Y != frame.Y || got.Width != frame.Width || got.Height != frame.Height || !got.PositionSaved {
			t.Errorf("panel above=%v: saved %+v, want the frame %+v", p.above, got, frame)
		}
	}
}

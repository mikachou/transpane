package main

import (
	"testing"

	"github.com/wailsapp/wails/v3/pkg/application"
)

func TestPlacePanel(t *testing.T) {
	work := application.Rect{X: 0, Y: 0, Width: 1920, Height: 1050} // panel at the bottom
	tests := []struct {
		name  string
		base  application.Rect
		work  application.Rect
		h     int
		want  application.Rect
		above bool
	}{
		{"room below", application.Rect{X: 100, Y: 200, Width: 760, Height: 170}, work, 120,
			application.Rect{X: 100, Y: 200, Width: 760, Height: 290}, false},
		{"bottom of the screen: above", application.Rect{X: 100, Y: 850, Width: 760, Height: 170}, work, 120,
			application.Rect{X: 100, Y: 730, Width: 760, Height: 290}, true},
		{"no room anywhere: below", application.Rect{X: 0, Y: 50, Width: 760, Height: 990}, work, 120,
			application.Rect{X: 0, Y: 50, Width: 760, Height: 1110}, false},
		{"second monitor", application.Rect{X: 2000, Y: 1900, Width: 760, Height: 170},
			application.Rect{X: 1920, Y: 1080, Width: 1920, Height: 1080}, 120,
			application.Rect{X: 2000, Y: 1780, Width: 760, Height: 290}, true},
		{"unknown work area: below", application.Rect{X: 0, Y: 900, Width: 760, Height: 170}, application.Rect{}, 120,
			application.Rect{X: 0, Y: 900, Width: 760, Height: 290}, false},
	}
	for _, tt := range tests {
		got, p := placePanel(tt.base, tt.work, tt.h)
		if got != tt.want || p.above != tt.above || p.height != tt.h {
			t.Errorf("%s: got %+v %+v, want %+v above=%v", tt.name, got, p, tt.want, tt.above)
		}
		// Taking the panel away gives the window back, the area unmoved.
		if back := withoutPanel(got, p); back != tt.base {
			t.Errorf("%s: withoutPanel = %+v, want %+v", tt.name, back, tt.base)
		}
	}
}

package capture

import (
	"errors"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func TestRectEmpty(t *testing.T) {
	for _, r := range []image.Rectangle{
		image.Rect(10, 10, 10, 50),
		image.Rect(10, 10, 50, 10),
		{},
	} {
		if _, err := Rect(r); !errors.Is(err, ErrEmptyRect) {
			t.Errorf("Rect(%v): err = %v, want ErrEmptyRect", r, err)
		}
	}
}

func TestSavePNG(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 3, 2))
	img.Set(1, 1, color.RGBA{R: 200, A: 255})
	p := filepath.Join(t.TempDir(), "sub", "c.png")
	if err := SavePNG(img, p); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(p)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	got, err := png.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	if got.Bounds() != img.Bounds() {
		t.Errorf("bounds = %v", got.Bounds())
	}
	if r, _, _, _ := got.At(1, 1).RGBA(); r>>8 != 200 {
		t.Errorf("pixel (1,1) red = %d", r>>8)
	}
}

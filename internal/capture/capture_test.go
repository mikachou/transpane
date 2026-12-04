package capture

import (
	"errors"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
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

func TestClip(t *testing.T) {
	// Three 1920×1080 monitors side by side, the middle one taller.
	displays := []image.Rectangle{
		image.Rect(0, 0, 1920, 1080),
		image.Rect(1920, 0, 3840, 1200),
		image.Rect(3840, 0, 5760, 1080),
	}
	tests := []struct {
		name string
		r    image.Rectangle
		want image.Rectangle
		err  error
	}{
		{"inside", image.Rect(100, 100, 300, 200), image.Rect(100, 100, 300, 200), nil},
		{"spans two monitors", image.Rect(1800, 100, 2000, 200), image.Rect(1800, 100, 2000, 200), nil},
		{"partly left of the desktop", image.Rect(-50, 100, 50, 200), image.Rect(0, 100, 50, 200), nil},
		{"partly below a monitor", image.Rect(100, 1000, 200, 1100), image.Rect(100, 1000, 200, 1080), nil},
		{"below one, on the taller", image.Rect(1800, 1100, 2000, 1150), image.Rect(1920, 1100, 2000, 1150), nil},
		{"off every screen", image.Rect(100, 1100, 200, 1150), image.Rectangle{}, ErrOffScreen},
	}
	for _, tt := range tests {
		got, err := clip(tt.r, displays)
		if !errors.Is(err, tt.err) || got != tt.want {
			t.Errorf("%s: clip(%v) = %v, %v; want %v, %v", tt.name, tt.r, got, err, tt.want, tt.err)
		}
	}
	r := image.Rect(-5, -5, 10, 10)
	if got, err := clip(r, nil); err != nil || got != r {
		t.Errorf("clip with no display = %v, %v; want r unchanged", got, err)
	}
}

func TestUniform(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 4, 3))
	if !uniform(img) {
		t.Error("all-black image is not uniform")
	}
	// Alpha is ignored.
	img.Pix[3] = 255
	if !uniform(img) {
		t.Error("alpha should be ignored")
	}
	img.Set(3, 2, color.RGBA{R: 1, A: 255})
	if uniform(img) {
		t.Error("image with one different pixel is uniform")
	}
	sub := img.SubImage(image.Rect(0, 0, 2, 2)).(*image.RGBA)
	if !uniform(sub) {
		t.Error("uniform sub-image is not uniform")
	}
	if uniform(nil) || uniform(image.NewRGBA(image.Rectangle{})) {
		t.Error("empty image is uniform")
	}
}

// fakeScreen replaces the platform functions for one test.
type fakeScreen struct {
	layout Layout
	images []*image.RGBA // returned by successive shots (the last one repeats)
	shots  []image.Rectangle
	events []string // "hide", "sleep", "shot", "show"
	slept  time.Duration
}

func (f *fakeScreen) install(t *testing.T) {
	t.Helper()
	oldLayout, oldShoot, oldSleep := screenLayout, shoot, sleep
	t.Cleanup(func() { screenLayout, shoot, sleep = oldLayout, oldShoot, oldSleep })
	screenLayout = func() (Layout, error) { return f.layout, nil }
	shoot = func(r image.Rectangle) (*image.RGBA, error) {
		f.events = append(f.events, "shot")
		f.shots = append(f.shots, r)
		img := f.images[min(len(f.shots), len(f.images))-1]
		return img, nil
	}
	sleep = func(d time.Duration) {
		f.events = append(f.events, "sleep")
		f.slept = d
	}
}

func (f *fakeScreen) Hide() { f.events = append(f.events, "hide") }
func (f *fakeScreen) Show() { f.events = append(f.events, "show") }

func textImage() *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, 10, 10))
	img.Set(5, 5, color.White)
	return img
}

func TestGrab(t *testing.T) {
	black := image.NewRGBA(image.Rect(0, 0, 10, 10))
	text := textImage()
	tests := []struct {
		name       string
		composited bool
		mode       HideMode
		noWindow   bool
		images     []*image.RGBA
		want       []string
		wantImg    *image.RGBA
	}{
		{"composited", true, HideAuto, false, []*image.RGBA{text}, []string{"shot"}, text},
		{"default mode is auto", true, "", false, []*image.RGBA{text}, []string{"shot"}, text},
		{"no compositor", false, HideAuto, false, []*image.RGBA{text}, []string{"hide", "sleep", "shot", "show"}, text},
		{"uniform first shot", true, HideAuto, false, []*image.RGBA{black, text},
			[]string{"shot", "hide", "sleep", "shot", "show"}, text},
		{"always", true, HideAlways, false, []*image.RGBA{text}, []string{"hide", "sleep", "shot", "show"}, text},
		{"never, no compositor", false, HideNever, false, []*image.RGBA{black}, []string{"shot"}, black},
		{"no window to hide", false, HideAuto, true, []*image.RGBA{black}, []string{"shot"}, black},
	}
	for _, tt := range tests {
		f := &fakeScreen{
			layout: Layout{Displays: []image.Rectangle{image.Rect(0, 0, 1920, 1080)}, Composited: tt.composited},
			images: tt.images,
		}
		f.install(t)
		o := Options{Hide: tt.mode, Window: f}
		if tt.noWindow {
			o.Window = nil
		}
		img, err := Grab(image.Rect(10, 20, 110, 70), o)
		if err != nil {
			t.Errorf("%s: %v", tt.name, err)
			continue
		}
		if !slices.Equal(f.events, tt.want) {
			t.Errorf("%s: events = %v, want %v", tt.name, f.events, tt.want)
		}
		if img != tt.wantImg {
			t.Errorf("%s: returned the wrong image", tt.name)
		}
		if slices.Contains(f.events, "sleep") && f.slept != DefaultHideDelay {
			t.Errorf("%s: slept %v, want %v", tt.name, f.slept, DefaultHideDelay)
		}
	}
}

func TestGrabOriginAndClip(t *testing.T) {
	// The primary monitor (first Xinerama screen) is the right-hand one.
	f := &fakeScreen{
		layout: Layout{
			Displays:   []image.Rectangle{image.Rect(1920, 0, 3840, 1080), image.Rect(0, 0, 1920, 1080)},
			Origin:     image.Pt(1920, 0),
			Composited: true,
		},
		images: []*image.RGBA{textImage()},
	}
	f.install(t)
	if _, err := Grab(image.Rect(100, 1000, 300, 1200), Options{}); err != nil {
		t.Fatal(err)
	}
	if want := image.Rect(100-1920, 1000, 300-1920, 1080); f.shots[0] != want {
		t.Errorf("shot %v, want %v", f.shots[0], want)
	}

	if _, err := Grab(image.Rect(100, 2000, 300, 2100), Options{}); !errors.Is(err, ErrOffScreen) {
		t.Errorf("off-screen grab: err = %v, want ErrOffScreen", err)
	}
}

func TestGrabCustomDelay(t *testing.T) {
	f := &fakeScreen{layout: Layout{}, images: []*image.RGBA{textImage()}}
	f.install(t)
	if _, err := Grab(image.Rect(0, 0, 5, 5), Options{Hide: HideAlways, Window: f, Delay: 200 * time.Millisecond}); err != nil {
		t.Fatal(err)
	}
	if f.slept != 200*time.Millisecond {
		t.Errorf("slept %v", f.slept)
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

package ocr

import (
	"context"
	"errors"
	"image"
	"image/color"
	_ "image/png"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode"
)

func TestCleanText(t *testing.T) {
	cases := map[string]string{
		"Irgendetwas stimmt nicht mit Asteroid\n2003 RM und seinen Artgenossen. Was\n": "Irgendetwas stimmt nicht mit Asteroid 2003 RM und seinen Artgenossen. Was",
		"seinen Artge-\nnossen":    "seinen Artgenossen",
		"Rhein -\nMain":            "Rhein - Main",
		"Nord-\nOstsee":            "Nord-Ostsee", // capital: a real compound, keep the hyphen
		"1 ” a\nHallo   Welt\n| —": "Hallo Welt",
		"Ja.\n\n  OK  ":            "Ja. OK",
		"":                         "",
	}
	for in, want := range cases {
		if got := CleanText(in); got != want {
			t.Errorf("CleanText(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestParseAndFilter(t *testing.T) {
	tsv := "level\tpage_num\tblock_num\tpar_num\tline_num\tword_num\tleft\ttop\twidth\theight\tconf\ttext\n" +
		"5\t1\t1\t1\t1\t1\t0\t0\t1\t1\t41.6\tww\n" +
		"5\t1\t1\t1\t1\t2\t0\t0\t1\t1\t16.5\tu\n" +
		"4\t1\t1\t1\t2\t0\t0\t0\t1\t1\t-1\t\n" +
		"5\t1\t1\t1\t2\t1\t0\t0\t1\t1\t96.5\tDer\n" +
		"5\t1\t1\t1\t2\t2\t0\t0\t1\t1\t30.7\t\"00\n" +
		"5\t1\t1\t1\t2\t3\t0\t0\t1\t1\t42.4\tkommt.\n"
	words := parseTSV(tsv)
	if len(words) != 5 {
		t.Fatalf("parsed %d words, want 5: %+v", len(words), words)
	}
	got := FilterWords(words, DefaultMinWordConf, DefaultMinLineConf)
	if got != "Der kommt.\n" {
		t.Errorf("FilterWords = %q", got)
	}
}

func TestTesseractLang(t *testing.T) {
	for in, want := range map[string]string{"DE": "deu", "en-gb": "eng", "PT-BR": "por", "ZH": "chi_sim"} {
		if got, ok := TesseractLang(in); !ok || got != want {
			t.Errorf("TesseractLang(%q) = %q, %v", in, got, ok)
		}
	}
	if _, ok := TesseractLang("auto"); ok {
		t.Error("auto must not map to a language")
	}
}

// lightTextOnDark draws a white bar (the "text": a 20 × 6 px stroke, as
// thick as subtitle strokes get at this size, and not a long thin line,
// which despeckle drops) on a black image.
func lightTextOnDark() *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, 100, 40))
	for y := 0; y < 40; y++ {
		for x := 0; x < 100; x++ {
			c := color.RGBA{10, 10, 10, 255}
			if y >= 17 && y < 23 && x >= 40 && x < 60 {
				c = color.RGBA{250, 250, 250, 255}
			}
			img.Set(x, y, c)
		}
	}
	return img
}

func TestPreprocessMakesDarkTextOnLight(t *testing.T) {
	for _, mode := range []Mode{ModeAuto, ModeSubtitles} {
		g := Preprocess(lightTextOnDark(), mode)
		f := scaleFor(40)
		if want := image.Rect(0, 0, 100*f+32, 40*f+32); g.Bounds() != want {
			t.Fatalf("%s: bounds = %v, want %v", mode, g.Bounds(), want)
		}
		center := g.GrayAt(16+50*f, 16+20*f).Y // inside the bar
		corner := g.GrayAt(16+5*f, 16+5*f).Y   // background
		if center != 0 || corner != 255 {
			t.Errorf("%s: text=%d background=%d, want 0 and 255", mode, center, corner)
		}
	}
}

func TestSubtitleMaskIgnoresColour(t *testing.T) {
	// Each pixel in a dark surround, as on a subtitle box.
	img := image.NewRGBA(image.Rect(0, 0, 5, 3))
	for i := range img.Pix {
		img.Pix[i] = 20
	}
	img.Set(1, 1, color.RGBA{255, 255, 255, 255}) // white subtitle
	img.Set(3, 1, color.RGBA{255, 230, 0, 255})   // bright yellow sign
	g := subtitleMask(img)
	if w, y := g.GrayAt(1, 1).Y, g.GrayAt(3, 1).Y; w != 0 || y != 255 {
		t.Errorf("mask: white %d, yellow %d, want 0 and 255", w, y)
	}
}

// TestSubtitleMaskDropsBrightScenery: white strokes on a dark box stay; a
// white area (a window, the sky) goes, including its border along the box,
// which is dark on one side only.
func TestSubtitleMaskDropsBrightScenery(t *testing.T) {
	const w, h = 120, 60 // framedRadius(60) = 4
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	fill := func(x0, y0, x1, y1 int, c color.RGBA) {
		for y := y0; y < y1; y++ {
			for x := x0; x < x1; x++ {
				img.Set(x, y, c)
			}
		}
	}
	white := color.RGBA{250, 250, 250, 255}
	fill(0, 0, w, h, white)                            // bright scene
	fill(60, 10, 110, 50, color.RGBA{10, 10, 10, 255}) // the subtitle box
	fill(70, 20, 73, 40, white)                        // a vertical stroke, 3 px
	fill(80, 28, 100, 31, white)                       // a horizontal stroke
	g := subtitleMask(img)
	ink := func(x, y int) bool { return g.GrayAt(x, y).Y < 128 }
	for _, p := range [][2]int{{71, 30}, {90, 29}} {
		if !ink(p[0], p[1]) {
			t.Errorf("stroke pixel %v was dropped", p)
		}
	}
	for _, p := range [][2]int{{20, 30}, {58, 30}, {59, 12}, {85, 5}, {85, 55}} {
		if ink(p[0], p[1]) {
			t.Errorf("scenery pixel %v was kept", p)
		}
	}
}

// TestRecognizeSubtitle runs the real Tesseract on subtitle images: a
// synthetic one (white text on dark boxes over a busy background: sky,
// horizon line, grass) and a video-like frame (YouTube-style subtitles over
// a bright window, a horizon line and sunlit texture, JPEG artefacts; made
// by testdata/make_video_subtitle.py). It checks keywords of
// every line rather than the exact text, which varies a little between
// Tesseract versions.
func TestRecognizeSubtitle(t *testing.T) {
	bin, err := FindTesseract()
	if err != nil {
		t.Skip("tesseract not installed")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	langs, err := Languages(ctx, bin)
	if err != nil || !slices.Contains(langs, "deu") {
		t.Skip("tesseract German pack (deu) not installed")
	}
	tests := []struct {
		file     string
		keywords []string // at least one per subtitle line
	}{
		{"subtitle_de.png", []string{"Komet", "langsam", "Himmel", "Niemand", "woher", "kommt"}},
		{"subtitle_video_de.png", []string{"Die", "Sonde", "Jahren", "winzige", "Schwankungen", "Magnetfeld", "Erde"}},
		{"subtitle_outline_de.png", []string{"Die", "Sonde", "Jahren", "winzige", "Schwankungen", "Magnetfeld", "Erde"}},
	}
	for _, tt := range tests {
		t.Run(tt.file, func(t *testing.T) {
			f, err := os.Open("testdata/" + tt.file)
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			img, _, err := image.Decode(f)
			if err != nil {
				t.Fatal(err)
			}
			got, err := Recognize(ctx, img, Options{Lang: "deu", Mode: ModeSubtitles})
			if err != nil {
				t.Fatal(err)
			}
			words := strings.FieldsFunc(got, func(r rune) bool { return !unicode.IsLetter(r) })
			for _, k := range tt.keywords {
				if !slices.Contains(words, k) {
					t.Errorf("Recognize = %q: %q missing", got, k)
				}
			}
		})
	}
}

// TestDespeckle checks that letter bodies and the marks next to them stay,
// and that specks, isolated dots and thin bars go.
func TestDespeckle(t *testing.T) {
	const unit = 3
	g := image.NewGray(image.Rect(0, 0, 400, 120))
	for i := range g.Pix {
		g.Pix[i] = 255
	}
	fill := func(r image.Rectangle, every int) {
		for y := r.Min.Y; y < r.Max.Y; y++ {
			for x := r.Min.X; x < r.Max.X; x++ {
				if (x+y)%every == 0 {
					g.SetGray(x, y, color.Gray{0})
				}
			}
		}
	}
	body := image.Rect(20, 40, 35, 90)        // a letter stem, 50 px tall
	dot := image.Rect(22, 28, 30, 36)         // its i-dot, 4 px above
	period := image.Rect(40, 82, 47, 90)      // a period next to it
	lonely := image.Rect(200, 10, 208, 18)    // a solid dot far from any letter
	speck := image.Rect(100, 50, 108, 58)     // sparse noise next to nothing
	bar := image.Rect(60, 95, 360, 98)        // a horizon line, 3 px thick
	thickBar := image.Rect(60, 105, 380, 118) // 13 px thick, 320 px long
	sparseNear := image.Rect(38, 60, 46, 68)  // sparse noise touching a letter's box
	fill(body, 1)
	fill(dot, 1)
	fill(period, 1)
	fill(lonely, 1)
	fill(speck, 3)
	fill(bar, 1)
	fill(thickBar, 1)
	fill(sparseNear, 3)

	despeckle(g, unit)

	inked := func(r image.Rectangle) bool {
		for y := r.Min.Y; y < r.Max.Y; y++ {
			for x := r.Min.X; x < r.Max.X; x++ {
				if g.GrayAt(x, y).Y < 128 {
					return true
				}
			}
		}
		return false
	}
	for name, r := range map[string]image.Rectangle{"body": body, "dot": dot, "period": period} {
		if !inked(r) {
			t.Errorf("%s was removed", name)
		}
	}
	for name, r := range map[string]image.Rectangle{
		"lonely dot": lonely, "speck": speck, "bar": bar, "thick bar": thickBar, "sparse noise": sparseNear,
	} {
		if inked(r) {
			t.Errorf("%s was kept", name)
		}
	}
}

func TestTesseractError(t *testing.T) {
	stderr := "Error opening data file /usr/share/tessdata/xyz.traineddata\n" +
		"Failed loading language 'xyz'\nTesseract couldn't load any languages!\n"
	if err := tesseractError(stderr, errors.New("exit status 1")); !errors.Is(err, ErrLanguageMissing) {
		t.Errorf("missing pack: err = %v, want ErrLanguageMissing", err)
	}
	err := tesseractError("", errors.New("exit status 1"))
	if errors.Is(err, ErrLanguageMissing) || err.Error() != "tesseract failed: exit status 1" {
		t.Errorf("other failure: err = %v", err)
	}
}

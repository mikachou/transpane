package ocr

import (
	"context"
	"errors"
	"image"
	"image/color"
	_ "image/png"
	"os"
	"slices"
	"testing"
	"time"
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

// lightTextOnDark draws a white bar (the "text") on a black image.
func lightTextOnDark() *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, 100, 40))
	for y := 0; y < 40; y++ {
		for x := 0; x < 100; x++ {
			c := color.RGBA{10, 10, 10, 255}
			if y >= 15 && y < 25 && x >= 20 && x < 80 {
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
	img := image.NewRGBA(image.Rect(0, 0, 2, 1))
	img.Set(0, 0, color.RGBA{255, 255, 255, 255}) // white subtitle
	img.Set(1, 0, color.RGBA{255, 230, 0, 255})   // bright yellow sign
	g := subtitleMask(img)
	if g.Pix[0] != 0 || g.Pix[1] != 255 {
		t.Errorf("mask = %v, want [0 255]", g.Pix)
	}
}

// TestRecognizeSubtitle runs the real Tesseract on a synthetic subtitle
// image (white text on dark boxes over a busy background).
func TestRecognizeSubtitle(t *testing.T) {
	bin, err := FindTesseract()
	if err != nil {
		t.Skip("tesseract not installed")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	langs, err := Languages(ctx, bin)
	if err != nil || !slices.Contains(langs, "deu") {
		t.Skip("tesseract German pack (deu) not installed")
	}
	f, err := os.Open("testdata/subtitle_de.png")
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
	const want = "Der Komet zieht langsam über den Himmel. Niemand weiß, woher er kommt."
	if got != want {
		t.Errorf("Recognize = %q\nwant        %q", got, want)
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

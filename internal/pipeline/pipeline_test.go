package pipeline

import (
	"context"
	"encoding/json"
	"errors"
	"image"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/mikachou/transpane/internal/config"
	"github.com/mikachou/transpane/internal/deepl"
	"github.com/mikachou/transpane/internal/ocr"
)

// fakeClock advances by step at every call.
func fakeClock(step time.Duration) func() time.Time {
	t := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	return func() time.Time {
		t = t.Add(step)
		return t
	}
}

// deeplServer answers /v2/translate and counts the calls.
func deeplServer(t *testing.T, calls *int, got *map[string]any) func(config.DeepL) Translator {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*calls++
		if r.URL.Path != "/v2/translate" {
			http.NotFound(w, r)
			return
		}
		json.NewDecoder(r.Body).Decode(got)
		w.Write([]byte(`{"translations":[{"detected_source_language":"DE","text":"Bonjour.","billed_characters":10}]}`))
	}))
	t.Cleanup(srv.Close)
	return func(c config.DeepL) Translator {
		cl := deepl.New(c.APIKey, deepl.Server(c.Server))
		cl.BaseURL = srv.URL + "/v2"
		return cl
	}
}

var img = image.NewRGBA(image.Rect(0, 0, 10, 10))

func TestRun(t *testing.T) {
	cfg := config.Default()
	cfg.DeepL.APIKey = "k:fx"
	cfg.DeepL.Formality = "less"
	var calls int
	var got map[string]any
	var gotOpts ocr.Options
	p := Pipeline{
		Recognize: func(_ context.Context, _ image.Image, o ocr.Options) (string, error) {
			gotOpts = o
			return "  Guten Tag.\n", nil
		},
		Translator: deeplServer(t, &calls, &got),
		Now:        fakeClock(time.Millisecond),
	}
	res, err := p.Run(context.Background(), img, cfg)
	if err != nil {
		t.Fatal(err)
	}
	want := Result{
		Text: "Guten Tag.", Translation: "Bonjour.", DetectedSource: "DE",
		SourceLang: "auto", TargetLang: "FR", Mode: ocr.ModeSubtitles,
		OCRTime: time.Millisecond, TranslateTime: time.Millisecond, BilledChars: 10,
	}
	if res != want {
		t.Errorf("result = %+v\nwant     %+v", res, want)
	}
	if gotOpts.Lang != "eng+deu+fra" || gotOpts.Mode != ocr.ModeSubtitles || gotOpts.PSM != 6 {
		t.Errorf("OCR options = %+v", gotOpts)
	}
	if calls != 1 || got["text"].([]any)[0] != "Guten Tag." || got["target_lang"] != "FR" || got["formality"] != "less" {
		t.Errorf("DeepL calls = %d, request = %v", calls, got)
	}
}

func TestRunNoTextSkipsDeepL(t *testing.T) {
	cfg := config.Default()
	cfg.DeepL.APIKey = "k:fx"
	for _, text := range []string{"", " \n "} {
		var calls int
		var got map[string]any
		p := Pipeline{
			Recognize:  func(context.Context, image.Image, ocr.Options) (string, error) { return text, nil },
			Translator: deeplServer(t, &calls, &got),
			Now:        fakeClock(time.Millisecond),
		}
		res, err := p.Run(context.Background(), img, cfg)
		if !errors.Is(err, ErrNoText) {
			t.Errorf("%q: err = %v, want ErrNoText", text, err)
		}
		if calls != 0 {
			t.Errorf("%q: DeepL called %d times", text, calls)
		}
		if res.OCRTime != time.Millisecond || res.Mode != ocr.ModeSubtitles {
			t.Errorf("%q: result = %+v", text, res)
		}
	}
}

func TestRunErrors(t *testing.T) {
	cfg := config.Default() // no API key
	var calls int
	var got map[string]any
	p := Pipeline{
		Recognize:  func(context.Context, image.Image, ocr.Options) (string, error) { return "Hallo", nil },
		Translator: deeplServer(t, &calls, &got),
	}
	if _, err := p.Run(context.Background(), img, cfg); !errors.Is(err, deepl.ErrNoAPIKey) {
		t.Errorf("no key: err = %v", err)
	}

	p.Recognize = func(context.Context, image.Image, ocr.Options) (string, error) {
		return "", ocr.ErrTesseractNotFound
	}
	if _, err := p.Run(context.Background(), img, cfg); !errors.Is(err, ocr.ErrTesseractNotFound) {
		t.Errorf("OCR: err = %v", err)
	}
	if calls != 0 {
		t.Errorf("DeepL called %d times", calls)
	}
}

func TestOCROptions(t *testing.T) {
	c := config.Default().OCR
	tests := []struct {
		lang, source, want string
	}{
		{"", "auto", "eng+deu+fra"},
		{"", "DE", "deu"},
		{"", "EN-GB", "eng"},
		{"", "XX", "eng+deu+fra"},
		{"jpn", "DE", "jpn"},
	}
	for _, tt := range tests {
		c.Lang = tt.lang
		if got := OCROptions(c, tt.source).Lang; got != tt.want {
			t.Errorf("OCROptions(lang %q, source %q).Lang = %q, want %q", tt.lang, tt.source, got, tt.want)
		}
	}
}

// Package pipeline turns a capture into a translation: OCR with Tesseract,
// then DeepL. It is shared by the GUI and transpane-cli and knows nothing
// about the GUI.
package pipeline

import (
	"context"
	"errors"
	"image"
	"strings"
	"time"

	"github.com/mikachou/transpane/internal/config"
	"github.com/mikachou/transpane/internal/deepl"
	"github.com/mikachou/transpane/internal/ocr"
)

// ErrNoText is returned when OCR finds no text in the capture: DeepL is
// then not called. Another preprocessing mode may help (dark or coloured
// text in subtitles mode).
var ErrNoText = errors.New("no text found in the area")

// Translator is the part of deepl.Client the pipeline uses.
type Translator interface {
	Translate(ctx context.Context, text string, o deepl.Options) (*deepl.Result, error)
}

// Result is the outcome of one run.
type Result struct {
	Text           string        // recognised text
	Translation    string        // DeepL's translation
	DetectedSource string        // language detected by DeepL ("DE")
	SourceLang     string        // configured source: "auto" or a DeepL code
	TargetLang     string        // DeepL target code
	Mode           ocr.Mode      // preprocessing used
	OCRTime        time.Duration // preprocessing + Tesseract
	TranslateTime  time.Duration // DeepL round trip
	BilledChars    int
}

// Pipeline runs OCR then translation. The zero value uses Tesseract and the
// real DeepL API.
type Pipeline struct {
	// OCR defaults to ocr.Recognize.
	OCR func(ctx context.Context, img image.Image, o ocr.Options) (string, error)
	// Translator defaults to deepl.New with the configured key and server.
	Translator func(c config.DeepL) Translator
	// Now defaults to time.Now.
	Now func() time.Time
}

// OCROptions returns the Tesseract options for the settings: the OCR
// language is c.Lang, or the pack matching the DeepL source language, or
// c.FallbackLang when the source is auto-detected (or unknown).
func OCROptions(c config.OCR, sourceLang string) ocr.Options {
	o := ocr.Options{TesseractPath: c.TesseractPath, Lang: c.Lang, PSM: c.PSM, Mode: ocr.Mode(c.Mode)}
	if o.Lang == "" {
		if l, ok := ocr.TesseractLang(sourceLang); ok {
			o.Lang = l
		} else {
			o.Lang = c.FallbackLang
		}
	}
	return o
}

// TranslateOptions returns the DeepL options for the settings.
func TranslateOptions(c config.DeepL) deepl.Options {
	return deepl.Options{
		SourceLang: c.SourceLang, TargetLang: c.TargetLang,
		Formality: c.Formality, GlossaryID: c.GlossaryID,
	}
}

// Run recognises the text of img and translates it. When no text is found
// it returns ErrNoText, with the OCR part of the result filled in.
func (p Pipeline) Run(ctx context.Context, img image.Image, cfg config.Config) (Result, error) {
	res, err := p.Recognize(ctx, img, cfg)
	if err != nil {
		return res, err
	}
	return p.Translate(ctx, res, cfg)
}

// Recognize is the OCR step of Run: it fills Text, Mode, OCRTime and the
// configured languages. It returns ErrNoText when there is no text.
func (p Pipeline) Recognize(ctx context.Context, img image.Image, cfg config.Config) (Result, error) {
	recognize := p.OCR
	if recognize == nil {
		recognize = ocr.Recognize
	}
	now := p.now()
	o := OCROptions(cfg.OCR, cfg.DeepL.SourceLang)
	res := Result{SourceLang: cfg.DeepL.SourceLang, TargetLang: cfg.DeepL.TargetLang, Mode: o.Mode}
	start := now()
	text, err := recognize(ctx, img, o)
	res.OCRTime = now().Sub(start)
	if err != nil {
		return res, err
	}
	res.Text = strings.TrimSpace(text)
	if res.Text == "" {
		return res, ErrNoText
	}
	return res, nil
}

// Translate is the DeepL step of Run: it translates res.Text and fills
// the translation fields of res.
func (p Pipeline) Translate(ctx context.Context, res Result, cfg config.Config) (Result, error) {
	if res.Text == "" {
		return res, ErrNoText
	}
	var tr Translator
	if p.Translator != nil {
		tr = p.Translator(cfg.DeepL)
	} else {
		tr = deepl.New(cfg.DeepL.APIKey, deepl.Server(cfg.DeepL.Server))
	}
	now := p.now()
	start := now()
	out, err := tr.Translate(ctx, res.Text, TranslateOptions(cfg.DeepL))
	res.TranslateTime = now().Sub(start)
	if err != nil {
		return res, err
	}
	res.Translation = out.Text
	res.DetectedSource = out.DetectedSource
	res.BilledChars = out.BilledChars
	return res, nil
}

func (p Pipeline) now() func() time.Time {
	if p.Now != nil {
		return p.Now
	}
	return time.Now
}

// SameText reports whether two recognised texts are the same, ignoring
// white space differences.
func SameText(a, b string) bool {
	return strings.Join(strings.Fields(a), " ") == strings.Join(strings.Fields(b), " ")
}

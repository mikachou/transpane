// Command transpane-cli runs transpane's OCR + DeepL pipeline on an image
// file, without the GUI. It is a development tool for tuning OCR settings.
//
//	transpane-cli -image capture.png -crop 317,696,764,124 -lang deu
//	transpane-cli -image capture.png -translate -target FR
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"image"
	"image/draw"
	_ "image/jpeg"
	"image/png"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/mikachou/transpane/internal/config"
	"github.com/mikachou/transpane/internal/deepl"
	"github.com/mikachou/transpane/internal/ocr"
)

func main() {
	imgPath := flag.String("image", "", "image file to read (PNG or JPEG)")
	crop := flag.String("crop", "", "region x,y,w,h to read (default: whole image)")
	lang := flag.String("lang", "", "Tesseract language, e.g. deu or deu+eng (default: from config)")
	mode := flag.String("mode", "", "preprocessing: subtitles | auto | none (default: from config)")
	psm := flag.Int("psm", 0, "Tesseract page segmentation mode (default: from config)")
	savePre := flag.String("save-pre", "", "save the preprocessed image to this PNG file")
	doTranslate := flag.Bool("translate", false, "translate the text with DeepL (uses transpane's config)")
	target := flag.String("target", "", "DeepL target language (default: from config)")
	flag.Parse()

	if *imgPath == "" {
		flag.Usage()
		os.Exit(2)
	}
	if err := run(*imgPath, *crop, *lang, *mode, *psm, *savePre, *doTranslate, *target); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run(imgPath, crop, lang, mode string, psm int, savePre string, doTranslate bool, target string) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	img, err := loadImage(imgPath)
	if err != nil {
		return err
	}
	if crop != "" {
		if img, err = cropImage(img, crop); err != nil {
			return err
		}
	}

	o := ocr.Options{TesseractPath: cfg.OCR.TesseractPath, Lang: cfg.OCR.Lang, PSM: cfg.OCR.PSM, Mode: ocr.Mode(cfg.OCR.Mode)}
	if o.Lang == "" {
		if l, ok := ocr.TesseractLang(cfg.DeepL.SourceLang); ok {
			o.Lang = l
		} else {
			o.Lang = cfg.OCR.FallbackLang
		}
	}
	if lang != "" {
		o.Lang = lang
	}
	if mode != "" {
		o.Mode = ocr.Mode(mode)
	}
	if psm != 0 {
		o.PSM = psm
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	start := time.Now()
	pre := ocr.Preprocess(img, o.Mode)
	if savePre != "" {
		if err := savePNG(savePre, pre); err != nil {
			return err
		}
	}
	words, err := ocr.Run(ctx, pre, o)
	if err != nil {
		return err
	}
	text := ocr.CleanText(ocr.FilterWords(words, ocr.DefaultMinWordConf, ocr.DefaultMinLineConf))
	fmt.Printf("OCR (%s, mode=%s, %v):\n%s\n", o.Lang, o.Mode, time.Since(start).Round(time.Millisecond), text)

	if !doTranslate {
		return nil
	}
	if target == "" {
		target = cfg.DeepL.TargetLang
	}
	start = time.Now()
	c := deepl.New(cfg.DeepL.APIKey, deepl.Server(cfg.DeepL.Server))
	res, err := c.Translate(ctx, text, deepl.Options{
		SourceLang: cfg.DeepL.SourceLang, TargetLang: target,
		Formality: cfg.DeepL.Formality, GlossaryID: cfg.DeepL.GlossaryID,
	})
	if err != nil {
		if errors.Is(err, deepl.ErrNoAPIKey) {
			p, _ := config.Path()
			return fmt.Errorf("%w: set deepl.api_key in %s", err, p)
		}
		return err
	}
	fmt.Printf("\nDeepL (%s → %s, %v):\n%s\n", res.DetectedSource, strings.ToUpper(target), time.Since(start).Round(time.Millisecond), res.Text)
	return nil
}

func loadImage(path string) (image.Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	return img, err
}

func cropImage(img image.Image, spec string) (image.Image, error) {
	parts := strings.Split(spec, ",")
	if len(parts) != 4 {
		return nil, fmt.Errorf("-crop wants x,y,w,h, got %q", spec)
	}
	var v [4]int
	for i, p := range parts {
		n, err := strconv.Atoi(strings.TrimSpace(p))
		if err != nil {
			return nil, fmt.Errorf("-crop: %w", err)
		}
		v[i] = n
	}
	r := image.Rect(v[0], v[1], v[0]+v[2], v[1]+v[3]).Add(img.Bounds().Min).Intersect(img.Bounds())
	if r.Empty() {
		return nil, fmt.Errorf("-crop %q is outside the image", spec)
	}
	out := image.NewRGBA(image.Rect(0, 0, r.Dx(), r.Dy()))
	draw.Draw(out, out.Bounds(), img, r.Min, draw.Src)
	return out, nil
}

func savePNG(path string, img image.Image) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	if err := png.Encode(f, img); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

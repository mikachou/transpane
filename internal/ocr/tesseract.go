package ocr

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
)

// Options configures one OCR run.
type Options struct {
	// TesseractPath is the tesseract executable; "" means FindTesseract().
	TesseractPath string
	// Lang is a Tesseract language spec, e.g. "deu" or "deu+eng".
	Lang string
	// PSM is Tesseract's page segmentation mode; 0 means 6 (one text block).
	PSM int
	// Mode is the preprocessing applied before OCR.
	Mode Mode
}

// ErrTesseractNotFound is returned when no tesseract executable is found.
var ErrTesseractNotFound = errors.New("tesseract not found: install it or set its path in the settings")

// ErrLanguageMissing is returned when a language pack asked for is not
// installed.
var ErrLanguageMissing = errors.New("tesseract language pack not installed")

// FindTesseract looks for the tesseract executable in PATH, then in the
// default Windows install folders.
func FindTesseract() (string, error) {
	if p, err := exec.LookPath("tesseract"); err == nil {
		return p, nil
	}
	if runtime.GOOS == "windows" {
		for _, dir := range []string{os.Getenv("ProgramFiles"), os.Getenv("ProgramFiles(x86)"), os.Getenv("LOCALAPPDATA") + `\Programs`} {
			if dir == "" {
				continue
			}
			p := filepath.Join(dir, "Tesseract-OCR", "tesseract.exe")
			if _, err := os.Stat(p); err == nil {
				return p, nil
			}
		}
	}
	return "", ErrTesseractNotFound
}

// Recognize preprocesses img, runs Tesseract on it, drops low-confidence
// noise and returns the text joined into one paragraph.
func Recognize(ctx context.Context, img image.Image, o Options) (string, error) {
	words, err := Run(ctx, Preprocess(img, o.Mode), o)
	if err != nil {
		return "", err
	}
	return CleanText(FilterWords(words, DefaultMinWordConf, DefaultMinLineConf)), nil
}

// Word is one word found by Tesseract, with its confidence (0-100).
type Word struct {
	Block, Par, Line int
	Conf             float64
	Text             string
}

// Run runs Tesseract on img as-is (no preprocessing) and returns the
// words it found, in reading order.
func Run(ctx context.Context, img image.Image, o Options) ([]Word, error) {
	bin := o.TesseractPath
	if bin == "" {
		var err error
		if bin, err = FindTesseract(); err != nil {
			return nil, err
		}
	}
	lang := o.Lang
	if lang == "" {
		lang = "eng"
	}
	psm := o.PSM
	if psm == 0 {
		psm = 6
	}

	// A temporary file is the most portable way to hand the image over
	// (stdin support depends on how Leptonica was built).
	f, err := os.CreateTemp("", "transpane-*.png")
	if err != nil {
		return nil, err
	}
	defer os.Remove(f.Name())
	if err := png.Encode(f, img); err != nil {
		f.Close()
		return nil, fmt.Errorf("could not encode capture: %w", err)
	}
	if err := f.Close(); err != nil {
		return nil, err
	}

	cmd := exec.CommandContext(ctx, bin, f.Name(), "stdout", "-l", lang, "--psm", strconv.Itoa(psm), "tsv")
	hideWindow(cmd)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		return nil, tesseractError(stderr.String(), err)
	}
	return parseTSV(stdout.String()), nil
}

// tesseractError describes a failed tesseract run from its stderr.
func tesseractError(stderr string, err error) error {
	msg := strings.TrimSpace(stderr)
	if msg == "" {
		msg = err.Error()
	}
	if strings.Contains(msg, "Failed loading language") {
		return fmt.Errorf("%w: %s", ErrLanguageMissing, msg)
	}
	return fmt.Errorf("tesseract failed: %s", msg)
}

// parseTSV reads Tesseract's TSV output and keeps the word rows (level 5).
func parseTSV(out string) []Word {
	var words []Word
	for _, line := range strings.Split(out, "\n") {
		cols := strings.Split(strings.TrimRight(line, "\r"), "\t")
		if len(cols) < 12 || cols[0] != "5" {
			continue
		}
		text := strings.TrimSpace(cols[11])
		if text == "" {
			continue
		}
		block, _ := strconv.Atoi(cols[2])
		par, _ := strconv.Atoi(cols[3])
		ln, _ := strconv.Atoi(cols[4])
		conf, _ := strconv.ParseFloat(cols[10], 64)
		words = append(words, Word{Block: block, Par: par, Line: ln, Conf: conf, Text: text})
	}
	return words
}

// Confidence thresholds used by Recognize. Tuned on video subtitles: real
// words score 40-97, background texture read as letters mostly under 35.
const (
	DefaultMinWordConf = 35
	DefaultMinLineConf = 50
)

// FilterWords rebuilds the text line by line, dropping whole lines whose
// mean confidence is below minLine, then single words below minWord.
func FilterWords(words []Word, minWord, minLine float64) string {
	var b strings.Builder
	for i := 0; i < len(words); {
		j := i
		var sum float64
		for j < len(words) && sameLine(words[i], words[j]) {
			sum += words[j].Conf
			j++
		}
		if sum/float64(j-i) >= minLine {
			first := true
			for _, w := range words[i:j] {
				if w.Conf < minWord {
					continue
				}
				if !first {
					b.WriteByte(' ')
				}
				b.WriteString(w.Text)
				first = false
			}
			if !first {
				b.WriteByte('\n')
			}
		}
		i = j
	}
	return b.String()
}

func sameLine(a, b Word) bool { return a.Block == b.Block && a.Par == b.Par && a.Line == b.Line }

// Languages lists the language packs installed for Tesseract.
func Languages(ctx context.Context, tesseractPath string) ([]string, error) {
	bin := tesseractPath
	if bin == "" {
		var err error
		if bin, err = FindTesseract(); err != nil {
			return nil, err
		}
	}
	cmd := exec.CommandContext(ctx, bin, "--list-langs")
	hideWindow(cmd)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("tesseract --list-langs failed: %w", err)
	}
	var langs []string
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "List of available") || line == "osd" {
			continue
		}
		langs = append(langs, line)
	}
	return langs, nil
}

package main

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/mikachou/transpane/internal/capture"
	"github.com/mikachou/transpane/internal/deepl"
	"github.com/mikachou/transpane/internal/ocr"
	"github.com/mikachou/transpane/internal/pipeline"
)

// uiError is an error the front end shows as a translated message: Wails
// puts its JSON in the rejected promise's err.cause, and the page looks up
// "error.<code>" in the locale files. The Go text is only shown as details.
type uiError struct {
	code string
	err  error
}

func (e *uiError) Error() string { return e.err.Error() }
func (e *uiError) Unwrap() error { return e.err }

func (e *uiError) MarshalJSON() ([]byte, error) {
	return json.Marshal(struct {
		Code    string `json:"code"`
		Details string `json:"details"`
	}{e.code, e.err.Error()})
}

// captureError gives a capture error its code.
func captureError(err error) error {
	code := "capture_failed"
	switch {
	case errors.Is(err, capture.ErrOffScreen):
		code = "capture_offscreen"
	case errors.Is(err, capture.ErrEmptyRect):
		code = "capture_empty"
	}
	return &uiError{code: code, err: err}
}

// translateError gives an OCR / DeepL error its code.
func translateError(err error) error { return withCode(err, "translate_failed") }

// withCode gives err the code of the OCR / DeepL failure it wraps, or
// fallback when it is none of them. An error that has a code keeps it.
func withCode(err error, fallback string) error {
	var ue *uiError
	if errors.As(err, &ue) {
		return err
	}
	code := fallback
	switch {
	case errors.Is(err, pipeline.ErrNoText):
		code = "no_text"
	case errors.Is(err, ocr.ErrTesseractNotFound):
		code = "ocr_no_tesseract"
	case errors.Is(err, ocr.ErrLanguageMissing):
		code = "ocr_lang_missing"
	case errors.Is(err, deepl.ErrNoAPIKey):
		code = "deepl_no_key"
	case errors.Is(err, deepl.ErrAuth):
		code = "deepl_auth"
	case errors.Is(err, deepl.ErrQuotaExceeded):
		code = "deepl_quota"
	case errors.Is(err, deepl.ErrTooMany):
		code = "deepl_too_many"
	case errors.Is(err, deepl.ErrNetwork):
		code = "deepl_network"
	case errors.Is(err, context.DeadlineExceeded):
		code = "timeout"
	case fallback != "translate_failed":
		// The prefixes below only tell a failed translation apart.
	case strings.HasPrefix(err.Error(), "tesseract"):
		code = "ocr_failed"
	case strings.HasPrefix(err.Error(), "DeepL"):
		code = "deepl_failed"
	}
	return &uiError{code: code, err: err}
}

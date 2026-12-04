package main

import (
	"encoding/json"
	"errors"

	"github.com/mikachou/transpane/internal/capture"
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

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"testing"

	"github.com/mikachou/transpane/internal/capture"
	"github.com/mikachou/transpane/internal/deepl"
	"github.com/mikachou/transpane/internal/hotkey"
	"github.com/mikachou/transpane/internal/ocr"
	"github.com/mikachou/transpane/internal/pipeline"
)

// causeOf marshals err the way Wails puts it in the promise's err.cause.
func causeOf(t *testing.T, err error) (code, details string) {
	t.Helper()
	data, jerr := json.Marshal(&err)
	if jerr != nil {
		t.Fatal(jerr)
	}
	var got struct{ Code, Details string }
	if jerr := json.Unmarshal(data, &got); jerr != nil {
		t.Fatal(jerr)
	}
	return got.Code, got.Details
}

func TestCaptureErrorCodes(t *testing.T) {
	tests := []struct {
		err  error
		code string
	}{
		{fmt.Errorf("grab: %w", capture.ErrOffScreen), "capture_offscreen"},
		{capture.ErrEmptyRect, "capture_empty"},
		{errors.New("X11: connection refused"), "capture_failed"},
	}
	for _, tt := range tests {
		err := captureError(tt.err)
		if !errors.Is(err, tt.err) {
			t.Errorf("%v: the cause is lost", tt.err)
		}
		// Wails marshals the error into the promise's err.cause.
		data, jerr := json.Marshal(&err)
		if jerr != nil {
			t.Fatal(jerr)
		}
		var got struct{ Code, Details string }
		if jerr := json.Unmarshal(data, &got); jerr != nil {
			t.Fatal(jerr)
		}
		if got.Code != tt.code || got.Details != tt.err.Error() {
			t.Errorf("%v: cause = %s, want code %q", tt.err, data, tt.code)
		}
	}
}

func TestTranslateErrorCodes(t *testing.T) {
	tests := []struct {
		err  error
		code string
	}{
		{pipeline.ErrNoText, "no_text"},
		{ocr.ErrTesseractNotFound, "ocr_no_tesseract"},
		{fmt.Errorf("%w: Failed loading language 'xyz'", ocr.ErrLanguageMissing), "ocr_lang_missing"},
		{errors.New("tesseract failed: boom"), "ocr_failed"},
		{deepl.ErrNoAPIKey, "deepl_no_key"},
		{deepl.ErrAuth, "deepl_auth"},
		{deepl.ErrQuotaExceeded, "deepl_quota"},
		{deepl.ErrTooMany, "deepl_too_many"},
		{fmt.Errorf("%w: dial tcp: no route", deepl.ErrNetwork), "deepl_network"},
		{errors.New("DeepL error 400: bad target"), "deepl_failed"},
		{fmt.Errorf("x: %w", context.DeadlineExceeded), "timeout"},
		{errors.New("something else"), "translate_failed"},
	}
	for _, tt := range tests {
		err := translateError(tt.err)
		if !errors.Is(err, tt.err) {
			t.Errorf("%v: the cause is lost", tt.err)
		}
		if code, details := causeOf(t, err); code != tt.code || details != tt.err.Error() {
			t.Errorf("%v: code %q details %q, want code %q", tt.err, code, details, tt.code)
		}
	}
	// An error that already has a code keeps it.
	busy := &uiError{code: "busy", err: errors.New("busy")}
	if err := translateError(busy); err != busy {
		t.Errorf("translateError(uiError) = %v", err)
	}
}

func TestWithCodeFallback(t *testing.T) {
	tests := []struct {
		err  error
		code string
	}{
		{deepl.ErrAuth, "deepl_auth"},
		{fmt.Errorf("%w: dial tcp", deepl.ErrNetwork), "deepl_network"},
		{errors.New("DeepL error 500"), "deepl_lists_failed"},
		{errors.New("tesseract --list-langs failed: exit 1"), "deepl_lists_failed"},
	}
	for _, tt := range tests {
		if code, _ := causeOf(t, withCode(tt.err, "deepl_lists_failed")); code != tt.code {
			t.Errorf("%v: code %q, want %q", tt.err, code, tt.code)
		}
	}
}

func TestHotkeyStatus(t *testing.T) {
	if st := hotkeyStatus(nil); !st.OK || st.Code != "" {
		t.Errorf("nil: %+v", st)
	}
	st := hotkeyStatus(errors.New(`failed to register global shortcut "ctrl+shift+t": the shortcut is already registered (possibly by another application)`))
	if st.OK || st.Code != "hotkey_unavailable" || st.Details == "" {
		t.Errorf("taken: %+v", st)
	}
	st = hotkeyStatus(errors.New(`invalid global shortcut "Ctrl+Foo": 'Foo' is not a valid key`))
	if st.OK || st.Code != "hotkey_invalid" {
		t.Errorf("invalid (Wails): %+v", st)
	}
	if st := hotkeyStatus(fmt.Errorf("%w: Super+Shift+T", hotkey.ErrTaken)); st.Code != "hotkey_unavailable" {
		t.Errorf("taken (X11): %+v", st)
	}
	if st := hotkeyStatus(fmt.Errorf("%w \"Hyper+T\"", hotkey.ErrInvalid)); st.Code != "hotkey_invalid" {
		t.Errorf("invalid (X11): %+v", st)
	}
	data, _ := json.Marshal(HotkeyStatus{OK: true})
	if string(data) != `{"ok":true}` {
		t.Errorf("JSON = %s", data)
	}
}

package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"testing"

	"github.com/mikachou/transpane/internal/capture"
)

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

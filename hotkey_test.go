package main

import (
	"testing"
	"time"
)

// fakeWindow is minimised until it has been restored and polled
// restoredAfter times.
type fakeWindow struct {
	minimised     bool
	restored      bool
	restoredAfter int
	log           *[]string
}

func (w *fakeWindow) IsMinimised() bool {
	if w.restored && w.minimised {
		if w.restoredAfter == 0 {
			w.minimised = false
		} else {
			w.restoredAfter--
		}
	}
	return w.minimised
}

func (w *fakeWindow) RestoreInactive() {
	w.restored = true
	*w.log = append(*w.log, "restore")
}

func TestWhenShown(t *testing.T) {
	tests := []struct {
		name          string
		minimised     bool
		restoredAfter int
		wantSlept     time.Duration
		wantLog       []string
	}{
		{"visible: fire at once", false, 0, 0, []string{"fire"}},
		{"minimised: restore, wait, fire", true, 3, 3*restorePoll + restoreSettle, []string{"restore", "fire"}},
		{"never restored: give up after the timeout", true, 1000, restoreTimeout + restoreSettle, []string{"restore", "fire"}},
	}
	for _, tt := range tests {
		var log []string
		var slept time.Duration
		w := &fakeWindow{minimised: tt.minimised, restoredAfter: tt.restoredAfter, log: &log}
		whenShown(w, func(d time.Duration) { slept += d }, func() { log = append(log, "fire") })
		if slept != tt.wantSlept {
			t.Errorf("%s: slept %v, want %v", tt.name, slept, tt.wantSlept)
		}
		if len(log) != len(tt.wantLog) || (len(log) > 0 && log[0] != tt.wantLog[0]) {
			t.Errorf("%s: log %v, want %v", tt.name, log, tt.wantLog)
		}
	}
}

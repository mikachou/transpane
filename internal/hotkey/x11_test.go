//go:build linux

package hotkey

import (
	"errors"
	"os"
	"testing"
	"time"

	"github.com/jezek/xgb"
	"github.com/jezek/xgb/xproto"
	"github.com/jezek/xgb/xtest"
)

// A combination no desktop uses, so that the tests never fight a real one.
const testAccel = "Ctrl+Alt+Super+Shift+F11"

func needX(t *testing.T) {
	t.Helper()
	if os.Getenv("DISPLAY") == "" {
		t.Skip("no X display")
	}
}

func TestGrabTwiceIsTaken(t *testing.T) {
	needX(t)
	g, info, err := New(testAccel, func() {}, Options{})
	if err != nil {
		t.Fatalf("New: %v (%s)", err, info)
	}
	defer g.Close()
	if len(info.Keycodes) == 0 || info.Root == 0 {
		t.Errorf("info = %s", info)
	}
	// Another client (another transpane) cannot have it.
	if g2, _, err := New(testAccel, func() {}, Options{}); !errors.Is(err, ErrTaken) {
		if g2 != nil {
			g2.Close()
		}
		t.Errorf("second New: err = %v, want ErrTaken", err)
	}
	// Once released, it can be bound again.
	g.Close()
	g3, _, err := New(testAccel, func() {}, Options{})
	if err != nil {
		t.Fatalf("New after Close: %v", err)
	}
	g3.Close()
}

// TestGrabFires sends real key events through XTEST, which go through the
// X server's grab logic like a keyboard's. Opt-in: it types into the
// session (harmlessly, the grab takes the keys).
func TestGrabFires(t *testing.T) {
	needX(t)
	if os.Getenv("TRANSPANE_X11_KEYS") != "1" {
		t.Skip("set TRANSPANE_X11_KEYS=1 to send real key events")
	}
	fired := make(chan struct{}, 4)
	g, info, err := New(testAccel, func() { fired <- struct{}{} }, Options{Logf: t.Logf})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer g.Close()
	t.Logf("grabbed: %s", info)

	conn, err := xgb.NewConn()
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := xtest.Init(conn); err != nil {
		t.Skipf("no XTEST extension: %v", err)
	}
	km, _, err := loadKeymap(conn)
	if err != nil {
		t.Fatal(err)
	}
	code := func(sym uint32) byte {
		c := km.Keycodes(sym)
		if len(c) == 0 {
			t.Fatalf("no keycode for keysym %#x", sym)
		}
		return c[0]
	}
	keys := []byte{code(0xffe3), code(0xffe9), code(0xffeb), code(0xffe1), code(0xffc8)} // Control_L Alt_L Super_L Shift_L F11
	root := xproto.Setup(conn).DefaultScreen(conn).Root
	for _, k := range keys {
		xtest.FakeInput(conn, xproto.KeyPress, k, 0, root, 0, 0, 0)
	}
	for i := len(keys) - 1; i >= 0; i-- {
		xtest.FakeInput(conn, xproto.KeyRelease, keys[i], 0, root, 0, 0, 0)
	}
	xproto.GetInputFocus(conn).Reply() // flush
	select {
	case <-fired:
	case <-time.After(2 * time.Second):
		t.Fatal("the shortcut did not fire")
	}
}

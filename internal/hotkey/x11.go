//go:build linux

package hotkey

import (
	"encoding/binary"
	"fmt"
	"slices"
	"sync"

	"github.com/jezek/xgb"
	"github.com/jezek/xgb/xproto"
)

// numLockKeysym is XK_Num_Lock.
const numLockKeysym = 0xff7f

// Options configure Grab.
type Options struct {
	// Logf, if set, logs every grabbed key press (diagnostics).
	Logf func(format string, args ...any)
}

// Grab is a shortcut bound on the X11 root window of the default screen.
type Grab struct {
	accel Accel
	fire  func()
	logf  func(string, ...any)

	conn  *xgb.Conn
	root  xproto.Window
	xkbOp byte // XKEYBOARD major opcode

	mu      sync.Mutex
	keymap  Keymap
	grabbed []grabbed // what is grabbed now
	closed  bool
}

type grabbed struct {
	code uint8
	mods uint16
}

// Info describes what a Grab bound, for the logs.
type Info struct {
	Root     uint32   // root window
	Keycodes []uint8  // keycodes grabbed (one per layout group the key is in)
	Masks    []uint16 // modifier masks grabbed for each keycode
	Refused  []uint8  // keycodes another client owns (shortcut lost there)
}

func (i Info) String() string {
	return fmt.Sprintf("root 0x%x, keycodes %v, masks %#x, refused %v", i.Root, i.Keycodes, i.Masks, i.Refused)
}

// New binds accel ("Super+Shift+T") system-wide on the X display of
// $DISPLAY. fire runs on its own goroutine at each press, whatever window
// has the focus. It returns ErrInvalid, ErrTaken, or a connection error.
func New(accel string, fire func(), o Options) (*Grab, Info, error) {
	a, err := Parse(accel)
	if err != nil {
		return nil, Info{}, err
	}
	conn, err := xgb.NewConn()
	if err != nil {
		return nil, Info{}, fmt.Errorf("could not connect to the X server: %w", err)
	}
	// XKB tells which layout group is active at each press (Xlib enables
	// the extension implicitly in XOpenDisplay; xgb does not).
	xkbOp, err := useXKB(conn)
	if err != nil {
		conn.Close()
		return nil, Info{}, err
	}
	g := &Grab{
		accel: a,
		fire:  fire,
		logf:  o.Logf,
		conn:  conn,
		root:  xproto.Setup(conn).DefaultScreen(conn).Root,
		xkbOp: xkbOp,
	}
	info, err := g.grab()
	if err != nil {
		conn.Close()
		return nil, info, err
	}
	go g.loop()
	return g, info, nil
}

// Close releases the shortcut.
func (g *Grab) Close() {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.closed {
		return
	}
	g.closed = true
	g.ungrabLocked()
	g.conn.Close()
}

// grab loads the keyboard mapping and grabs every keycode of the key.
func (g *Grab) grab() (Info, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	info := Info{Root: uint32(g.root)}

	km, numLock, err := loadKeymap(g.conn)
	if err != nil {
		return info, err
	}
	g.keymap = km
	codes := km.Keycodes(g.accel.Keysym)
	if len(codes) == 0 {
		return info, fmt.Errorf("%w %q: no key of this keyboard produces it", ErrInvalid, g.accel.Text)
	}
	info.Masks = lockCombos(g.accel.Mods, numLock)

	for _, code := range codes {
		ok := true
		var done []grabbed
		for _, mods := range info.Masks {
			// Keyboard in sync mode: the press waits for AllowEvents, so
			// that one that is not the shortcut can be replayed.
			err := xproto.GrabKeyChecked(g.conn, false, g.root, mods, xproto.Keycode(code),
				xproto.GrabModeAsync, xproto.GrabModeSync).Check()
			if err != nil {
				ok = false
				break
			}
			done = append(done, grabbed{code, mods})
		}
		if !ok {
			for _, d := range done {
				xproto.UngrabKey(g.conn, xproto.Keycode(d.code), g.root, d.mods)
			}
			info.Refused = append(info.Refused, code)
			continue
		}
		g.grabbed = append(g.grabbed, done...)
		info.Keycodes = append(info.Keycodes, code)
	}
	if len(info.Keycodes) == 0 {
		return info, fmt.Errorf("%w: %s", ErrTaken, g.accel.Text)
	}
	return info, nil
}

func (g *Grab) ungrabLocked() {
	for _, d := range g.grabbed {
		xproto.UngrabKey(g.conn, xproto.Keycode(d.code), g.root, d.mods)
	}
	g.grabbed = nil
}

// loop handles the grabbed presses until Close.
func (g *Grab) loop() {
	for {
		ev, err := g.conn.WaitForEvent()
		if ev == nil && err == nil {
			return // connection closed
		}
		if err != nil {
			continue // an X error reply, already reported where it matters
		}
		switch e := ev.(type) {
		case xproto.KeyPressEvent:
			// The layout group is not in e.State (the server leaves it
			// out of grabbed core events): ask XKB. The keyboard is
			// frozen by the sync grab meanwhile.
			group, gerr := g.group()
			if gerr != nil {
				group = int(e.State>>13) & 3
			}
			g.mu.Lock()
			match := g.keymap.Matches(uint8(e.Detail), group, g.accel.Keysym)
			mode := byte(xproto.AllowReplayKeyboard) // not ours: to the focused window
			if match {
				mode = xproto.AllowAsyncKeyboard
			}
			xproto.AllowEvents(g.conn, mode, e.Time)
			g.mu.Unlock()
			if g.logf != nil {
				g.logf("hotkey: keycode %d state %#x group %d → %s", e.Detail, e.State, group,
					map[bool]string{true: "shortcut", false: "replayed"}[match])
			}
			if match {
				go g.fire()
			}
		case xproto.MappingNotifyEvent:
			// The keyboard mapping changed (setxkbmap, or another input
			// device such as XTEST): re-grab only if the keys moved.
			if e.Request == xproto.MappingKeyboard || e.Request == xproto.MappingModifier {
				if done := g.remap(); done != "" && g.logf != nil {
					g.logf("hotkey: keyboard mapping changed: %s", done)
				}
			}
		}
	}
}

// remap reloads the keyboard mapping and re-grabs the shortcut if its
// keycodes or lock masks changed. It returns what it did, for the logs.
func (g *Grab) remap() string {
	km, numLock, err := loadKeymap(g.conn)
	if err != nil {
		return err.Error()
	}
	g.mu.Lock()
	if g.closed {
		g.mu.Unlock()
		return ""
	}
	var want []grabbed
	for _, code := range km.Keycodes(g.accel.Keysym) {
		for _, mods := range lockCombos(g.accel.Mods, numLock) {
			want = append(want, grabbed{code, mods})
		}
	}
	if slices.Equal(want, g.grabbed) {
		g.keymap = km
		g.mu.Unlock()
		return ""
	}
	g.ungrabLocked()
	g.mu.Unlock()
	info, err := g.grab()
	if err != nil {
		return fmt.Sprintf("%s (%v)", info, err)
	}
	return info.String()
}

// useXKB declares the connection XKB-aware (XkbUseExtension 1.0, which
// XKB requests need) and returns the extension's opcode. xgb has no XKB
// module: the requests are built by hand.
func useXKB(conn *xgb.Conn) (byte, error) {
	ext, err := xproto.QueryExtension(conn, uint16(len("XKEYBOARD")), "XKEYBOARD").Reply()
	if err != nil {
		return 0, fmt.Errorf("XKB: %w", err)
	}
	if !ext.Present {
		return 0, fmt.Errorf("the X server has no XKEYBOARD extension")
	}
	buf := make([]byte, 8)
	buf[0] = ext.MajorOpcode
	buf[1] = 0                                // XkbUseExtension
	binary.LittleEndian.PutUint16(buf[2:], 2) // length in 4-byte units
	binary.LittleEndian.PutUint16(buf[4:], 1) // wanted major
	binary.LittleEndian.PutUint16(buf[6:], 0) // wanted minor
	cookie := conn.NewCookie(true, true)
	conn.NewRequest(buf, cookie)
	reply, err := cookie.Reply()
	if err != nil {
		return 0, fmt.Errorf("XkbUseExtension: %w", err)
	}
	if len(reply) < 2 || reply[1] == 0 { // "supported" flag
		return 0, fmt.Errorf("XkbUseExtension: XKB 1.0 not supported")
	}
	return ext.MajorOpcode, nil
}

// group returns the effective layout group of the core keyboard
// (XkbGetState; 0 = first layout).
func (g *Grab) group() (int, error) {
	buf := make([]byte, 8)
	buf[0] = g.xkbOp
	buf[1] = 4                                    // XkbGetState
	binary.LittleEndian.PutUint16(buf[2:], 2)     // length in 4-byte units
	binary.LittleEndian.PutUint16(buf[4:], 0x100) // XkbUseCoreKbd
	cookie := g.conn.NewCookie(true, true)
	g.conn.NewRequest(buf, cookie)
	reply, err := cookie.Reply()
	if err != nil {
		return 0, err
	}
	if len(reply) < 13 {
		return 0, fmt.Errorf("XkbGetState: short reply")
	}
	return int(reply[12]), nil // effective group
}

// loadKeymap reads the core keyboard mapping and finds Num Lock's modifier.
func loadKeymap(conn *xgb.Conn) (Keymap, uint16, error) {
	setup := xproto.Setup(conn)
	first, last := setup.MinKeycode, setup.MaxKeycode
	r, err := xproto.GetKeyboardMapping(conn, first, byte(last-first+1)).Reply()
	if err != nil {
		return Keymap{}, 0, fmt.Errorf("GetKeyboardMapping: %w", err)
	}
	km := Keymap{First: uint8(first), PerCode: int(r.KeysymsPerKeycode), Syms: make([]uint32, len(r.Keysyms))}
	for i, s := range r.Keysyms {
		km.Syms[i] = uint32(s)
	}

	numLock := Mod2Mask
	mm, err := xproto.GetModifierMapping(conn).Reply()
	if err != nil {
		return km, numLock, nil
	}
	numCodes := map[uint8]bool{}
	for i := 0; km.PerCode > 0 && i < len(km.Syms); i++ {
		if km.Syms[i] == numLockKeysym {
			numCodes[km.First+uint8(i/km.PerCode)] = true
		}
	}
	per := int(mm.KeycodesPerModifier)
	for mod := 0; mod < 8 && per > 0; mod++ {
		for _, c := range mm.Keycodes[mod*per : (mod+1)*per] {
			if numCodes[uint8(c)] {
				numLock = 1 << mod
			}
		}
	}
	return km, numLock, nil
}

// Package hotkey binds a system-wide keyboard shortcut on X11, without cgo
// and without Wails.
//
// Why not Wails' own GlobalShortcut on Linux: it grabs the single keycode
// XKeysymToKeycode returns for the key, i.e. the key's position in the
// first layout group. With several layouts (us + fr bépo, say) the key is
// elsewhere in the other group, so the shortcut silently stops working
// there and the focused application gets it (Firefox reopens a tab).
// This package grabs every keycode that produces the key in any group, and
// on each press checks the active group: a press that is not the shortcut
// in that group is replayed to the focused window.
package hotkey

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

var (
	// ErrInvalid is returned for a shortcut that cannot be parsed.
	ErrInvalid = errors.New("invalid shortcut")
	// ErrTaken is returned when another application already owns the
	// shortcut (X11 BadAccess on every keycode).
	ErrTaken = errors.New("shortcut already used by another application")
)

// X11 modifier masks (X.h).
const (
	ShiftMask   uint16 = 1 << 0
	LockMask    uint16 = 1 << 1
	ControlMask uint16 = 1 << 2
	Mod1Mask    uint16 = 1 << 3 // Alt
	Mod2Mask    uint16 = 1 << 4 // usually Num Lock
	Mod4Mask    uint16 = 1 << 6 // Super
)

// Accel is a parsed shortcut such as "Super+Shift+T".
type Accel struct {
	Mods   uint16 // X11 modifier mask
	Keysym uint32 // the key's level-1 keysym (lower case for letters)
	Text   string // canonical spelling, e.g. "Super+Shift+T"
}

// Parse reads a shortcut: modifiers (Ctrl, Shift, Alt, Super; also
// Control, Win, Meta, Cmd) and one key (a letter, a digit, F1-F24, Space),
// joined with "+", in any case.
func Parse(s string) (Accel, error) {
	parts := strings.Split(s, "+")
	if len(parts) < 2 {
		return Accel{}, fmt.Errorf("%w %q: it needs at least one modifier and a key", ErrInvalid, s)
	}
	var a Accel
	for _, p := range parts[:len(parts)-1] {
		switch strings.ToLower(strings.TrimSpace(p)) {
		case "ctrl", "control":
			a.Mods |= ControlMask
		case "shift":
			a.Mods |= ShiftMask
		case "alt":
			a.Mods |= Mod1Mask
		case "super", "win", "meta", "cmd":
			a.Mods |= Mod4Mask
		default:
			return Accel{}, fmt.Errorf("%w %q: unknown modifier %q", ErrInvalid, s, p)
		}
	}
	key := strings.TrimSpace(parts[len(parts)-1])
	sym, name, ok := keysym(key)
	if !ok {
		return Accel{}, fmt.Errorf("%w %q: unknown key %q", ErrInvalid, s, key)
	}
	a.Keysym = sym
	var mods []string
	for _, m := range []struct {
		mask uint16
		name string
	}{{ControlMask, "Ctrl"}, {Mod1Mask, "Alt"}, {Mod4Mask, "Super"}, {ShiftMask, "Shift"}} {
		if a.Mods&m.mask != 0 {
			mods = append(mods, m.name)
		}
	}
	a.Text = strings.Join(append(mods, name), "+")
	return a, nil
}

// keysym returns the X11 keysym of a key name, and its canonical name.
func keysym(key string) (uint32, string, bool) {
	k := strings.ToLower(key)
	switch {
	case len(k) == 1 && k[0] >= 'a' && k[0] <= 'z':
		return uint32(k[0]), strings.ToUpper(k), true
	case len(k) == 1 && k[0] >= '0' && k[0] <= '9':
		return uint32(k[0]), k, true
	case k == "space":
		return 0x20, "Space", true
	case len(k) >= 2 && k[0] == 'f':
		n, err := strconv.Atoi(k[1:])
		if err == nil && n >= 1 && n <= 24 {
			return 0xffbe + uint32(n-1), "F" + strconv.Itoa(n), true
		}
	}
	return 0, "", false
}

// lower folds a Latin keysym to lower case (A-Z, À-Þ), as level 1 of a
// letter key is.
func lower(sym uint32) uint32 {
	switch {
	case sym >= 'A' && sym <= 'Z':
		return sym + 0x20
	case sym >= 0xc0 && sym <= 0xde && sym != 0xd7:
		return sym + 0x20
	}
	return sym
}

// Keymap is the core keyboard mapping (GetKeyboardMapping). With XKB, the
// columns of each keycode are: group 1 levels 1-2, group 2 levels 1-2,
// then the other levels; groups 3 and 4 are not reliably there and are
// treated as group 1.
type Keymap struct {
	First   uint8    // first keycode
	PerCode int      // keysyms per keycode
	Syms    []uint32 // len = PerCode × number of keycodes
}

// Groups handled: XKB groups 1 and 2 (state bits 13-14 = 0 or 1).
const groups = 2

// symAt returns the level-1 keysym of keycode in group (0-based), falling
// back to group 1 when the key has nothing in that group.
func (m Keymap) symAt(code uint8, group int) uint32 {
	if m.PerCode == 0 || code < m.First {
		return 0
	}
	row := int(code-m.First) * m.PerCode
	if row+m.PerCode > len(m.Syms) {
		return 0
	}
	if group < 0 || group >= groups {
		group = 0
	}
	if col := 2 * group; col < m.PerCode {
		if s := m.Syms[row+col]; s != 0 {
			return lower(s)
		}
	}
	return lower(m.Syms[row])
}

// Keycodes returns every keycode whose level-1 keysym is sym in some group.
func (m Keymap) Keycodes(sym uint32) []uint8 {
	sym = lower(sym)
	var codes []uint8
	n := 0
	if m.PerCode > 0 {
		n = len(m.Syms) / m.PerCode
	}
	for i := 0; i < n; i++ {
		code := m.First + uint8(i)
		for g := 0; g < groups; g++ {
			if m.symAt(code, g) == sym {
				codes = append(codes, code)
				break
			}
		}
	}
	return codes
}

// Matches reports whether a press of keycode is the shortcut's key in the
// layout group active at that time (0-based). The modifiers are not
// checked here: the X server only reports presses with the grabbed ones.
func (m Keymap) Matches(code uint8, group int, sym uint32) bool {
	return m.symAt(code, group) == lower(sym)
}

// lockCombos returns the modifier masks to grab for mods so that the
// shortcut also works with Caps Lock and/or Num Lock on.
func lockCombos(mods, numLock uint16) []uint16 {
	return []uint16{mods, mods | LockMask, mods | numLock, mods | LockMask | numLock}
}

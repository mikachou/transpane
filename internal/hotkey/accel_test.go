package hotkey

import (
	"errors"
	"slices"
	"testing"
)

func TestParse(t *testing.T) {
	tests := []struct {
		in   string
		mods uint16
		sym  uint32
		text string
	}{
		{"Super+Shift+T", Mod4Mask | ShiftMask, 't', "Super+Shift+T"},
		{"shift+super+t", Mod4Mask | ShiftMask, 't', "Super+Shift+T"},
		{"Ctrl+Shift+T", ControlMask | ShiftMask, 't', "Ctrl+Shift+T"},
		{"Control + Alt + 5", ControlMask | Mod1Mask, '5', "Ctrl+Alt+5"},
		{"Win+F12", Mod4Mask, 0xffc9, "Super+F12"},
		{"Ctrl+Space", ControlMask, 0x20, "Ctrl+Space"},
	}
	for _, tt := range tests {
		a, err := Parse(tt.in)
		if err != nil {
			t.Errorf("Parse(%q): %v", tt.in, err)
			continue
		}
		if a.Mods != tt.mods || a.Keysym != tt.sym || a.Text != tt.text {
			t.Errorf("Parse(%q) = %+v, want mods %#x sym %#x %q", tt.in, a, tt.mods, tt.sym, tt.text)
		}
	}
	for _, bad := range []string{"", "T", "Hyper+T", "Ctrl+", "Ctrl+Shift+TT", "Ctrl+F25", "Ctrl+é"} {
		if _, err := Parse(bad); !errors.Is(err, ErrInvalid) {
			t.Errorf("Parse(%q) err = %v, want ErrInvalid", bad, err)
		}
	}
}

// usBepo mirrors the author's layout "us,fr(bepo)" (xmodmap -pke):
//
//	keycode 28 = t T egrave Egrave …   (us t, bépo è)
//	keycode 44 = j J t T …             (us j, bépo t)
//	keycode 38 = a A a A …             (a in both)
//	keycode 24 = q Q bar …             (bépo |, us q)
//	keycode 33 = p P j J …             (bépo j, us p)
func usBepo() Keymap {
	const per = 6
	km := Keymap{First: 8, PerCode: per, Syms: make([]uint32, per*(255-8+1))}
	set := func(code uint8, syms ...uint32) { copy(km.Syms[int(code-8)*per:], syms) }
	set(28, 't', 'T', 0xe8, 0xc8)
	set(44, 'j', 'J', 't', 'T')
	set(38, 'a', 'A', 'a', 'A')
	set(24, 'q', 'Q', '|', 0)
	set(33, 'p', 'P', 'j', 'J')
	set(65, ' ') // space: one group only
	return km
}

func TestKeycodesAllGroups(t *testing.T) {
	km := usBepo()
	if got := km.Keycodes('t'); !slices.Equal(got, []uint8{28, 44}) {
		t.Errorf("Keycodes(t) = %v, want [28 44]", got)
	}
	if got := km.Keycodes('T'); !slices.Equal(got, []uint8{28, 44}) {
		t.Errorf("Keycodes(T) = %v, want [28 44] (case-insensitive)", got)
	}
	if got := km.Keycodes('a'); !slices.Equal(got, []uint8{38}) {
		t.Errorf("Keycodes(a) = %v, want [38]", got)
	}
	if got := km.Keycodes(' '); !slices.Equal(got, []uint8{65}) {
		t.Errorf("Keycodes(space) = %v, want [65] (group 2 falls back to group 1)", got)
	}
}

func TestMatchesActiveGroup(t *testing.T) {
	km := usBepo()
	const us, bepo = 0, 1
	tests := []struct {
		code  uint8
		group int
		want  bool
	}{
		{28, us, true},    // us: the t key
		{44, bepo, true},  // bépo: the t key (the one Wails missed)
		{44, us, false},   // us: that key is j → replay
		{28, bepo, false}, // bépo: that key is è → replay
		{65, bepo, false}, // another key
		{28, 3, true},     // groups 3-4: treated as group 1
	}
	for _, tt := range tests {
		if got := km.Matches(tt.code, tt.group, 't'); got != tt.want {
			t.Errorf("Matches(%d, group %d) = %v, want %v", tt.code, tt.group, got, tt.want)
		}
	}
}

func TestLockCombos(t *testing.T) {
	got := lockCombos(Mod4Mask|ShiftMask, Mod2Mask)
	want := []uint16{0x41, 0x43, 0x51, 0x53}
	if !slices.Equal(got, want) {
		t.Errorf("lockCombos = %#x, want %#x", got, want)
	}
}

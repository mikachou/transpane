package i18n

import (
	"slices"
	"testing"
	"testing/fstest"
)

// TestLocalesMatchEnglish fails when a locale file has missing or extra keys,
// or different placeholders, compared with en.json.
func TestLocalesMatchEnglish(t *testing.T) {
	b, err := Default()
	if err != nil {
		t.Fatal(err)
	}
	ref := b.messages[Fallback]
	if len(b.Supported()) < 3 {
		t.Fatalf("expected at least en, fr, de; got %v", b.Supported())
	}
	for _, lang := range b.Supported()[1:] {
		m := b.messages[lang]
		for k, en := range ref {
			msg, ok := m[k]
			if !ok {
				t.Errorf("%s.json: missing key %q", lang, k)
				continue
			}
			if msg == "" {
				t.Errorf("%s.json: empty message for %q", lang, k)
			}
			if got, want := Placeholders(msg), Placeholders(en); !slices.Equal(got, want) {
				t.Errorf("%s.json: %q has placeholders %v, en.json has %v", lang, k, got, want)
			}
		}
		for k := range m {
			if _, ok := ref[k]; !ok {
				t.Errorf("%s.json: extra key %q (not in en.json)", lang, k)
			}
		}
	}
}

func testBundle(t *testing.T) *Bundle {
	t.Helper()
	b, err := Load(fstest.MapFS{
		"en.json": {Data: []byte(`{"a": "Hello {name}", "b": "Only English"}`)},
		"fr.json": {Data: []byte(`{"a": "Bonjour {name}"}`)},
	})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestFallbackAndFormat(t *testing.T) {
	b := testBundle(t)
	if got := b.T("fr", "a", map[string]string{"name": "Ada"}); got != "Bonjour Ada" {
		t.Errorf("T(fr, a) = %q", got)
	}
	if got := b.T("fr", "b", nil); got != "Only English" {
		t.Errorf("T(fr, b) = %q, want the English fallback", got)
	}
	if got := b.T("xx", "a", map[string]string{"name": "Ada"}); got != "Hello Ada" {
		t.Errorf("T(xx, a) = %q", got)
	}
	if got := b.T("fr", "missing", nil); got != "missing" {
		t.Errorf("T(fr, missing) = %q, want the key", got)
	}
	m := b.Messages("fr")
	if m["a"] != "Bonjour {name}" || m["b"] != "Only English" {
		t.Errorf("Messages(fr) = %v", m)
	}
	if got := Format("{x} and {y}", map[string]string{"x": "1"}); got != "1 and {y}" {
		t.Errorf("Format = %q", got)
	}
	if got := b.Supported(); !slices.Equal(got, []string{"en", "fr"}) {
		t.Errorf("Supported = %v", got)
	}
}

func TestLoadNeedsEnglish(t *testing.T) {
	if _, err := Load(fstest.MapFS{"fr.json": {Data: []byte(`{}`)}}); err == nil {
		t.Error("Load without en.json: want an error")
	}
}

func TestResolve(t *testing.T) {
	b := testBundle(t)
	if got := b.Resolve("fr"); got != "fr" {
		t.Errorf("Resolve(fr) = %q", got)
	}
	if got := b.Resolve("xx"); got != "en" {
		t.Errorf("Resolve(xx) = %q, want en", got)
	}
	got := b.Resolve(Auto)
	if want := DetectOS(b.Has); b.Has(want) && got != want || !b.Has(want) && got != "en" {
		t.Errorf("Resolve(auto) = %q with OS language %q", got, want)
	}
}

func TestParseLocale(t *testing.T) {
	for in, want := range map[string]string{
		"fr_FR.UTF-8":      "fr",
		"de_DE.UTF-8@euro": "de",
		"en_US":            "en",
		"de-AT":            "de",
		"FR":               "fr",
		"pt":               "pt",
		"C":                "",
		"C.UTF-8":          "",
		"POSIX":            "",
		"":                 "",
	} {
		if got := parseLocale(in); got != want {
			t.Errorf("parseLocale(%q) = %q, want %q", in, got, want)
		}
	}
}

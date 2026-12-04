//go:build !windows

package i18n

import "testing"

func TestDetectEnvOrder(t *testing.T) {
	env := func(m map[string]string) func(string) string {
		return func(k string) string { return m[k] }
	}
	supported := func(l string) bool { return l == "en" || l == "fr" || l == "de" }
	cases := []struct {
		name string
		env  map[string]string
		want string
	}{
		{"LC_ALL first", map[string]string{"LC_ALL": "de_DE.UTF-8", "LC_MESSAGES": "fr_FR.UTF-8", "LANG": "en_US.UTF-8"}, "de"},
		{"then LC_MESSAGES", map[string]string{"LC_MESSAGES": "fr_FR.UTF-8", "LANG": "en_US.UTF-8"}, "fr"},
		{"then LANG", map[string]string{"LANG": "de_AT.UTF-8"}, "de"},
		{"C wins", map[string]string{"LC_ALL": "C", "LANG": "fr_FR.UTF-8"}, ""},
		{"nothing set", map[string]string{}, ""},

		{"LANGUAGE before the locale", map[string]string{"LANGUAGE": "fr", "LANG": "en_US.UTF-8"}, "fr"},
		{"LANGUAGE before LC_ALL", map[string]string{"LANGUAGE": "de", "LC_ALL": "fr_FR.UTF-8"}, "de"},
		{"first supported entry", map[string]string{"LANGUAGE": "es:it_IT:de_CH:fr", "LANG": "en_US.UTF-8"}, "de"},
		{"empty entries skipped", map[string]string{"LANGUAGE": "::fr:", "LANG": "en_US.UTF-8"}, "fr"},
		{"no supported entry: the locale", map[string]string{"LANGUAGE": "es:it", "LANG": "fr_FR.UTF-8"}, "fr"},
		{"no supported entry, unsupported locale", map[string]string{"LANGUAGE": "es", "LANG": "pt_BR.UTF-8"}, "pt"},
		{"empty LANGUAGE", map[string]string{"LANGUAGE": "", "LANG": "de_DE.UTF-8"}, "de"},
		{"ignored with locale C", map[string]string{"LANGUAGE": "fr", "LANG": "C"}, ""},
		{"ignored with locale POSIX", map[string]string{"LANGUAGE": "fr", "LC_ALL": "POSIX", "LANG": "de_DE.UTF-8"}, ""},
		{"ignored with C.UTF-8", map[string]string{"LANGUAGE": "fr", "LANG": "C.UTF-8"}, ""},
		{"ignored when no locale is set", map[string]string{"LANGUAGE": "fr"}, ""},
	}
	for _, c := range cases {
		if got := detectEnv(env(c.env), supported); got != c.want {
			t.Errorf("%s: detectEnv(%v) = %q, want %q", c.name, c.env, got, c.want)
		}
	}
}

func TestDetectOSReadsEnv(t *testing.T) {
	t.Setenv("LC_ALL", "")
	t.Setenv("LC_MESSAGES", "")
	t.Setenv("LANG", "fr_FR.UTF-8")
	t.Setenv("LANGUAGE", "de:fr")
	if got := DetectOS(func(l string) bool { return l == "de" }); got != "de" {
		t.Errorf("DetectOS() = %q, want de", got)
	}
}

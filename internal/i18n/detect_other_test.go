//go:build !windows

package i18n

import "testing"

func TestDetectEnvOrder(t *testing.T) {
	env := func(m map[string]string) func(string) string {
		return func(k string) string { return m[k] }
	}
	cases := []struct {
		env  map[string]string
		want string
	}{
		{map[string]string{"LC_ALL": "de_DE.UTF-8", "LC_MESSAGES": "fr_FR.UTF-8", "LANG": "en_US.UTF-8"}, "de"},
		{map[string]string{"LC_MESSAGES": "fr_FR.UTF-8", "LANG": "en_US.UTF-8"}, "fr"},
		{map[string]string{"LANG": "de_AT.UTF-8"}, "de"},
		{map[string]string{"LC_ALL": "C", "LANG": "fr_FR.UTF-8"}, ""},
		{map[string]string{}, ""},
	}
	for _, c := range cases {
		if got := detectEnv(env(c.env)); got != c.want {
			t.Errorf("detectEnv(%v) = %q, want %q", c.env, got, c.want)
		}
	}
}

func TestDetectOSReadsEnv(t *testing.T) {
	t.Setenv("LC_ALL", "")
	t.Setenv("LC_MESSAGES", "")
	t.Setenv("LANG", "fr_FR.UTF-8")
	if got := DetectOS(); got != "fr" {
		t.Errorf("DetectOS() = %q, want fr", got)
	}
}

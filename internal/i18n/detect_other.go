//go:build !windows

package i18n

import "os"

// DetectOS returns the language code of the user's locale, taken from the
// first non-empty of LC_ALL, LC_MESSAGES and LANG ("" when none is set).
func DetectOS() string {
	return detectEnv(os.Getenv)
}

func detectEnv(getenv func(string) string) string {
	for _, v := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if s := getenv(v); s != "" {
			// A set variable wins, even "C": that is how POSIX resolves it.
			return parseLocale(s)
		}
	}
	return ""
}

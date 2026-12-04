//go:build !windows

package i18n

import (
	"os"
	"strings"
)

// DetectOS returns the language code of the user's locale, in the GNU
// gettext order: the first supported entry of LANGUAGE (a colon-separated
// list such as "fr:en"), then the first non-empty of LC_ALL, LC_MESSAGES
// and LANG. LANGUAGE is ignored when that locale is C/POSIX or unset, as
// gettext does. The result may be unsupported (Resolve then falls back to
// English) and is "" when no locale is set.
func DetectOS(supported func(string) bool) string {
	return detectEnv(os.Getenv, supported)
}

func detectEnv(getenv func(string) string, supported func(string) bool) string {
	locale := ""
	for _, v := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if s := getenv(v); s != "" {
			// A set variable wins, even "C": that is how POSIX resolves it.
			locale = parseLocale(s)
			break
		}
	}
	if locale == "" {
		return ""
	}
	for _, entry := range strings.Split(getenv("LANGUAGE"), ":") {
		if lang := parseLocale(entry); lang != "" && supported(lang) {
			return lang
		}
	}
	return locale
}

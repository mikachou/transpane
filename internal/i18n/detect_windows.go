//go:build windows

package i18n

import "golang.org/x/sys/windows"

// DetectOS returns the language code of the user's first supported
// preferred UI language, or of the first one when none is supported ("" when
// they cannot be read).
func DetectOS(supported func(string) bool) string {
	langs, err := windows.GetUserPreferredUILanguages(windows.MUI_LANGUAGE_NAME)
	if err != nil || len(langs) == 0 {
		return ""
	}
	for _, l := range langs {
		if lang := parseLocale(l); lang != "" && supported(lang) {
			return lang
		}
	}
	return parseLocale(langs[0])
}

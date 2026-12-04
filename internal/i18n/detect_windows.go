//go:build windows

package i18n

import "golang.org/x/sys/windows"

// DetectOS returns the language code of the user's preferred UI language
// ("" when it cannot be read).
func DetectOS() string {
	langs, err := windows.GetUserPreferredUILanguages(windows.MUI_LANGUAGE_NAME)
	if err != nil || len(langs) == 0 {
		return ""
	}
	return parseLocale(langs[0])
}

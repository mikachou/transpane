// Package locales embeds the UI translation files (en.json, fr.json,
// de.json…). Each file is a flat {"section.key": "text"} map; en.json is
// the reference. Add a language by adding a file here.
package locales

import "embed"

//go:embed *.json
var FS embed.FS

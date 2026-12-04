// Package i18n looks up translated UI messages.
//
// Messages come from flat JSON maps ("section.key": "text", with {name}
// placeholders), one file per language, embedded by package locales.
// English is the reference and the fallback: a key missing in another
// language shows the English text.
package i18n

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strings"
	"sync"

	"github.com/mikachou/transpane/locales"
)

// Fallback is the reference language; its file must exist.
const Fallback = "en"

// Auto is the language setting that follows the OS.
const Auto = "auto"

// Bundle holds the messages of every available language.
type Bundle struct {
	langs    []string                     // Fallback first, then alphabetical
	messages map[string]map[string]string // lang → key → text
}

// Load reads every *.json file at the root of fsys. The file name (without
// extension) is the language code.
func Load(fsys fs.FS) (*Bundle, error) {
	files, err := fs.Glob(fsys, "*.json")
	if err != nil {
		return nil, err
	}
	b := &Bundle{messages: map[string]map[string]string{}}
	for _, f := range files {
		data, err := fs.ReadFile(fsys, f)
		if err != nil {
			return nil, err
		}
		var m map[string]string
		if err := json.Unmarshal(data, &m); err != nil {
			return nil, fmt.Errorf("locale %s: %w", f, err)
		}
		lang := strings.TrimSuffix(path.Base(f), ".json")
		b.messages[lang] = m
		if lang != Fallback {
			b.langs = append(b.langs, lang)
		}
	}
	if _, ok := b.messages[Fallback]; !ok {
		return nil, fmt.Errorf("locale %s.json is missing", Fallback)
	}
	slices.Sort(b.langs)
	b.langs = append([]string{Fallback}, b.langs...)
	return b, nil
}

var (
	defaultOnce   sync.Once
	defaultBundle *Bundle
	defaultErr    error
)

// Default returns the bundle built from the embedded locale files.
func Default() (*Bundle, error) {
	defaultOnce.Do(func() { defaultBundle, defaultErr = Load(locales.FS) })
	return defaultBundle, defaultErr
}

// Supported returns the available language codes, Fallback first.
func (b *Bundle) Supported() []string { return slices.Clone(b.langs) }

// Has reports whether lang has a locale file.
func (b *Bundle) Has(lang string) bool {
	_, ok := b.messages[lang]
	return ok
}

// Messages returns every message for lang, English filling the gaps.
func (b *Bundle) Messages(lang string) map[string]string {
	out := make(map[string]string, len(b.messages[Fallback]))
	for k, v := range b.messages[Fallback] {
		out[k] = v
	}
	if lang != Fallback {
		for k, v := range b.messages[lang] {
			out[k] = v
		}
	}
	return out
}

// T returns the message for key in lang (English when missing, the key
// itself when unknown), with each {name} replaced by args[name].
func (b *Bundle) T(lang, key string, args map[string]string) string {
	msg, ok := b.messages[lang][key]
	if !ok {
		if msg, ok = b.messages[Fallback][key]; !ok {
			msg = key
		}
	}
	return Format(msg, args)
}

var placeholderRe = regexp.MustCompile(`\{([A-Za-z0-9_]+)\}`)

// Format replaces each {name} in msg with args[name]; unknown names are
// left as they are.
func Format(msg string, args map[string]string) string {
	if len(args) == 0 {
		return msg
	}
	return placeholderRe.ReplaceAllStringFunc(msg, func(m string) string {
		if v, ok := args[m[1:len(m)-1]]; ok {
			return v
		}
		return m
	})
}

// Placeholders returns the sorted, distinct {name} placeholders of msg.
func Placeholders(msg string) []string {
	var names []string
	for _, m := range placeholderRe.FindAllStringSubmatch(msg, -1) {
		names = append(names, m[1])
	}
	slices.Sort(names)
	return slices.Compact(names)
}

// Resolve turns a language setting into an available language: Auto
// follows the OS, anything unavailable gives Fallback.
func (b *Bundle) Resolve(setting string) string {
	lang := setting
	if setting == Auto || setting == "" {
		lang = DetectOS(b.Has)
	}
	if b.Has(lang) {
		return lang
	}
	return Fallback
}

// parseLocale extracts the language code from a POSIX locale
// ("fr_FR.UTF-8@euro" → "fr") or a BCP 47 tag ("de-AT" → "de"). It returns
// "" for empty, "C" and "POSIX" locales.
func parseLocale(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexAny(s, ".@"); i >= 0 {
		s = s[:i]
	}
	if i := strings.IndexAny(s, "_-"); i >= 0 {
		s = s[:i]
	}
	s = strings.ToLower(s)
	if s == "c" || s == "posix" {
		return ""
	}
	return s
}

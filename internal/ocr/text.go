package ocr

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// CleanText joins Tesseract's lines into one paragraph: subtitles and
// on-screen text are broken into lines for layout, not meaning.
// A word split by a hyphen at the end of a line is glued back together.
func CleanText(raw string) string {
	var b strings.Builder
	for _, line := range strings.Split(raw, "\n") {
		line = strings.Join(strings.Fields(line), " ")
		if line == "" || isNoise(line) {
			continue
		}
		if b.Len() > 0 {
			prev := b.String()
			first, _ := utf8.DecodeRuneInString(line)
			splitWord := strings.HasSuffix(prev, "-") && !strings.HasSuffix(prev, " -")
			switch {
			case splitWord && unicode.IsLower(first):
				// "Artge-" + "nossen" → "Artgenossen"
				s := strings.TrimSuffix(prev, "-")
				b.Reset()
				b.WriteString(s)
			case splitWord:
				// "Nord-" + "Ostsee" → "Nord-Ostsee": keep the hyphen, no space
			default:
				b.WriteByte(' ')
			}
		}
		b.WriteString(line)
	}
	return b.String()
}

// isNoise reports lines with no real word in them (no run of two letters
// or digits), which Tesseract often produces from background texture:
// "1 ” a", "| — .". A short line like "Ja." or "OK" is kept.
func isNoise(line string) bool {
	run := 0
	for _, r := range line {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			run++
			if run >= 2 {
				return false
			}
		} else {
			run = 0
		}
	}
	return true
}

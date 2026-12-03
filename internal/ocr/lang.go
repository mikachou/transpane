package ocr

import "strings"

// deeplToTesseract maps DeepL language codes to Tesseract language packs.
var deeplToTesseract = map[string]string{
	"AR": "ara", "BG": "bul", "CS": "ces", "DA": "dan", "DE": "deu",
	"EL": "ell", "EN": "eng", "ES": "spa", "ET": "est", "FI": "fin",
	"FR": "fra", "HE": "heb", "HU": "hun", "ID": "ind", "IT": "ita",
	"JA": "jpn", "KO": "kor", "LT": "lit", "LV": "lav", "NB": "nor",
	"NL": "nld", "PL": "pol", "PT": "por", "RO": "ron", "RU": "rus",
	"SK": "slk", "SL": "slv", "SV": "swe", "TH": "tha", "TR": "tur",
	"UK": "ukr", "VI": "vie", "ZH": "chi_sim",
}

// TesseractLang returns the Tesseract pack for a DeepL source language
// ("DE", "EN-GB", "pt-BR"…). ok is false for "auto" or unknown codes.
func TesseractLang(deeplCode string) (lang string, ok bool) {
	code := strings.ToUpper(strings.TrimSpace(deeplCode))
	if i := strings.IndexByte(code, '-'); i > 0 {
		code = code[:i]
	}
	lang, ok = deeplToTesseract[code]
	return lang, ok
}

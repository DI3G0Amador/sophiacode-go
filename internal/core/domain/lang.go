package domain

import "strings"

// Lang represents a supported SophiaCode output language.
type Lang string

const (
	LangEN Lang = "en"
	LangPT Lang = "pt"
)

// NormalizeLang normalizes user-provided language identifiers, defaulting to English.
func NormalizeLang(raw string) Lang {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "pt", "pt-br", "pt_br", "portuguese", "português", "portugues":
		return LangPT
	default:
		return LangEN
	}
}

// IsPT reports whether the language resolves to Portuguese.
func (l Lang) IsPT() bool {
	return NormalizeLang(string(l)) == LangPT
}

package domain

import "slices"

// Language is the ISO 639-1 code of a language that the site is available in. It is empty if a
// user hasn't chosen one.
type Language string

const (
	English Language = "en"
	German  Language = "de"
)

var Languages = []Language{English, German}

// Name returns the English name, which can be translated.
func (l Language) Name() string {
	switch l {
	case English:
		return "English"
	case German:
		return "German"
	}
	return string(l)
}

// NativeName returns what speakers of the language call it.
func (l Language) NativeName() string {
	if l == German {
		return "Deutsch"
	}
	return l.Name()
}

func (l Language) IsSupported() bool {
	return slices.Contains(Languages, l)
}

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

func (l Language) IsSupported() bool {
	return slices.Contains(Languages, l)
}

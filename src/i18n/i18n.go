// Package i18n translates the texts that users see. The English text itself is the key, so
// texts without a translation are shown in English.
package i18n

import (
	"context"
	"fmt"

	"github.com/mr-flannery/go-recipe-book/src/domain"
)

// Translations holds all languages except English.
var Translations = map[domain.Language]map[string]string{
	domain.German: german,
}

// Translate formats the translated text like fmt.Sprintf if there are args. Translations can
// use explicit indexes like %[2]s to change the order.
func Translate(language domain.Language, text string, args ...any) string {
	if translated, ok := Translations[language][text]; ok {
		text = translated
	}
	if len(args) == 0 {
		return text
	}
	return fmt.Sprintf(text, args...)
}

// T translates into the language of the context.
func T(ctx context.Context, text string, args ...any) string {
	return Translate(FromContext(ctx), text, args...)
}

type contextKey struct{}

func WithLanguage(ctx context.Context, language domain.Language) context.Context {
	return context.WithValue(ctx, contextKey{}, language)
}

func FromContext(ctx context.Context) domain.Language {
	if language, ok := ctx.Value(contextKey{}).(domain.Language); ok {
		return language
	}
	return domain.English
}

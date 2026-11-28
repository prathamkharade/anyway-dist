// Package i18n translates the customer-facing interface (en / hi / mr).
//
// Decision (docs/product.md): UI strings live here in code – no runtime cost,
// no translation service. Catalogue names have optional hi/mr columns;
// product names and descriptions are shown as typed. The admin panel is English.
package i18n

import (
	"context"
	"fmt"

	"app/internal/httpx"
)

type Lang struct{ Code, Name string }

var Langs = []Lang{{"en", "English"}, {"hi", "हिन्दी"}, {"mr", "मराठी"}}

func Valid(code string) bool {
	for _, l := range Langs {
		if l.Code == code {
			return true
		}
	}
	return false
}

// T returns the translation of key in the request's language (falls back to English, then the key).
func T(ctx context.Context, key string) string {
	lang := httpx.VD(ctx).Lang
	if v, ok := dict[lang][key]; ok {
		return v
	}
	if v, ok := dict["en"][key]; ok {
		return v
	}
	return key
}

// Tf is T with fmt.Sprintf arguments.
func Tf(ctx context.Context, key string, args ...any) string {
	return fmt.Sprintf(T(ctx, key), args...)
}

// Pick chooses the localised catalogue name when one was entered.
func Pick(ctx context.Context, en, hi, mr string) string {
	switch httpx.VD(ctx).Lang {
	case "hi":
		if hi != "" {
			return hi
		}
	case "mr":
		if mr != "" {
			return mr
		}
	}
	return en
}

// Keys returns all English keys (tests check every language has them).
func Keys() []string {
	var k []string
	for key := range dict["en"] {
		k = append(k, key)
	}
	return k
}

// Has reports whether lang defines key.
func Has(lang, key string) bool { _, ok := dict[lang][key]; return ok }

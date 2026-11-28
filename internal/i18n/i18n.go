// SPDX-License-Identifier: MIT

// Package i18n loads the interface catalogues.
//
// Portuguese (Portugal) is the product language and the default. English is
// shipped alongside it; every visible string is looked up here, never written
// as a literal in the interface code.
package i18n

import (
	"encoding/json"
	"fmt"

	"github.com/nasp2000/columgo/assets"
)

// Languages lists the catalogues that ship with the application, in the
// order they are offered in the settings screen.
var Languages = []string{"pt-PT", "en"}

// DefaultLang is used when nothing else is selected.
const DefaultLang = "pt-PT"

// Catalog resolves message keys for one language.
type Catalog struct {
	lang     string
	messages map[string]string
	fallback map[string]string
}

// New loads the catalogue for lang. An unknown language falls back to the
// default. A broken embedded catalogue is a programming error and panics.
func New(lang string) *Catalog {
	if !supported(lang) {
		lang = DefaultLang
	}
	c := &Catalog{lang: lang, messages: load(lang)}
	if lang != DefaultLang {
		c.fallback = load(DefaultLang)
	}
	return c
}

// Lang returns the catalogue language.
func (c *Catalog) Lang() string { return c.lang }

// T returns the message for key. Unknown keys are returned unchanged so that
// a missing translation is visible instead of blank.
func (c *Catalog) T(key string) string {
	if v, ok := c.messages[key]; ok {
		return v
	}
	if v, ok := c.fallback[key]; ok {
		return v
	}
	return key
}

// Tf is T with formatting arguments.
func (c *Catalog) Tf(key string, args ...any) string {
	return fmt.Sprintf(c.T(key), args...)
}

func supported(lang string) bool {
	for _, l := range Languages {
		if l == lang {
			return true
		}
	}
	return false
}

func load(lang string) map[string]string {
	raw, err := assets.Catalog(lang)
	if err != nil {
		panic(fmt.Sprintf("i18n: catalogue %q: %v", lang, err))
	}
	m := make(map[string]string, 256)
	if err := json.Unmarshal(raw, &m); err != nil {
		panic(fmt.Sprintf("i18n: catalogue %q is not valid JSON: %v", lang, err))
	}
	return m
}

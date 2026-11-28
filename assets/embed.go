// SPDX-License-Identifier: MIT

// Package assets embeds the files the application ships with: fonts,
// document templates, translations and icons.
//
// Keeping them inside the binary is what makes the executable portable: no
// data directory, no installer and no missing font on a fresh machine.
package assets

import (
	"embed"
	"fmt"
	"io/fs"
)

//go:embed fonts/*.ttf templates/*.json i18n/*.json icons/*.png
var content embed.FS

// FS exposes the embedded tree for callers that need to walk it.
var FS fs.FS = content

// Font returns the bytes of an embedded font, by file name.
func Font(name string) ([]byte, error) {
	return content.ReadFile("fonts/" + name)
}

// Template returns the bytes of an embedded document template.
func Template(name string) ([]byte, error) {
	return content.ReadFile("templates/" + name)
}

// Catalog returns the bytes of a translation catalogue.
func Catalog(lang string) ([]byte, error) {
	return content.ReadFile("i18n/" + lang + ".json")
}

// Icon returns the application icon as PNG bytes.
func Icon() ([]byte, error) {
	return content.ReadFile("icons/icon-256.png")
}

// MustFont is Font for call sites that cannot fail (embedded files).
func MustFont(name string) []byte {
	b, err := Font(name)
	if err != nil {
		panic(fmt.Sprintf("assets: font %q: %v", name, err))
	}
	return b
}

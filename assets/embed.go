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
	"sort"
	"strings"
)

//go:embed fonts/*.ttf templates/*.json i18n/*.json icons/*.png icons/*.svg
var content embed.FS

// FS exposes the embedded tree for callers that need to walk it.
var FS fs.FS = content

// Font returns the bytes of an embedded font, by file name.
func Font(name string) ([]byte, error) {
	return content.ReadFile("fonts/" + name)
}

// Template returns the bytes of an embedded document template. Name is the
// file name with its .json suffix; ids from TemplateNames need that suffix.
func Template(name string) ([]byte, error) {
	if name == "" || !strings.HasSuffix(name, ".json") ||
		strings.ContainsAny(name, `/\`) || strings.Contains(name, "..") {
		return nil, fmt.Errorf("assets: invalid template %q", name)
	}
	return content.ReadFile("templates/" + name)
}

// TemplateNames returns the ids of the embedded templates, sorted. An id is
// the file name without .json and is what document code and the CLI select.
func TemplateNames() []string {
	entries, err := fs.ReadDir(content, "templates")
	if err != nil {
		return nil
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		names = append(names, strings.TrimSuffix(entry.Name(), ".json"))
	}
	sort.Strings(names)
	return names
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

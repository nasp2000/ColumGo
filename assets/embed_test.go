// SPDX-License-Identifier: MIT

package assets

import (
	"encoding/json"
	"testing"
)

// Typical case: the embedded catalogue lists every document template in a
// stable order and every id resolves to a file whose identity matches.
func TestTemplateNames(t *testing.T) {
	want := []string{"flyer-a4", "pedigree-3", "pedigree-4", "pedigree-4-mono"}
	got := TemplateNames()
	if len(got) != len(want) {
		t.Fatalf("TemplateNames() = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("TemplateNames() = %v, want %v", got, want)
		}
		raw, err := Template(got[i] + ".json")
		if err != nil {
			t.Fatal(err)
		}
		var meta struct {
			ID          string `json:"id"`
			Kind        string `json:"kind"`
			Generations int    `json:"generations"`
		}
		if err := json.Unmarshal(raw, &meta); err != nil {
			t.Fatalf("template %s is not valid JSON: %v", got[i], err)
		}
		if meta.ID != got[i] {
			t.Errorf("template %s declares id %q", got[i], meta.ID)
		}
		kind := meta.Kind
		if kind == "" {
			kind = "pedigree"
		}
		if kind == "pedigree" && (meta.Generations < 3 || meta.Generations > 6) {
			t.Errorf("template %s declares %d generations", got[i], meta.Generations)
		}
		if kind == "flyer" && meta.Generations != 0 {
			t.Errorf("flyer template %s declares %d generations", got[i], meta.Generations)
		}
	}
}

// Invalid case: names are ids from an embedded directory, never a path into
// another embedded tree, and never a name without its file suffix.
func TestTemplateRejectsInvalidNames(t *testing.T) {
	for _, name := range []string{
		"", "pedigree-4", "missing.json", "../i18n/en.json", "i18n/en.json",
	} {
		if raw, err := Template(name); err == nil {
			t.Errorf("Template(%q) = %d bytes, want an error", name, len(raw))
		}
	}
}

// SPDX-License-Identifier: MIT

package service

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nasp2000/columgo/internal/store"
)

const documentRing = "POR 2024 1234567"

// Typical case: both document kinds are generated, recorded and listed by
// ring or without a filter, with a checksum and a real PDF on disk.
func TestDocumentsGenerationTypical(t *testing.T) {
	db := desktopFixture(t)
	pedigree, err := PedigreeDocument(db, documentRing, "pedigree-3", "PEDIGREE", 3)
	if err != nil {
		t.Fatal(err)
	}
	if pedigree.Record.Kind != store.DocumentPedigree ||
		pedigree.Record.TemplateID != "pedigree-3" ||
		len(pedigree.Record.SHA256) != 64 || pedigree.Bytes < 1000 {
		t.Fatalf("pedigree = %+v", pedigree)
	}
	flyer, err := FlyerDocument(db, documentRing, "flyer-a4", flyerLabels())
	if err != nil {
		t.Fatal(err)
	}
	if flyer.Record.Kind != store.DocumentFlyer || flyer.Bytes < 1000 {
		t.Fatalf("flyer = %+v", flyer)
	}
	for _, item := range []*GeneratedDocument{pedigree, flyer} {
		if _, err := filepath.Abs(filepath.Join(filepath.Dir(db), item.Record.Path)); err != nil {
			t.Fatal(err)
		}
	}
	rows, err := Documents(db, documentRing)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 {
		t.Fatalf("documents of ring = %d, want 2", len(rows))
	}
	all, err := Documents(db, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 2 {
		t.Fatalf("all documents = %d, want 2", len(all))
	}
}

// Limit case: an empty template id and zero generations use the values from
// the embedded template, and a database with no documents lists none.
func TestDocumentsGenerationLimit(t *testing.T) {
	db := desktopFixture(t)
	rows, err := Documents(db, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 0 {
		t.Fatalf("empty listing = %+v", rows)
	}
	pedigree, err := PedigreeDocument(db, documentRing, "", "PEDIGREE", 0)
	if err != nil {
		t.Fatal(err)
	}
	if pedigree.Record.TemplateID != "pedigree-4" {
		t.Fatalf("default template = %q", pedigree.Record.TemplateID)
	}
	flyer, err := FlyerDocument(db, documentRing, "", flyerLabels())
	if err != nil {
		t.Fatal(err)
	}
	if flyer.Record.TemplateID != "flyer-a4" {
		t.Fatalf("default flyer template = %q", flyer.Record.TemplateID)
	}
}

// Invalid case: a template of the other kind, an out-of-range depth and an
// unknown ring are rejected before a file is recorded.
func TestDocumentsGenerationInvalid(t *testing.T) {
	db := desktopFixture(t)
	if _, err := PedigreeDocument(db, documentRing, "flyer-a4", "PEDIGREE", 3); !errors.Is(err, ErrPedigreeTemplate) {
		t.Fatalf("pedigree with flyer template: %v", err)
	}
	if _, err := FlyerDocument(db, documentRing, "pedigree-4", flyerLabels()); !errors.Is(err, ErrFlyerTemplate) {
		t.Fatalf("flyer with pedigree template: %v", err)
	}
	_, err := PedigreeDocument(db, documentRing, "pedigree-3", "PEDIGREE", 2)
	var rejection *store.Error
	if !errors.As(err, &rejection) || rejection.Key != store.KeyGenerationsInvalid {
		t.Fatalf("bad depth: %v", err)
	}
	_, err = FlyerDocument(db, "POR 99 9999999", "flyer-a4", flyerLabels())
	if err == nil || !strings.Contains(err.Error(), store.KeyPigeonMissing) {
		t.Fatalf("unknown ring: %v", err)
	}
	if _, err := Documents(db, "POR 99 9999999"); err == nil {
		t.Fatal("listing an unknown ring succeeded")
	}
	rows, err := Documents(db, "")
	if err != nil || len(rows) != 0 {
		t.Fatalf("invalid inputs recorded %d documents, err = %v", len(rows), err)
	}
}

// SPDX-License-Identifier: MIT

package service

import (
	"bytes"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nasp2000/columgo/internal/store"
)

func flyerLabels() FlyerLabels {
	return FlyerLabels{Title: "PANFLETO", Contacts: "Contactos", Owner: "Proprietário", Loft: "Pombal"}
}

// Typical case: the seeded bird supplies its ring, name, loft address and
// contacts, and the declarative style comes from the embedded template.
func TestFlyerDataTypical(t *testing.T) {
	db := desktopFixture(t)
	in, err := FlyerData(db, "POR 2024 1234567", "flyer-a4", flyerLabels())
	if err != nil {
		t.Fatal(err)
	}
	if in.Title != "PANFLETO" || in.Ring != "POR 2024 1234567" || in.Name == "" {
		t.Fatalf("flyer input = %+v", in)
	}
	if len(in.Details) == 0 || len(in.Contacts) == 0 {
		t.Fatalf("details = %v, contacts = %v", in.Details, in.Contacts)
	}
	if !hasLine(in.FooterInfo, "Pombal: Pombal de Demonstração") {
		t.Fatalf("footer info = %v", in.FooterInfo)
	}
	if in.Style.ContactSize >= in.Style.DetailSize {
		t.Fatal("contact lines are not smaller than detail lines")
	}
	if in.Style.PhotoX >= in.Style.DetailX || in.Style.ContactY < in.Style.PhotoY {
		t.Fatal("photo and contacts are not in opposite corners")
	}
}

func hasLine(lines []string, want string) bool {
	for _, line := range lines {
		if line == want {
			return true
		}
	}
	return false
}

// Limit case: the loft owner plus owner-role contacts form one owner line and
// duplicates are removed. An unknown loft id returns no lines.
func TestOwnerNamesAndFooterLines(t *testing.T) {
	db := filepath.Join(t.TempDir(), "owners.sqlite")
	s, err := store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	loft, err := s.CreateLoft(store.LoftInput{Name: "Norte", Owner: "Ana"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddContact(store.ContactInput{
		Name: "ana", Entity: store.AttachmentLoft, EntityID: loft.ID, Role: "owner",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddContact(store.ContactInput{
		Name: "Rui", Entity: store.AttachmentLoft, EntityID: loft.ID, Role: "proprietário",
	}); err != nil {
		t.Fatal(err)
	}
	bird, err := s.CreatePigeon(store.PigeonInput{LoftID: loft.ID, Ring: "POR 24 7400001"})
	if err != nil {
		t.Fatal(err)
	}
	names := OwnerNames(s, loft.ID)
	if len(names) != 2 || names[0] != "Ana" || names[1] != "Rui" {
		t.Fatalf("owners = %v", names)
	}
	lines := LoftFooterLines(s, bird, "Proprietário", "Pombal")
	if len(lines) != 2 || lines[0] != "Proprietário: Ana, Rui" || lines[1] != "Pombal: Norte" {
		t.Fatalf("footer lines = %v", lines)
	}
	if got := OwnerNames(s, "missing"); len(got) != 0 {
		t.Fatalf("unknown loft owners = %v", got)
	}
}

// Limit case: a bird with no photo, notes or loft contacts still produces one
// A4 page with the ring and the name, and repeated blank lines are removed.
func TestFlyerPDFLimit(t *testing.T) {
	db := filepath.Join(t.TempDir(), "data.sqlite")
	s, err := store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	loft, err := s.CreateLoft(store.LoftInput{Name: "Sul"})
	if err != nil {
		t.Fatal(err)
	}
	bird, err := s.CreatePigeon(store.PigeonInput{LoftID: loft.ID, Ring: "POR 2025 0000001", Name: "Sem Foto"})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}

	in, err := FlyerData(db, bird.Ring, "", flyerLabels())
	if err != nil {
		t.Fatal(err)
	}
	if in.Photo != nil || len(in.Contacts) != 0 {
		t.Fatalf("photo = %v, contacts = %v", in.Photo, in.Contacts)
	}
	for _, line := range in.Details {
		if strings.TrimSpace(line) == "" {
			t.Fatal("blank detail line survived compactLines")
		}
	}
	pdf, err := FlyerPDF(db, bird.Ring, "", flyerLabels())
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(pdf, []byte("%PDF-")) ||
		!bytes.Contains(pdf, []byte("/MediaBox [ 0 0 595.00 842.00 ]")) {
		t.Fatal("flyer is not one A4 page")
	}
}

// Invalid case: an unknown ring is a store error, while a missing or non-flyer
// template is rejected before the database is opened.
func TestFlyerInvalid(t *testing.T) {
	db := desktopFixture(t)
	if _, err := FlyerData(db, "POR 99 9999999", "flyer-a4", flyerLabels()); errorKey(err) != store.KeyPigeonMissing {
		t.Fatalf("error key = %q, want %q", errorKey(err), store.KeyPigeonMissing)
	}
	if _, err := FlyerData(db, "POR 2024 1234567", "missing-template", flyerLabels()); !errors.Is(err, ErrFlyerTemplate) {
		t.Fatalf("unknown template error = %v", err)
	}
	if _, err := FlyerPDF(db, "POR 2024 1234567", "pedigree-4", flyerLabels()); !errors.Is(err, ErrFlyerTemplate) {
		t.Fatalf("pedigree template error = %v", err)
	}
}

// Wizard options: generations build a pedigree tree; explicit contacts replace defaults.
func TestFlyerDataWithOptions(t *testing.T) {
	db := desktopFixture(t)
	withPedigree, err := FlyerDataWithOptions(db, "POR 2024 1234567", "flyer-a4", flyerLabels(), 3, nil)
	if err != nil {
		t.Fatal(err)
	}
	if withPedigree.Tree == nil || withPedigree.Generations != 3 {
		t.Fatalf("expected pedigree tree gens=3, got tree=%v gens=%d", withPedigree.Tree != nil, withPedigree.Generations)
	}
	if len(withPedigree.Contacts) == 0 {
		t.Fatal("default contacts missing")
	}

	onlyChosen, err := FlyerDataWithOptions(db, "POR 2024 1234567", "flyer-a4", flyerLabels(), 0, []string{"Meu contacto"})
	if err != nil {
		t.Fatal(err)
	}
	if len(onlyChosen.Contacts) != 1 || onlyChosen.Contacts[0] != "Meu contacto" {
		t.Fatalf("contacts = %v", onlyChosen.Contacts)
	}
	if onlyChosen.Tree != nil {
		t.Fatalf("unexpected pedigree tree: %+v", onlyChosen.Tree)
	}
}

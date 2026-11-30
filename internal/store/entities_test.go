// SPDX-License-Identifier: MIT

package store

import (
	"errors"
	"fmt"
	"testing"

	"github.com/nasp2000/columgo/internal/i18n"
)

func errorKey(t *testing.T, err error) string {
	t.Helper()
	if err == nil {
		t.Fatal("expected a validation error")
	}
	var e *Error
	if !errors.As(err, &e) {
		t.Fatalf("error %v is not a store.Error", err)
	}
	return e.Key
}

// Typical case: a loft with a contact, a bird with a valid ring, searches by
// ring and name, an edit and an archive.
func TestLoftContactAndPigeonCRUD(t *testing.T) {
	s, _ := tempDB(t)
	loft, err := s.CreateLoft(LoftInput{Name: "  Pombal do Norte ", Owner: "Ana", Country: "PT"})
	if err != nil {
		t.Fatal(err)
	}
	if loft.Name != "Pombal do Norte" || loft.CreatedAt.IsZero() {
		t.Fatalf("created loft = %+v", loft)
	}
	found, err := s.GetLoft(loft.ID)
	if err != nil || found.ID != loft.ID {
		t.Fatalf("GetLoft = %+v, %v", found, err)
	}
	if err := s.UpdateLoft(loft.ID, LoftInput{Name: "Pombal Actual", Country: "PT"}); err != nil {
		t.Fatal(err)
	}
	lofts, err := s.ListLofts()
	if err != nil || len(lofts) != 1 || lofts[0].Name != "Pombal Actual" {
		t.Fatalf("ListLofts = %+v, %v", lofts, err)
	}

	contact, err := s.AddContact(ContactInput{
		Name: "João", Entity: "loft", EntityID: loft.ID, Role: "criador",
	})
	if err != nil {
		t.Fatal(err)
	}
	contacts, err := s.Contacts("loft", loft.ID)
	if err != nil || len(contacts) != 1 || contacts[0].ID != contact.ID {
		t.Fatalf("Contacts = %+v, %v", contacts, err)
	}

	p, err := s.CreatePigeon(PigeonInput{
		LoftID: loft.ID, Ring: "POR 24 1234567", Name: "Alcance",
		Sex: "M", Strain: "Linha Norte",
	})
	if err != nil {
		t.Fatal(err)
	}
	if p.Ring != "POR 2024 1234567" || p.RingNumber != "1234567" ||
		p.RingYear != 2024 || p.RingCountry != "POR" || p.Sex != "M" ||
		p.Status != "ativo" || p.CreatedAt.IsZero() {
		t.Fatalf("created pigeon = %+v", p)
	}
	for _, q := range []string{"1234567", "ALCANCE"} {
		matches, err := s.ListPigeons(PigeonFilter{Query: q})
		if err != nil || len(matches) != 1 || matches[0].ID != p.ID {
			t.Fatalf("search %q = %+v, %v", q, matches, err)
		}
	}
	inLoft, err := s.ListPigeons(PigeonFilter{LoftID: loft.ID, Sex: "M"})
	if err != nil || len(inLoft) != 1 {
		t.Fatalf("filtered pigeons = %+v, %v", inLoft, err)
	}

	p.Name, p.Sex, p.Strain = "Vento", "F", "Linha Sul"
	if err := s.UpdatePigeon(*p); err != nil {
		t.Fatal(err)
	}
	edited, err := s.GetPigeon(p.ID)
	if err != nil || edited.Name != "Vento" || edited.Sex != "F" || edited.Strain != "Linha Sul" {
		t.Fatalf("after update = %+v, %v", edited, err)
	}
	if err := s.ArchivePigeon(p.ID); err != nil {
		t.Fatal(err)
	}
	active, err := s.ListPigeons(PigeonFilter{Status: "ativo"})
	if err != nil || len(active) != 0 {
		t.Fatalf("active pigeons = %+v, %v", active, err)
	}
	archived, err := s.ListPigeons(PigeonFilter{Status: "arquivado"})
	if err != nil || len(archived) != 1 {
		t.Fatalf("archived pigeons = %+v, %v", archived, err)
	}
}

// Boundary case: defaults, empty searches and a loft-sized list of birds.
func TestPigeonListDefaultsAndScale(t *testing.T) {
	s, _ := tempDB(t)
	loft, err := s.CreateLoft(LoftInput{Name: "Pombal"})
	if err != nil {
		t.Fatal(err)
	}
	first, err := s.CreatePigeon(PigeonInput{LoftID: loft.ID, Ring: "1234"})
	if err != nil {
		t.Fatal(err)
	}
	if first.Sex != "?" || first.BirthPrecision != "desconhecida" || first.Name != "" {
		t.Fatalf("defaults = %+v", first)
	}
	none, err := s.ListPigeons(PigeonFilter{Query: "sem-resultado"})
	if err != nil || len(none) != 0 {
		t.Fatalf("empty search = %+v, %v", none, err)
	}

	for i := 0; i < 120; i++ {
		_, err := s.CreatePigeon(PigeonInput{
			LoftID: loft.ID,
			Ring:   fmt.Sprintf("POR 24 %07d", 2000000+i),
			Name:   fmt.Sprintf("Pombo %d", i),
		})
		if err != nil {
			t.Fatalf("bird %d: %v", i, err)
		}
	}
	all, err := s.ListPigeons(PigeonFilter{})
	if err != nil || len(all) != 121 {
		t.Fatalf("all pigeons = %d, %v", len(all), err)
	}
	one, err := s.ListPigeons(PigeonFilter{Query: "2000055"})
	if err != nil || len(one) != 1 || one[0].Name != "Pombo 55" {
		t.Fatalf("search in 121 birds = %+v, %v", one, err)
	}
}

// Invalid case: every rule rejects the write before it reaches the database,
// and rejected writes leave no rows behind.
func TestEntityValidationRejectsBadWrites(t *testing.T) {
	s, _ := tempDB(t)
	_, err := s.CreateLoft(LoftInput{Name: " "})
	if key := errorKey(t, err); key != KeyLoftNameRequired {
		t.Fatalf("empty loft name key = %s", key)
	}
	if _, err := s.AddContact(ContactInput{Name: "Ana", Entity: "loft", EntityID: "ausente"}); errorKey(t, err) != KeyContactEntityMissing {
		t.Fatal("a contact must name an existing loft")
	}
	if _, err := s.CreatePigeon(PigeonInput{LoftID: "ausente", Ring: "POR 24 1111111"}); errorKey(t, err) != KeyLoftMissing {
		t.Fatal("a pigeon must name an existing loft")
	}

	loft, err := s.CreateLoft(LoftInput{Name: "Pombal"})
	if err != nil {
		t.Fatal(err)
	}
	for _, ring := range []string{"", "1", "ABC"} {
		_, err := s.CreatePigeon(PigeonInput{LoftID: loft.ID, Ring: ring})
		want := KeyRingRequired
		if ring != "" {
			want = KeyRingInvalid
		}
		if key := errorKey(t, err); key != want {
			t.Fatalf("ring %q key = %s, want %s", ring, key, want)
		}
	}
	if _, err := s.AddContact(ContactInput{Name: " "}); errorKey(t, err) != KeyContactNameRequired {
		t.Fatal("a contact needs a name")
	}

	good, err := s.CreatePigeon(PigeonInput{LoftID: loft.ID, Ring: "POR 24 1111111"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreatePigeon(PigeonInput{LoftID: loft.ID, Ring: "por-24-1111111"}); errorKey(t, err) != KeyRingDuplicate {
		t.Fatal("the same ring must not be registered twice")
	}
	if _, err := s.CreatePigeon(PigeonInput{LoftID: loft.ID, Ring: "POR 24 2222222", Sex: "X"}); errorKey(t, err) != KeySexInvalid {
		t.Fatal("sex X must be rejected")
	}
	if _, err := s.CreatePigeon(PigeonInput{LoftID: loft.ID, Ring: "POR 24 3333333", BirthPrecision: "semana"}); errorKey(t, err) != KeyPrecisionInvalid {
		t.Fatal("unknown date precision must be rejected")
	}
	if _, err := s.CreatePigeon(PigeonInput{LoftID: loft.ID, Ring: "POR 24 4444444", SireID: "ausente"}); errorKey(t, err) != KeyPigeonMissing {
		t.Fatal("an unknown parent must be rejected")
	}
	missing := *good
	missing.ID, missing.Ring = "ausente", "POR 24 5555555"
	if err := s.UpdatePigeon(missing); errorKey(t, err) != KeyPigeonMissing {
		t.Fatal("updating an unknown bird must be rejected")
	}
	if err := s.DeleteLoft(loft.ID); errorKey(t, err) != KeyLoftNotEmpty {
		t.Fatal("a loft with a bird must not be deleted")
	}
	if err := s.DeleteLoft("ausente"); errorKey(t, err) != KeyLoftMissing {
		t.Fatal("an unknown loft must not be deleted")
	}

	var pigeons, contacts int
	if err := s.DB().QueryRow(`SELECT count(*) FROM pigeon`).Scan(&pigeons); err != nil || pigeons != 1 {
		t.Fatalf("pigeon rows = %d, %v", pigeons, err)
	}
	if err := s.DB().QueryRow(`SELECT count(*) FROM contact`).Scan(&contacts); err != nil || contacts != 0 {
		t.Fatalf("contact rows = %d, %v", contacts, err)
	}
}

// Every validation key must render in both catalogues.
func TestValidationKeysAreTranslated(t *testing.T) {
	keys := []string{
		KeyLoftNameRequired, KeyLoftNotEmpty, KeyLoftMissing,
		KeyContactNameRequired, KeyContactEntityMissing, KeyContactMissing, KeyContactInUse,
		KeyRingRequired, KeyRingInvalid, KeyRingDuplicate,
		KeySexInvalid, KeyPrecisionInvalid, KeyPigeonMissing, KeyStatusInvalid,
		KeyGenerationsInvalid, KeyTreeDirectionInvalid,
		KeyAttachmentTypeInvalid, KeyAttachmentEntity, KeyAttachmentName,
		KeyAttachmentMIME, KeyAttachmentEmpty, KeyAttachmentLarge,
		KeyAttachmentMissing, KeyAttachmentInUse, KeyPhotoNotImage,
		KeyPhotoWrongBird,
		KeyImportEmpty, KeyImportMappingMissing, KeyImportLoftMissing,
		KeyImportRowLength, KeyImportDuplicateInFile,
	}
	pt, en := i18n.New("pt-PT"), i18n.New("en")
	for _, key := range keys {
		if got := pt.T(key); got == key {
			t.Errorf("missing Portuguese translation for %q", key)
		}
		if got := en.T(key); got == key {
			t.Errorf("missing English translation for %q", key)
		}
	}
}

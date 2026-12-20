// SPDX-License-Identifier: MIT

package service

import (
	"bytes"
	"image/png"
	"testing"

	"github.com/nasp2000/columgo/internal/store"
)

func TestPedigreePNGTypicalAndMonochrome(t *testing.T) {
	db := desktopFixture(t)
	for _, template := range []string{"pedigree-4", "pedigree-4-mono"} {
		data, err := PedigreePNG(db, "POR 2024 1234567", template, "Pedigree", 4, PedigreeLabels{Owner: "Proprietário", Loft: "Pombal"})
		if err != nil {
			t.Fatalf("%s: %v", template, err)
		}
		if !bytes.HasPrefix(data, []byte("\x89PNG\r\n\x1a\n")) {
			t.Fatalf("%s: not a PNG", template)
		}
		cfg, err := png.DecodeConfig(bytes.NewReader(data))
		if err != nil {
			t.Fatalf("%s: %v", template, err)
		}
		if cfg.Width < 1000 || cfg.Height < 1400 || cfg.Width >= cfg.Height {
			t.Fatalf("%s: size %dx%d is not an A4 image", template, cfg.Width, cfg.Height)
		}
	}
}

func TestPedigreePNGInvalid(t *testing.T) {
	db := desktopFixture(t)
	if _, err := PedigreePNG(db, "POR 2024 1234567", "flyer-a4", "Pedigree", 4, PedigreeLabels{}); err == nil {
		t.Fatal("flyer template accepted as pedigree image")
	}
	if _, err := PedigreePNG(db, "POR 2024 1234567", "pedigree-4", "Pedigree", 2, PedigreeLabels{}); err == nil {
		t.Fatal("two generations accepted")
	}
	if _, err := PedigreePNG(db, "POR 2024 1234567", "missing", "Pedigree", 4, PedigreeLabels{}); err == nil {
		t.Fatal("missing template accepted")
	}
}

func TestSaleLinePrintsOnPedigreeAndFlyer(t *testing.T) {
	db := desktopFixture(t)
	if line, err := LoadSaleLine(db); err != nil || line != "" {
		t.Fatalf("initial sale line = %q, %v", line, err)
	}
	if err := SaveSaleLine(db, "  À venda   50 € "); err != nil {
		t.Fatal(err)
	}
	if line, err := LoadSaleLine(db); err != nil || line != "À venda 50 €" {
		t.Fatalf("saved sale line = %q, %v", line, err)
	}
	ped, err := PedigreeDataWithLabels(db, "POR 2024 1234567", "Pedigree", 4, PedigreeLabels{Owner: "Dono", Loft: "Pombal"})
	if err != nil {
		t.Fatal(err)
	}
	if len(ped.FooterInfo) == 0 || ped.FooterInfo[len(ped.FooterInfo)-1] != "À venda 50 €" {
		t.Fatalf("pedigree footer = %v", ped.FooterInfo)
	}
	flyer, err := FlyerDataWithOptions(db, "POR 2024 1234567", "flyer-a4", FlyerLabels{Owner: "Dono", Loft: "Pombal", Contacts: "Contactos"}, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(flyer.FooterInfo) == 0 || flyer.FooterInfo[len(flyer.FooterInfo)-1] != "À venda 50 €" {
		t.Fatalf("flyer footer = %v", flyer.FooterInfo)
	}
	if err := SaveSaleLine(db, "   "); err != nil {
		t.Fatal(err)
	}
	empty, err := PedigreeDataWithLabels(db, "POR 2024 1234567", "Pedigree", 4, PedigreeLabels{})
	if err != nil {
		t.Fatal(err)
	}
	if len(empty.FooterInfo) != 0 {
		t.Fatalf("empty sale line still printed: %v", empty.FooterInfo)
	}
}

func TestFamilyTreeSharedAncestors(t *testing.T) {
	db := t.TempDir() + "/shared.sqlite"
	s, err := store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	loft, _ := s.CreateLoft(store.LoftInput{Name: "Norte"})
	anchor, _ := s.CreatePigeon(store.PigeonInput{LoftID: loft.ID, Ring: "POR 2018 5550001", Name: "Avô"})
	sire, _ := s.CreatePigeon(store.PigeonInput{LoftID: loft.ID, Ring: "POR 2022 5550002", Name: "Pai", SireID: anchor.ID})
	dam, _ := s.CreatePigeon(store.PigeonInput{LoftID: loft.ID, Ring: "POR 2022 5550003", Name: "Mãe", SireID: anchor.ID})
	child, _ := s.CreatePigeon(store.PigeonInput{LoftID: loft.ID, Ring: "POR 2024 5550004", Sex: "M", SireID: sire.ID, DamID: dam.ID})
	s.Close()
	data, err := FamilyTree(db, child.Ring, TreeAscending, 4)
	if err != nil {
		t.Fatal(err)
	}
	if len(data.Shared) != 1 || data.Shared[0] != anchor.Ring+" — Avô" {
		t.Fatalf("shared = %v, want %s — Avô", data.Shared, anchor.Ring)
	}
}

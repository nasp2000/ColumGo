// SPDX-License-Identifier: MIT

package service

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/nasp2000/columgo/internal/store"
)

func csvFixture(t *testing.T) string {
	t.Helper()
	db := filepath.Join(t.TempDir(), "csv.sqlite")
	s, err := store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateLoft(store.LoftInput{Name: "Norte"}); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	return db
}

const pigeonCSV = `ring,name,sex,birth_date,colour,pattern,strain,loft,sire,dam,notes
POR 24 7800001,Pai,M,2022-03-01,azul,,Norte,Norte,,,
POR 24 7800002,Mãe,F,2023-04-02,azul,,Norte,Norte,,,
POR 24 7800003,Filho,,2024-05-03,azul malhado,malhado,Norte,Norte,POR 24 7800001,POR 24 7800002,criado em casa
`

// Typical case: three birds, their parents by ring and the free fields are
// stored; importing the same file again updates instead of duplicating.
func TestImportPigeonsTypical(t *testing.T) {
	db := csvFixture(t)
	result, err := ImportPigeons(db, []byte(pigeonCSV))
	if err != nil {
		t.Fatal(err)
	}
	if result.Created != 3 || result.Updated != 0 {
		t.Fatalf("result = %+v", result)
	}
	rows, err := Pigeons(db, "7800003")
	if err != nil || len(rows) != 1 {
		t.Fatalf("rows = %+v, %v", rows, err)
	}
	child := rows[0]
	if child.Name != "Filho" || child.Colour != "azul malhado" || child.Pattern != "malhado" ||
		child.BirthDate != "2024-05-03" || child.Notes != "criado em casa" ||
		child.SireID == "" || child.DamID == "" {
		t.Fatalf("child = %+v", child)
	}
	updated := strings.Replace(pigeonCSV, "criado em casa", "criado à mão", 1)
	result, err = ImportPigeons(db, []byte(updated))
	if err != nil {
		t.Fatal(err)
	}
	if result.Created != 0 || result.Updated != 3 {
		t.Fatalf("second result = %+v", result)
	}
	rows, err = Pigeons(db, "7800003")
	if err != nil || len(rows) != 1 || rows[0].Notes != "criado à mão" {
		t.Fatalf("updated rows = %+v, %v", rows, err)
	}
}

// Typical case: the exported file can be imported into a fresh database and
// keeps rings, loft and parent links.
func TestExportPigeonsRoundTrip(t *testing.T) {
	db := csvFixture(t)
	if _, err := ImportPigeons(db, []byte(pigeonCSV)); err != nil {
		t.Fatal(err)
	}
	data, err := ExportPigeons(db)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "POR 2024 7800003") || !strings.Contains(string(data), "POR 2024 7800001") {
		t.Fatalf("export = %s", data)
	}
	fresh := filepath.Join(t.TempDir(), "fresh.sqlite")
	if _, err := ImportPigeons(fresh, data); err != nil {
		t.Fatal(err)
	}
	rows, err := Pigeons(fresh, "7800003")
	if err != nil || len(rows) != 1 || rows[0].SireID == "" || rows[0].DamID == "" {
		t.Fatalf("round-trip rows = %+v, %v", rows, err)
	}
}

// Limit case: a semicolon file with a BOM and an unknown parent still imports;
// the unresolved link is counted and left empty.
func TestImportPigeonsLimits(t *testing.T) {
	db := csvFixture(t)
	data := "\ufeffring;name;sex;sire\nPOR 24 7800004;Órfão;;POR 24 9999999\n\n"
	result, err := ImportPigeons(db, []byte(data))
	if err != nil {
		t.Fatal(err)
	}
	if result.Created != 1 || result.MissingParents != 1 {
		t.Fatalf("result = %+v", result)
	}
	rows, err := Pigeons(db, "7800004")
	if err != nil || len(rows) != 1 || rows[0].Name != "Órfão" || rows[0].SireID != "" {
		t.Fatalf("rows = %+v, %v", rows, err)
	}
}

// Invalid case: empty files, a missing ring column, a bad ring, a bad sex and
// an import without any loft are refused.
func TestImportPigeonsInvalid(t *testing.T) {
	db := csvFixture(t)
	cases := []string{
		"",
		"name,sex\nX,M\n",
		"ring\nnao-e-anilha\n",
		"ring,sex\nPOR 24 7800005,X\n",
	}
	for _, data := range cases {
		if _, err := ImportPigeons(db, []byte(data)); err == nil {
			t.Fatalf("accepted %q", data)
		}
	}
	fresh := filepath.Join(t.TempDir(), "no-loft.sqlite")
	if _, err := ImportPigeons(fresh, []byte("ring\nPOR 24 7800006\n")); err == nil {
		t.Fatal("import without a loft was accepted")
	}
}

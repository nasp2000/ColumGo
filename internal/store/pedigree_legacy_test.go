// SPDX-License-Identifier: MIT

package store

import (
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"
)

// createDatabaseAtVersion applies the embedded migrations up to version and
// leaves user_version there, so a test can migrate a database that predates
// the D17 columns.
func createDatabaseAtVersion(t *testing.T, path string, version int) *sql.DB {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", "file:"+url.PathEscape(path))
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	entries, err := migrations.ReadDir("migrations")
	if err != nil {
		db.Close()
		t.Fatal(err)
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".sql") {
			names = append(names, entry.Name())
		}
	}
	sort.Strings(names)
	for _, name := range names {
		v, err := versionOf(name)
		if err != nil {
			db.Close()
			t.Fatal(err)
		}
		if v > version {
			break
		}
		body, err := migrations.ReadFile("migrations/" + name)
		if err != nil {
			db.Close()
			t.Fatal(err)
		}
		if _, err := db.Exec(string(body)); err != nil {
			db.Close()
			t.Fatalf("applying %s: %v", name, err)
		}
	}
	if _, err := db.Exec(fmt.Sprintf("PRAGMA user_version = %d", version)); err != nil {
		db.Close()
		t.Fatal(err)
	}
	return db
}

// Typical migration: a database from before D17 keeps its birds and gains the
// origin and phenotype columns, which read back empty until a value is set.
func TestMigrationKeepsPigeonsAndAddsPedigreeColumns(t *testing.T) {
	path := filepath.Join(t.TempDir(), "database", "v4.sqlite")
	db := createDatabaseAtVersion(t, path, 4)
	now := Timestamp(time.Now())
	mustExecDB(t, db, `INSERT INTO loft (id, name, created_at, updated_at) VALUES ('l1', 'Pombal', ?, ?)`, now, now)
	mustExecDB(t, db, `INSERT INTO pigeon (id, loft_id, ring, ring_number, name, created_at, updated_at)
		VALUES ('p1', 'l1', 'POR 24 1111111', '1111111', 'Alcance', ?, ?)`, now, now)
	closeDB(t, db)

	s, err := Open(path)
	if err != nil {
		t.Fatalf("migrating v4: %v", err)
	}
	defer s.Close()
	if got, want := schemaVersion(t, s.DB()), currentSchemaVersion(t); got != want {
		t.Fatalf("schema version = %d, want %d", got, want)
	}
	for _, column := range []string{
		"origin_country", "sire_origin", "dam_origin",
		"race", "eyes", "feather", "wing", "aspect",
	} {
		if !hasColumn(t, s.DB(), "pigeon", column) {
			t.Fatalf("pigeon.%s was not added", column)
		}
	}
	p, err := s.GetPigeon("p1")
	if err != nil {
		t.Fatalf("reading migrated bird: %v", err)
	}
	if p.Name != "Alcance" || p.Ring != "POR 24 1111111" {
		t.Fatalf("migrated bird = %+v", p)
	}
	if p.SireOrigin != "" || p.DamOrigin != "" || p.OriginCountry != "" ||
		p.Race != "" || p.Eyes != "" || p.Feather != "" || p.Wing != "" || p.Aspect != "" {
		t.Fatalf("new pedigree fields are not empty on an old bird: %+v", p)
	}
}

// Typical case: a bird linked to two parents stores the phenotype codes and
// reads them back; each parent origin comes from the linked record.
func TestPigeonParentsOriginsAndPhenotypeRoundTrip(t *testing.T) {
	s, _ := tempDB(t)
	loft, err := s.CreateLoft(LoftInput{Name: "Norte"})
	if err != nil {
		t.Fatal(err)
	}
	sire, err := s.CreatePigeon(PigeonInput{
		LoftID: loft.ID, Ring: "POR 24 1111111", Sex: "M",
		OriginCountry: "POR", Colour: "azul_barrado",
		Race: "fundo", Eyes: "laranja", Feather: "lisa", Wing: "normal",
		Aspect: "tipo",
	})
	if err != nil {
		t.Fatal(err)
	}
	dam, err := s.CreatePigeon(PigeonInput{
		LoftID: loft.ID, Ring: "BEL 24 2222222", Sex: "F", OriginCountry: "BEL",
	})
	if err != nil {
		t.Fatal(err)
	}
	child, err := s.CreatePigeon(PigeonInput{
		LoftID: loft.ID, Ring: "POR 24 3333333", Sex: "M",
		SireID: sire.ID, DamID: dam.ID,
	})
	if err != nil {
		t.Fatal(err)
	}

	got, err := s.GetPigeon(child.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.SireID != sire.ID || got.DamID != dam.ID {
		t.Fatalf("parent links = %q, %q; want %q, %q", got.SireID, got.DamID, sire.ID, dam.ID)
	}
	if got.SireOrigin != "" || got.DamOrigin != "" {
		t.Fatalf("text origins stored beside links: %q, %q", got.SireOrigin, got.DamOrigin)
	}
	sireOrigin, damOrigin, err := s.ParentOrigins(got)
	if err != nil {
		t.Fatal(err)
	}
	if sireOrigin != "POR" || damOrigin != "BEL" {
		t.Fatalf("derived origins = %q, %q; want POR, BEL", sireOrigin, damOrigin)
	}

	sireAgain, err := s.GetPigeon(sire.ID)
	if err != nil {
		t.Fatal(err)
	}
	want := PigeonInput{
		Colour: "azul_barrado", Race: "fundo", Eyes: "laranja",
		Feather: "lisa", Wing: "normal", Aspect: "tipo", OriginCountry: "POR",
	}
	if sireAgain.Colour != want.Colour || sireAgain.Race != want.Race ||
		sireAgain.Eyes != want.Eyes || sireAgain.Feather != want.Feather ||
		sireAgain.Wing != want.Wing || sireAgain.Aspect != want.Aspect ||
		sireAgain.OriginCountry != want.OriginCountry {
		t.Fatalf("phenotype round trip = %+v; want %+v", sireAgain, want)
	}
}

// Boundary case: a parent known only as text keeps its origin in the dedicated
// field, case and spacing are normalised for catalogue codes, and an edit does
// not lose either value.
func TestPigeonTextParentOriginsSurviveEdit(t *testing.T) {
	s, _ := tempDB(t)
	loft, err := s.CreateLoft(LoftInput{Name: "Sul"})
	if err != nil {
		t.Fatal(err)
	}
	bird, err := s.CreatePigeon(PigeonInput{
		LoftID: loft.ID, Ring: "POR 24 4444444",
		SireOrigin: "  Alemanha - linha desconhecida ",
		DamOrigin:  "Mãe comprada - sem anilha",
		Race:       " GRAN_FUNDO ",
	})
	if err != nil {
		t.Fatal(err)
	}
	got, err := s.GetPigeon(bird.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.SireOrigin != "Alemanha - linha desconhecida" ||
		got.DamOrigin != "Mãe comprada - sem anilha" || got.Race != "gran_fundo" {
		t.Fatalf("text origin or phenotype = %+v", got)
	}
	got.Notes = "editado"
	if err := s.UpdatePigeon(*got); err != nil {
		t.Fatal(err)
	}
	again, err := s.GetPigeon(bird.ID)
	if err != nil {
		t.Fatal(err)
	}
	if again.SireOrigin != got.SireOrigin || again.DamOrigin != got.DamOrigin ||
		again.Race != got.Race {
		t.Fatalf("edit lost pedigree fields: %+v", again)
	}
	sireOrigin, damOrigin, err := s.ParentOrigins(again)
	if err != nil {
		t.Fatal(err)
	}
	if sireOrigin != "Alemanha - linha desconhecida" ||
		damOrigin != "Mãe comprada - sem anilha" {
		t.Fatalf("text origins = %q, %q", sireOrigin, damOrigin)
	}
}

// Boundary case: when a text-only parent later becomes a linked bird, the
// text origin is cleared so the linked record stays the single source.
func TestLinkingParentClearsTextOrigin(t *testing.T) {
	s, _ := tempDB(t)
	loft, err := s.CreateLoft(LoftInput{Name: "Oeste"})
	if err != nil {
		t.Fatal(err)
	}
	sire, err := s.CreatePigeon(PigeonInput{
		LoftID: loft.ID, Ring: "POR 24 7777771", Sex: "M", OriginCountry: "POR",
	})
	if err != nil {
		t.Fatal(err)
	}
	child, err := s.CreatePigeon(PigeonInput{
		LoftID: loft.ID, Ring: "POR 24 7777772", SireOrigin: "Pai importado",
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SetPigeonParents(child.ID, sire.ID, ""); err != nil {
		t.Fatal(err)
	}
	got, err := s.GetPigeon(child.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.SireID != sire.ID || got.SireOrigin != "" {
		t.Fatalf("link = %q, text origin = %q", got.SireID, got.SireOrigin)
	}
	sireOrigin, _, err := s.ParentOrigins(got)
	if err != nil {
		t.Fatal(err)
	}
	if sireOrigin != "POR" {
		t.Fatalf("sire origin = %q, want POR", sireOrigin)
	}
}

// Invalid input: an unknown catalogue code is rejected with its dimension, and
// a text origin cannot be written beside a linked parent.
func TestPigeonPedigreeFieldsAreRejected(t *testing.T) {
	s, _ := tempDB(t)
	loft, err := s.CreateLoft(LoftInput{Name: "Centro"})
	if err != nil {
		t.Fatal(err)
	}
	parent, err := s.CreatePigeon(PigeonInput{LoftID: loft.ID, Ring: "POR 24 5555555"})
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name string
		in   PigeonInput
		key  string
	}{
		{
			name: "unknown phenotype code",
			in:   PigeonInput{LoftID: loft.ID, Ring: "POR 24 6000001", Eyes: "verde"},
			key:  KeyPhenotypeInvalid,
		},
		{
			name: "sire origin with a linked sire",
			in: PigeonInput{
				LoftID: loft.ID, Ring: "POR 24 6000002",
				SireID: parent.ID, SireOrigin: "POR",
			},
			key: KeySireOriginLinked,
		},
		{
			name: "dam origin with a linked dam",
			in: PigeonInput{
				LoftID: loft.ID, Ring: "POR 24 6000003",
				DamID: parent.ID, DamOrigin: "BEL",
			},
			key: KeyDamOriginLinked,
		},
	}
	for _, c := range cases {
		_, err := s.CreatePigeon(c.in)
		if key := errorKey(t, err); key != c.key {
			t.Fatalf("%s: key = %q, want %q", c.name, key, c.key)
		}
	}
}

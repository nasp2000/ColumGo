// SPDX-License-Identifier: MIT

package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nasp2000/columgo/internal/i18n"
	"github.com/nasp2000/columgo/internal/platform"
	"github.com/nasp2000/columgo/internal/store"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu"
)

func catalog() *i18n.Catalog { return i18n.New(i18n.DefaultLang) }

func seedDB(t *testing.T, path, name string) {
	t.Helper()
	s, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	now := store.Timestamp(time.Now())
	loft := `INSERT INTO loft (id, name, created_at, updated_at) VALUES ('l1', ?, ?, ?)`
	if _, err := s.DB().Exec(loft, name, now, now); err != nil {
		t.Fatal(err)
	}
	bird := `INSERT INTO pigeon (id, loft_id, ring, ring_number, name, sex, created_at, updated_at)
	         VALUES ('p1', 'l1', 'POR 24 1234567', '1234567', ?, 'M', ?, ?)`
	if _, err := s.DB().Exec(bird, name, now, now); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
}

func birdName(t *testing.T, path string) string {
	t.Helper()
	s, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	var name string
	if err := s.DB().QueryRow("SELECT name FROM pigeon WHERE id = 'p1'").Scan(&name); err != nil {
		t.Fatal(err)
	}
	return name
}

// Typical case: a backup restores the data over a different database and
// keeps a safety copy of the overwritten one.
func TestBackupRestoreRoundTrip(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "source.sqlite")
	seedDB(t, source, "Alcance")
	backup := filepath.Join(dir, "backup.sqlite")
	if err := backupCommand([]string{"--db", source, backup}, catalog()); err != nil {
		t.Fatal(err)
	}

	target := filepath.Join(dir, "target", "data.sqlite")
	seedDB(t, target, "Errado")
	if err := restoreCommand([]string{"--db", target, backup}, catalog()); err != nil {
		t.Fatal(err)
	}
	if got := birdName(t, target); got != "Alcance" {
		t.Fatalf("restored bird = %q, want Alcance", got)
	}
	if got := birdName(t, target+".before-restore"); got != "Errado" {
		t.Fatalf("safety copy bird = %q, want Errado", got)
	}
}

// Boundary case: an empty database can be backed up and restored into a path
// that does not exist yet; no safety copy is needed there.
func TestBackupRestoreEmptyDatabase(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "empty.sqlite")
	s, err := store.Open(source)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	backup := filepath.Join(dir, "empty-backup.sqlite")
	if err := backupCommand([]string{"--db", source, backup}, catalog()); err != nil {
		t.Fatal(err)
	}

	target := filepath.Join(dir, "new", "empty.sqlite")
	if err := restoreCommand([]string{"--db", target, backup}, catalog()); err != nil {
		t.Fatal(err)
	}
	r, err := store.Open(target)
	if err != nil {
		t.Fatalf("opening restored database: %v", err)
	}
	defer r.Close()
	var n int
	if err := r.DB().QueryRow("SELECT count(*) FROM pigeon").Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("pigeon rows = %d, want 0", n)
	}
	v, err := r.Version()
	if err != nil || v < 1 {
		t.Fatalf("schema version = %d, %v", v, err)
	}
	if _, err := os.Stat(target + ".before-restore"); !os.IsNotExist(err) {
		t.Fatalf("unexpected safety copy: %v", err)
	}
}

// Invalid case: a file that is not a ColumGo backup is rejected before the
// target is created, and a file cannot be restored over itself.
func TestRestoreRejectsInvalidFile(t *testing.T) {
	dir := t.TempDir()
	bad := filepath.Join(dir, "bad.sqlite")
	if err := os.WriteFile(bad, []byte("not a database"), 0o644); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(dir, "target.sqlite")
	if err := restoreCommand([]string{"--db", target, bad}, catalog()); err == nil {
		t.Fatal("a non-SQLite file must be rejected")
	}
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Fatalf("target must not be created: %v", err)
	}

	source := filepath.Join(dir, "source.sqlite")
	seedDB(t, source, "Alcance")
	if err := restoreCommand([]string{"--db", source, source}, catalog()); err == nil {
		t.Fatal("restoring over the same file must be rejected")
	}
	if got := birdName(t, source); got != "Alcance" {
		t.Fatalf("source changed = %q", got)
	}
}

// Typical case: a healthy database and a recent backup produce a clean
// report with the backup path.
func TestDoctorValidDatabaseWithBackup(t *testing.T) {
	dir := t.TempDir()
	db := filepath.Join(dir, "database", "data.sqlite")
	seedDB(t, db, "Alcance")
	backups := filepath.Join(dir, "backups")
	if err := os.MkdirAll(backups, 0o755); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(backups, "backup.sqlite")
	if err := os.WriteFile(file, []byte("backup"), 0o644); err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	if err := doctorCommand([]string{"--db", db}, catalog(), &out); err != nil {
		t.Fatal(err)
	}
	report := out.String()
	for _, want := range []string{"Integridade: ok", "backup.sqlite", "Último backup:"} {
		if !strings.Contains(report, want) {
			t.Fatalf("report missing %q:\n%s", want, report)
		}
	}
	if strings.Contains(report, "mais de 7 dias") {
		t.Fatalf("recent backup must not warn:\n%s", report)
	}
}

// Boundary case: a healthy database without a backup folder reports that no
// backup exists instead of failing.
func TestDoctorValidDatabaseWithoutBackup(t *testing.T) {
	dir := t.TempDir()
	db := filepath.Join(dir, "data.sqlite")
	seedDB(t, db, "Alcance")

	var out bytes.Buffer
	if err := doctorCommand([]string{"--db", db}, catalog(), &out); err != nil {
		t.Fatal(err)
	}
	report := out.String()
	if !strings.Contains(report, "Último backup: nenhum") {
		t.Fatalf("missing backup status:\n%s", report)
	}
	if !strings.Contains(report, db) {
		t.Fatalf("report does not show the database path:\n%s", report)
	}
}

// Invalid case: a file that is not a database is reported as a failed
// integrity check and returns an error.
func TestDoctorInvalidDatabase(t *testing.T) {
	dir := t.TempDir()
	db := filepath.Join(dir, "bad.sqlite")
	if err := os.WriteFile(db, []byte("not a database"), 0o644); err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	if err := doctorCommand([]string{"--db", db}, catalog(), &out); err == nil {
		t.Fatal("an invalid database must be reported as an error")
	}
	report := out.String()
	if !strings.Contains(report, "Integridade: falhou") {
		t.Fatalf("missing integrity failure:\n%s", report)
	}
}

// demoDataDir keeps generated documents inside a temporary folder instead of
// the user's data directory. Both platform variables are set so the helper
// works in the Linux test job and in a local Windows run.
func demoDataDir(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("XDG_DATA_HOME", dir)
	t.Setenv("LOCALAPPDATA", dir)
}

func demoPDFPath(t *testing.T) string {
	t.Helper()
	dir, err := platform.ExportsDir()
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Join(dir, "pedigree-demo.pdf")
}

// Typical case: the demo writes a small, single-page A4 PDF with an embedded
// font into exports/, readable by an independent PDF parser.
func TestPDFDemoGeneratesA4(t *testing.T) {
	demoDataDir(t)
	if err := pdfCommand([]string{"--demo"}, catalog()); err != nil {
		t.Fatal(err)
	}
	path := demoPDFPath(t)
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Size() == 0 || info.Size() >= 2<<20 {
		t.Fatalf("demo PDF size = %d bytes, want 1..2 MB", info.Size())
	}
	pdf, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	ctx, err := pdfcpu.Read(bytes.NewReader(pdf), nil)
	if err != nil {
		t.Fatalf("pdfcpu cannot read the demo PDF: %v", err)
	}
	if err := ctx.EnsurePageCount(); err != nil {
		t.Fatalf("page count: %v", err)
	}
	if ctx.PageCount != 1 {
		t.Fatalf("pdfcpu reports %d pages, want 1", ctx.PageCount)
	}
	dims, err := ctx.PageDims()
	if err != nil {
		t.Fatalf("page dimensions: %v", err)
	}
	if len(dims) != 1 {
		t.Fatalf("pages = %d, want 1", len(dims))
	}
	if dims[0].Width != 595 || dims[0].Height != 842 {
		t.Fatalf("page = %v, want 595 x 842 pt", dims[0])
	}
	if !bytes.Contains(pdf, []byte("/FontFile2")) {
		t.Fatal("demo PDF has no embedded TrueType font")
	}
}

// Boundary case: the demo ignores --out and --generations and produces the
// same bytes in a different data directory.
func TestPDFDemoDeterministic(t *testing.T) {
	demoDataDir(t)
	if err := pdfCommand([]string{"--demo"}, catalog()); err != nil {
		t.Fatal(err)
	}
	first, err := os.ReadFile(demoPDFPath(t))
	if err != nil {
		t.Fatal(err)
	}

	other := t.TempDir()
	t.Setenv("XDG_DATA_HOME", other)
	t.Setenv("LOCALAPPDATA", other)
	if err := pdfCommand([]string{"--demo", "--out=ignored.pdf", "--generations=6"}, catalog()); err != nil {
		t.Fatal(err)
	}
	second, err := os.ReadFile(demoPDFPath(t))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(first, second) {
		t.Fatal("demo PDF changed between runs")
	}
	if _, err := os.Stat(filepath.Join(other, "columgo", "exports", "ignored.pdf")); !os.IsNotExist(err) {
		t.Fatalf("--out must be ignored in demo mode: %v", err)
	}
}

// Invalid case: the generation range is still enforced in regular mode and
// no file is written; demo mode stays valid because it owns its settings.
func TestPDFGenerationRangeInRegularMode(t *testing.T) {
	demoDataDir(t)
	for _, n := range []string{"2", "7"} {
		out := filepath.Join(t.TempDir(), "rejected.pdf")
		if err := pdfCommand([]string{"--out", out, "--generations", n}, catalog()); err == nil {
			t.Fatalf("generations %s must be rejected", n)
		}
		if _, err := os.Stat(out); !os.IsNotExist(err) {
			t.Fatalf("rejected run wrote %s: %v", out, err)
		}
	}
	if err := pdfCommand([]string{"--demo", "--generations", "9"}, catalog()); err != nil {
		t.Fatalf("demo must ignore out-of-range generations: %v", err)
	}
}

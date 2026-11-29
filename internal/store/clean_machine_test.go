// SPDX-License-Identifier: MIT

package store

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"
)

// This file exercises a restore and a migration the way a fresh machine would:
// the source folder and the target folder are separate temporary trees, the
// target starts empty, and attachments travel as files beside the database.
// The comparison helpers write a small divergence report when CI asks for one.

func openTestDB(t *testing.T, path string) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+url.PathEscape(path))
	if err != nil {
		t.Fatalf("opening %s: %v", path, err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { db.Close() })
	return db
}

func closeDB(t *testing.T, db *sql.DB) {
	t.Helper()
	if err := db.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
}

func hashFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading %s: %v", path, err)
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func tableNames(t *testing.T, db *sql.DB) []string {
	t.Helper()
	rows, err := db.Query(
		`SELECT name FROM sqlite_master WHERE type='table' AND name NOT LIKE 'sqlite_%' ORDER BY name`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var names []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatal(err)
		}
		names = append(names, name)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return names
}

func tableDigest(t *testing.T, db *sql.DB, table string) string {
	t.Helper()
	quoted := `"` + strings.ReplaceAll(table, `"`, `""`) + `"`
	rows, err := db.Query("SELECT * FROM " + quoted + " ORDER BY rowid")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	columns, err := rows.Columns()
	if err != nil {
		t.Fatal(err)
	}
	hash := sha256.New()
	fmt.Fprintf(hash, "%v\n", columns)
	for rows.Next() {
		values := make([]any, len(columns))
		targets := make([]any, len(columns))
		for i := range values {
			targets[i] = &values[i]
		}
		if err := rows.Scan(targets...); err != nil {
			t.Fatal(err)
		}
		for i, value := range values {
			if raw, ok := value.([]byte); ok {
				values[i] = string(raw)
			}
		}
		fmt.Fprintf(hash, "%v\n", values)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return hex.EncodeToString(hash.Sum(nil))
}

func schemaVersion(t *testing.T, db *sql.DB) int {
	t.Helper()
	var version int
	if err := db.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		t.Fatal(err)
	}
	return version
}

// currentSchemaVersion reads the highest embedded migration number so the
// migration checks follow the code instead of a hardcoded schema version.
func currentSchemaVersion(t *testing.T) int {
	t.Helper()
	entries, err := migrations.ReadDir("migrations")
	if err != nil {
		t.Fatal(err)
	}
	latest := 0
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".sql") {
			continue
		}
		version, err := versionOf(entry.Name())
		if err != nil {
			t.Fatal(err)
		}
		if version > latest {
			latest = version
		}
	}
	if latest == 0 {
		t.Fatal("no embedded migrations found")
	}
	return latest
}

// compareDatabases checks the schema version, the table set and every row of
// every table. It returns the restored version, the table count and any
// divergence found between the two databases.
func compareDatabases(t *testing.T, sourcePath, targetPath string) (int, int, []string) {
	t.Helper()
	source := openTestDB(t, sourcePath)
	target := openTestDB(t, targetPath)
	var problems []string

	sourceVersion := schemaVersion(t, source)
	targetVersion := schemaVersion(t, target)
	if sourceVersion != targetVersion {
		problems = append(problems, fmt.Sprintf("versão: origem=%d destino=%d", sourceVersion, targetVersion))
	}

	var integrity string
	if err := target.QueryRow("PRAGMA integrity_check").Scan(&integrity); err != nil {
		t.Fatal(err)
	}
	if integrity != "ok" {
		problems = append(problems, "integridade: "+integrity)
	}

	sourceTables := tableNames(t, source)
	targetTables := tableNames(t, target)
	if strings.Join(sourceTables, ",") != strings.Join(targetTables, ",") {
		problems = append(problems, fmt.Sprintf("tabelas: origem=%v destino=%v", sourceTables, targetTables))
	}
	for _, table := range sourceTables {
		var sourceCount, targetCount int
		if err := source.QueryRow("SELECT count(*) FROM " + `"` + table + `"`).Scan(&sourceCount); err != nil {
			t.Fatal(err)
		}
		if err := target.QueryRow("SELECT count(*) FROM " + `"` + table + `"`).Scan(&targetCount); err != nil {
			t.Fatal(err)
		}
		if sourceCount != targetCount {
			problems = append(problems, fmt.Sprintf("%s: linhas origem=%d destino=%d", table, sourceCount, targetCount))
			continue
		}
		if tableDigest(t, source, table) != tableDigest(t, target, table) {
			problems = append(problems, table+": conteúdo divergente")
		}
	}
	return targetVersion, len(targetTables), problems
}

// compareAttachments checks every recorded file on disk in both folders, plus
// the set of files present under media, against the restored database rows.
func compareAttachments(t *testing.T, sourceRoot, targetRoot string, db *sql.DB) (int, []string) {
	t.Helper()
	rows, err := db.Query("SELECT path, size, sha256 FROM attachment ORDER BY path")
	if err != nil {
		t.Fatal(err)
	}
	var expected []string
	var problems []string
	for rows.Next() {
		var rel string
		var size int64
		var wantHash string
		if err := rows.Scan(&rel, &size, &wantHash); err != nil {
			t.Fatal(err)
		}
		expected = append(expected, filepath.FromSlash(rel))
		sourceFile := filepath.Join(sourceRoot, filepath.FromSlash(rel))
		targetFile := filepath.Join(targetRoot, filepath.FromSlash(rel))
		for _, file := range []string{sourceFile, targetFile} {
			info, err := os.Stat(file)
			if err != nil {
				problems = append(problems, "anexo ausente: "+file)
				continue
			}
			if info.Size() != size {
				problems = append(problems, fmt.Sprintf("anexo %s: tamanho=%d registo=%d", file, info.Size(), size))
			}
			if got := hashFile(t, file); got != wantHash {
				problems = append(problems, fmt.Sprintf("anexo %s: sha256=%s registo=%s", file, got, wantHash))
			}
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	rows.Close()

	mediaRoot := filepath.Join(targetRoot, "media")
	present := map[string]bool{}
	if err := filepath.WalkDir(mediaRoot, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(targetRoot, path)
		if err != nil {
			return err
		}
		present[rel] = true
		return nil
	}); err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	for _, rel := range expected {
		if !present[rel] {
			problems = append(problems, "anexo não instalado: "+rel)
		}
		delete(present, rel)
	}
	extra := make([]string, 0, len(present))
	for rel := range present {
		extra = append(extra, rel)
	}
	sort.Strings(extra)
	for _, rel := range extra {
		problems = append(problems, "anexo inesperado: "+rel)
	}
	return len(expected), problems
}

func copyTree(t *testing.T, source, target string) {
	t.Helper()
	if _, err := os.Stat(source); os.IsNotExist(err) {
		return
	}
	err := filepath.WalkDir(source, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(source, path)
		if err != nil {
			return err
		}
		dest := filepath.Join(target, rel)
		if entry.IsDir() {
			return os.MkdirAll(dest, 0o755)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(dest, data, 0o644)
	})
	if err != nil {
		t.Fatalf("copying %s to %s: %v", source, target, err)
	}
}

func appendReport(t *testing.T, fields ...string) {
	t.Helper()
	path := os.Getenv("CLEAN_MACHINE_REPORT")
	if path == "" {
		return
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := fmt.Fprintln(f, strings.Join(fields, " ")); err != nil {
		t.Fatal(err)
	}
}

// seedSource builds one loft with two files: a pigeon photo and a loft PDF.
func seedSource(t *testing.T, root string) (string, string) {
	t.Helper()
	dbPath := filepath.Join(root, "database", "columgo.sqlite")
	backup := filepath.Join(root, "backups", "backup.sqlite")
	if err := os.MkdirAll(filepath.Join(root, "database", "media"), 0o755); err != nil {
		t.Fatal(err)
	}
	s, err := Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	now := Timestamp(time.Now())
	mustExec(t, s, `INSERT INTO loft (id, name, owner, created_at, updated_at)
		VALUES ('l1', 'Pombal do Sol', 'Joana', ?, ?)`, now, now)
	mustExec(t, s, `INSERT INTO contact (id, name, entity, role)
		VALUES ('c1', 'Joana', 'loft', 'proprietária')`)
	mustExec(t, s, `INSERT INTO pigeon (id, loft_id, ring, ring_number, name, sex, created_at, updated_at)
		VALUES ('p1', 'l1', 'POR 26 1234567', '1234567', 'Alcance', 'M', ?, ?)`, now, now)
	mustExec(t, s, `INSERT INTO setting (key, value) VALUES ('language', 'pt')`)
	mustExec(t, s, `INSERT INTO document (id, kind, template_id, entity_id, path, sha256, created_at)
		VALUES ('d1', 'pedigree', 'pedigree-4', 'p1', 'exports/pedigree.pdf', 'abc', ?)`, now)

	png := append([]byte("\x89PNG\r\n\x1a\n"), []byte("foto do Alcance")...)
	photo, err := s.AddPigeonPhoto("p1", AddAttachmentInput{
		OriginalName: "alcance.png",
		MIME:         "image/png",
		Data:         png,
	})
	if err != nil {
		t.Fatal(err)
	}
	pdf := append([]byte("%PDF-1.7\n"), []byte("documento do pombal")...)
	loftFile, err := s.AddAttachment(AddAttachmentInput{
		EntityType:   AttachmentLoft,
		EntityID:     "l1",
		OriginalName: "contrato.pdf",
		MIME:         "application/pdf",
		Data:         pdf,
	})
	if err != nil {
		t.Fatal(err)
	}
	mustExec(t, s, `UPDATE pigeon SET photo_id = ? WHERE id = 'p1'`, photo.ID)
	mustExec(t, s, `UPDATE loft SET notes = ? WHERE id = 'l1'`, loftFile.ID)

	if err := s.Backup(backup); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	return dbPath, backup
}

// Typical case: a backup and its attachments restore into an empty folder with
// every row and every file byte-for-byte identical.
func TestCleanMachineRestoreWithAttachments(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "source")
	sourceDB, backup := seedSource(t, source)
	clean := filepath.Join(root, "clean-machine")
	targetDB := filepath.Join(clean, "database", "columgo.sqlite")

	if err := Restore(backup, targetDB); err != nil {
		t.Fatalf("Restore: %v", err)
	}
	if _, err := os.Stat(targetDB + ".before-restore"); !os.IsNotExist(err) {
		t.Fatalf("empty machine must not get a safety copy: %v", err)
	}
	copyTree(t, filepath.Join(source, "database", "media"), filepath.Join(clean, "database", "media"))

	version, tables, problems := compareDatabases(t, sourceDB, targetDB)
	count, fileProblems := compareAttachments(t,
		filepath.Join(source, "database"), filepath.Join(clean, "database"), openTestDB(t, sourceDB))
	problems = append(problems, fileProblems...)
	if version < 1 || count != 2 {
		t.Fatalf("version=%d attachments=%d, want >=1 and 2", version, count)
	}
	if len(problems) != 0 {
		t.Fatalf("divergências no restauro:\n%s", strings.Join(problems, "\n"))
	}
	restored, err := Open(targetDB)
	if err != nil {
		t.Fatalf("opening restored database: %v", err)
	}
	defer restored.Close()
	if err := restored.IntegrityCheck(); err != nil {
		t.Fatal(err)
	}
	appendReport(t, "restauro", fmt.Sprintf("versao=%d tabelas=%d anexos=%d divergencias=0", version, tables, count))
}

// Boundary case: an empty database restores into a folder that does not exist,
// with no attachments and no safety copy.
func TestCleanMachineRestoreEmpty(t *testing.T) {
	root := t.TempDir()
	sourceDB := filepath.Join(root, "source", "database", "empty.sqlite")
	backup := filepath.Join(root, "source", "backups", "empty.sqlite")
	s, err := Open(sourceDB)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Backup(backup); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}

	clean := filepath.Join(root, "clean-machine")
	targetDB := filepath.Join(clean, "database", "empty.sqlite")
	if err := Restore(backup, targetDB); err != nil {
		t.Fatalf("Restore: %v", err)
	}
	version, tables, problems := compareDatabases(t, sourceDB, targetDB)
	count, fileProblems := compareAttachments(t, filepath.Dir(sourceDB), filepath.Join(clean, "database"), openTestDB(t, sourceDB))
	problems = append(problems, fileProblems...)
	if version < 1 || tables == 0 || count != 0 {
		t.Fatalf("version=%d tables=%d attachments=%d", version, tables, count)
	}
	if len(problems) != 0 {
		t.Fatalf("divergências na base vazia:\n%s", strings.Join(problems, "\n"))
	}
	appendReport(t, "restauro-vazio", fmt.Sprintf("versao=%d tabelas=%d anexos=0 divergencias=0", version, tables))
}

// Invalid case: a changed attachment on the target must appear in the report
// instead of being silently accepted as a successful restore.
func TestCleanMachineDivergenceReportDetectsDamage(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "source")
	sourceDB, backup := seedSource(t, source)
	clean := filepath.Join(root, "clean-machine")
	targetDB := filepath.Join(clean, "database", "columgo.sqlite")
	if err := Restore(backup, targetDB); err != nil {
		t.Fatal(err)
	}
	copyTree(t, filepath.Join(source, "database", "media"), filepath.Join(clean, "database", "media"))

	var rel string
	if err := openTestDB(t, sourceDB).QueryRow(
		"SELECT path FROM attachment WHERE entity_type = 'pigeon' ORDER BY path LIMIT 1").Scan(&rel); err != nil {
		t.Fatal(err)
	}
	damaged := filepath.Join(clean, "database", filepath.FromSlash(rel))
	f, err := os.OpenFile(damaged, os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString("corrompido"); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}

	_, fileProblems := compareAttachments(t,
		filepath.Join(source, "database"), filepath.Join(clean, "database"), openTestDB(t, sourceDB))
	found := false
	for _, problem := range fileProblems {
		if strings.Contains(problem, "sha256") && strings.Contains(problem, "media") {
			found = true
		}
	}
	if !found {
		t.Fatalf("changed attachment not reported: %v", fileProblems)
	}
	appendReport(t, "relatorio", "anexo-alterado-detectado=1")
}

func createV1Database(t *testing.T, path string) *sql.DB {
	t.Helper()
	body, err := migrations.ReadFile("migrations/0001_init.sql")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", "file:"+url.PathEscape(path))
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(string(body)); err != nil {
		t.Fatalf("applying 0001: %v", err)
	}
	if _, err := db.Exec("PRAGMA user_version = 1"); err != nil {
		t.Fatal(err)
	}
	return db
}

func countTestRows(t *testing.T, db *sql.DB, table string) int {
	t.Helper()
	var n int
	if err := db.QueryRow("SELECT count(*) FROM " + `"` + table + `"`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func hasColumn(t *testing.T, db *sql.DB, table, column string) bool {
	t.Helper()
	rows, err := db.Query("PRAGMA table_info(" + `"` + table + `"` + ")")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var cid int
		var name, kind string
		var notNull, primaryKey int
		var defaultValue any
		if err := rows.Scan(&cid, &name, &kind, &notNull, &defaultValue, &primaryKey); err != nil {
			t.Fatal(err)
		}
		if name == column {
			return true
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return false
}

// Typical migration: a v1 database keeps its rows, gains the contact entity
// column and rejects a second bird with the same written ring.
func TestMigrationV1ToV2CleanMachine(t *testing.T) {
	path := filepath.Join(t.TempDir(), "database", "v1.sqlite")
	db := createV1Database(t, path)
	now := Timestamp(time.Now())
	mustExecDB(t, db, `INSERT INTO loft (id, name, created_at, updated_at) VALUES ('l1', 'Pombal', ?, ?)`, now, now)
	mustExecDB(t, db, `INSERT INTO contact (id, name, entity, role) VALUES ('c1', 'Joana', 'loft', 'dona')`)
	mustExecDB(t, db, `INSERT INTO pigeon (id, loft_id, ring, ring_number, name, created_at, updated_at)
		VALUES ('p1', 'l1', 'POR 26 1111111', '1111111', 'Alcance', ?, ?)`, now, now)
	closeDB(t, db)

	s, err := Open(path)
	if err != nil {
		t.Fatalf("migrating v1: %v", err)
	}
	defer s.Close()
	wantVersion := currentSchemaVersion(t)
	if got := schemaVersion(t, s.DB()); got != wantVersion {
		t.Fatalf("schema version = %d, want %d", got, wantVersion)
	}
	var name, ring, entity string
	if err := s.DB().QueryRow(`SELECT p.name, p.ring, c.name FROM pigeon p, contact c WHERE p.id = 'p1' AND c.id = 'c1'`).
		Scan(&name, &ring, &entity); err != nil {
		t.Fatal(err)
	}
	if name != "Alcance" || ring != "POR 26 1111111" || entity != "Joana" {
		t.Fatalf("lost v1 data: %q %q %q", name, ring, entity)
	}
	var entityID sql.NullString
	if err := s.DB().QueryRow("SELECT entity_id FROM contact WHERE id = 'c1'").Scan(&entityID); err != nil {
		t.Fatalf("0002 entity_id column missing: %v", err)
	}
	var indexes int
	if err := s.DB().QueryRow(
		`SELECT count(*) FROM sqlite_master WHERE type='index' AND name='pigeon_ring_unique'`).Scan(&indexes); err != nil {
		t.Fatal(err)
	}
	if indexes != 1 {
		t.Fatalf("unique ring index count = %d, want 1", indexes)
	}
	if _, err := s.DB().Exec(`INSERT INTO pigeon (id, loft_id, ring, ring_number, created_at, updated_at)
		VALUES ('p2', 'l1', 'POR 26 1111111', '2222222', ?, ?)`, now, now); err == nil {
		t.Fatal("duplicate ring must be rejected after 0002")
	}
	appendReport(t, "migracao", fmt.Sprintf("de=1 para=%d linhas-preservadas=3 indice-anilho=1 divergencias=0", wantVersion))
}

// Boundary case: an empty v1 database migrates to the current schema without
// inventing rows and still installs the new index.
func TestMigrationV1EmptyDatabase(t *testing.T) {
	path := filepath.Join(t.TempDir(), "database", "v1.sqlite")
	closeDB(t, createV1Database(t, path))
	s, err := Open(path)
	if err != nil {
		t.Fatalf("migrating empty v1: %v", err)
	}
	defer s.Close()
	wantVersion := currentSchemaVersion(t)
	if got := schemaVersion(t, s.DB()); got != wantVersion {
		t.Fatalf("schema version = %d, want %d", got, wantVersion)
	}
	if n := countTestRows(t, s.DB(), "pigeon"); n != 0 {
		t.Fatalf("pigeon rows = %d, want 0", n)
	}
	var indexes int
	if err := s.DB().QueryRow(
		`SELECT count(*) FROM sqlite_master WHERE type='index' AND name='pigeon_ring_unique'`).Scan(&indexes); err != nil {
		t.Fatal(err)
	}
	if indexes != 1 {
		t.Fatalf("unique ring index count = %d, want 1", indexes)
	}
	appendReport(t, "migracao-vazia", fmt.Sprintf("de=1 para=%d linhas=0 divergencias=0", wantVersion))
}

// Invalid case: a v1 database with duplicate written rings cannot reach v2;
// the failed transaction must leave the old version and its rows untouched.
func TestMigrationV1DuplicateRingRejected(t *testing.T) {
	path := filepath.Join(t.TempDir(), "database", "v1.sqlite")
	db := createV1Database(t, path)
	now := Timestamp(time.Now())
	mustExecDB(t, db, `INSERT INTO loft (id, name, created_at, updated_at) VALUES ('l1', 'Pombal', ?, ?)`, now, now)
	for _, id := range []string{"p1", "p2"} {
		mustExecDB(t, db, `INSERT INTO pigeon (id, loft_id, ring, ring_number, created_at, updated_at)
			VALUES (?, 'l1', 'POR 26 9999999', ?, ?, ?)`, id, id, now, now)
	}
	closeDB(t, db)

	if _, err := Open(path); err == nil || !strings.Contains(err.Error(), "0002_entities.sql") {
		t.Fatalf("migration error = %v, want failure in 0002", err)
	}
	raw := openTestDB(t, path)
	if got := schemaVersion(t, raw); got != 1 {
		t.Fatalf("version after failed migration = %d, want 1", got)
	}
	if n := countTestRows(t, raw, "pigeon"); n != 2 {
		t.Fatalf("pigeon rows after failed migration = %d, want 2", n)
	}
	if n := countTestRows(t, raw, "contact"); n != 0 {
		t.Fatalf("contact table lost or changed by rollback: %d rows", n)
	}
	if hasColumn(t, raw, "contact", "entity_id") {
		t.Fatal("0002 column survived a failed transaction")
	}
	var indexes int
	if err := raw.QueryRow(
		`SELECT count(*) FROM sqlite_master WHERE type='index' AND name='pigeon_ring_unique'`).Scan(&indexes); err != nil {
		t.Fatal(err)
	}
	if indexes != 0 {
		t.Fatalf("unique ring index survived rollback: %d", indexes)
	}
	appendReport(t, "migracao-invalida", "anilha-duplicada=rejeitada versao=1 divergencias=0")
}

func mustExecDB(t *testing.T, db *sql.DB, query string, args ...any) {
	t.Helper()
	if _, err := db.Exec(query, args...); err != nil {
		t.Fatalf("exec %q: %v", query, err)
	}
}

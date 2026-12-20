// SPDX-License-Identifier: MIT

package service

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/nasp2000/columgo/internal/store"
)

const (
	backupDBEntry    = "database/columgo.sqlite"
	backupMediaEntry = "media/"
)

// BackupBundle writes one portable zip holding a consistent copy of the
// database and every stored photograph. The database is copied by SQLite, so
// the result is valid even while the application is running.
func BackupBundle(dbPath, target string) error {
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	tmpDir, err := os.MkdirTemp("", "columgo-backup-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmpDir)
	tmpDB := filepath.Join(tmpDir, "columgo.sqlite")
	s, err := store.Open(dbPath)
	if err != nil {
		return err
	}
	if err := s.Backup(tmpDB); err != nil {
		_ = s.Close()
		return err
	}
	if err := s.Close(); err != nil {
		return err
	}

	tmpFile, err := os.CreateTemp(filepath.Dir(target), ".columgo-backup-*.zip")
	if err != nil {
		return err
	}
	tmpName := tmpFile.Name()
	defer os.Remove(tmpName)
	zw := zip.NewWriter(tmpFile)
	if err := addZipFile(zw, backupDBEntry, tmpDB); err != nil {
		return err
	}
	if err := addZipDir(zw, backupMediaEntry, mediaDir(dbPath)); err != nil {
		return err
	}
	if err := zw.Close(); err != nil {
		return err
	}
	if err := tmpFile.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, target); err != nil {
		// Windows refuses to replace an existing file; the new archive is
		// already complete, so removing the old one cannot lose valid data.
		if removeErr := os.Remove(target); removeErr != nil && !os.IsNotExist(removeErr) {
			return err
		}
		return os.Rename(tmpName, target)
	}
	return nil
}

// BackupBeforeClear writes a timestamped safety copy into backups/ before a
// destructive clear, returning the archive path. Names never collide, so two
// clears in the same second keep both copies.
func BackupBeforeClear(dbPath string) (string, error) {
	dir := filepath.Join(dataRoot(dbPath), "backups")
	base := "before-clear-" + time.Now().UTC().Format("20060102-150405")
	target := filepath.Join(dir, base+".zip")
	for i := 1; ; i++ {
		if _, err := os.Stat(target); os.IsNotExist(err) {
			break
		} else if err != nil {
			return "", err
		}
		target = filepath.Join(dir, fmt.Sprintf("%s-%d.zip", base, i))
	}
	if err := BackupBundle(dbPath, target); err != nil {
		return "", err
	}
	return target, nil
}

// RestoreBundle replaces the database and merges the stored photographs from
// a bundle. The current data is written to backups/ first, and the archive
// database is validated before anything is replaced.
func RestoreBundle(archive, dbPath string) error {
	r, err := zip.OpenReader(archive)
	if err != nil {
		return err
	}
	defer r.Close()

	var dbFile *zip.File
	for _, f := range r.File {
		if f.Name == backupDBEntry && !f.FileInfo().IsDir() {
			dbFile = f
			break
		}
	}
	if dbFile == nil {
		return errors.New("backup: database entry missing")
	}

	tmpDir, err := os.MkdirTemp("", "columgo-restore-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmpDir)
	tmpDB := filepath.Join(tmpDir, "columgo.sqlite")
	if err := extractZipFile(dbFile, tmpDB); err != nil {
		return err
	}
	if err := store.Check(tmpDB); err != nil {
		return err
	}
	tmpMedia := filepath.Join(tmpDir, "media")
	for _, f := range r.File {
		if f.FileInfo().IsDir() || !strings.HasPrefix(f.Name, backupMediaEntry) {
			continue
		}
		name := path.Base(strings.TrimPrefix(f.Name, backupMediaEntry))
		if name == "." || name == "" {
			continue
		}
		if err := os.MkdirAll(tmpMedia, 0o755); err != nil {
			return err
		}
		if err := extractZipFile(f, filepath.Join(tmpMedia, name)); err != nil {
			return err
		}
	}

	safety := filepath.Join(dataRoot(dbPath), "backups",
		"restore-"+time.Now().UTC().Format("20060102-150405")+".zip")
	if err := BackupBundle(dbPath, safety); err != nil {
		return fmt.Errorf("backup: safety copy before restore: %w", err)
	}
	if err := store.Restore(tmpDB, dbPath); err != nil {
		return err
	}
	return copyTree(tmpMedia, mediaDir(dbPath))
}

// dataRoot finds the folder that holds database/, media/ and backups/. The
// database normally lives in a database/ subfolder; a bare file stays in its
// own folder.
func dataRoot(dbPath string) string {
	dir := filepath.Dir(dbPath)
	if filepath.Base(dir) == "database" {
		return filepath.Dir(dir)
	}
	return dir
}

// mediaDir follows the store rule: attachments are stored beside the database
// under media/.
func mediaDir(dbPath string) string {
	return filepath.Join(filepath.Dir(dbPath), "media")
}

func addZipFile(zw *zip.Writer, name, source string) error {
	f, err := os.Open(source)
	if err != nil {
		return err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return err
	}
	header := &zip.FileHeader{Name: name, Method: zip.Deflate, Modified: info.ModTime()}
	w, err := zw.CreateHeader(header)
	if err != nil {
		return err
	}
	_, err = io.Copy(w, f)
	return err
}

func addZipDir(zw *zip.Writer, prefix, dir string) error {
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := prefix + entry.Name()
		if err := addZipFile(zw, name, filepath.Join(dir, entry.Name())); err != nil {
			return err
		}
	}
	return nil
}

func extractZipFile(f *zip.File, target string) error {
	src, err := f.Open()
	if err != nil {
		return err
	}
	defer src.Close()
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	out, err := os.Create(target)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, src); err != nil {
		_ = out.Close()
		return err
	}
	return out.Close()
}

func copyTree(source, target string) error {
	if _, err := os.Stat(source); os.IsNotExist(err) {
		return nil
	}
	if err := os.MkdirAll(target, 0o755); err != nil {
		return err
	}
	entries, err := os.ReadDir(source)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		in, err := os.Open(filepath.Join(source, entry.Name()))
		if err != nil {
			return err
		}
		out, err := os.Create(filepath.Join(target, entry.Name()))
		if err != nil {
			_ = in.Close()
			return err
		}
		if _, err := io.Copy(out, in); err != nil {
			_ = out.Close()
			_ = in.Close()
			return err
		}
		if err := out.Close(); err != nil {
			_ = in.Close()
			return err
		}
		if err := in.Close(); err != nil {
			return err
		}
	}
	return nil
}

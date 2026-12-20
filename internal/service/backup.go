// SPDX-License-Identifier: MIT

package service

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/nasp2000/columgo/internal/store"
)

const (
	backupDBEntry      = "database/columgo.sqlite"
	backupMediaEntry   = "media/"
	maxRestoreEntries  = 10000
	maxRestoreDBSize   = int64(512 << 20)
	maxRestoreMedia    = int64(store.MaxAttachmentBytes)
	maxRestoreMediaSum = int64(4 << 30)
)

// BackupBundle writes one portable zip holding a consistent copy of the
// database and every stored photograph. The database is copied by SQLite, so
// the result is valid even while the application is running.
func BackupBundle(dbPath, target string) error {
	if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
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
	var mediaFiles []*zip.File
	mediaNames := make(map[string]bool)
	mediaTotal := uint64(0)
	if len(r.File) > maxRestoreEntries {
		return fmt.Errorf("backup: too many entries (%d)", len(r.File))
	}
	for _, f := range r.File {
		if f.FileInfo().IsDir() {
			if f.Name == "database/" || f.Name == "media/" {
				continue
			}
			return fmt.Errorf("backup: unexpected directory %q", f.Name)
		}
		switch {
		case f.Name == backupDBEntry:
			if dbFile != nil {
				return errors.New("backup: duplicate database entry")
			}
			if f.UncompressedSize64 > uint64(maxRestoreDBSize) {
				return errors.New("backup: database entry too large")
			}
			dbFile = f
		case strings.HasPrefix(f.Name, backupMediaEntry):
			name := strings.TrimPrefix(f.Name, backupMediaEntry)
			if name == "" || strings.ContainsAny(name, `/\`) || name == "." || name == ".." {
				return fmt.Errorf("backup: invalid media entry %q", f.Name)
			}
			if mediaNames[name] {
				return fmt.Errorf("backup: duplicate media entry %q", name)
			}
			if f.UncompressedSize64 > uint64(maxRestoreMedia) ||
				mediaTotal > uint64(maxRestoreMediaSum)-f.UncompressedSize64 {
				return fmt.Errorf("backup: media entry too large: %s", name)
			}
			mediaNames[name] = true
			mediaTotal += f.UncompressedSize64
			mediaFiles = append(mediaFiles, f)
		default:
			return fmt.Errorf("backup: unexpected entry %q", f.Name)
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
	if err := extractZipFile(dbFile, tmpDB, maxRestoreDBSize); err != nil {
		return err
	}
	if err := store.Check(tmpDB); err != nil {
		return err
	}
	tmpMedia := filepath.Join(tmpDir, "media")
	if len(mediaFiles) > 0 {
		if err := os.MkdirAll(tmpMedia, 0o700); err != nil {
			return err
		}
	}
	for _, f := range mediaFiles {
		name := strings.TrimPrefix(f.Name, backupMediaEntry)
		if err := extractZipFile(f, filepath.Join(tmpMedia, name), maxRestoreMedia); err != nil {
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

func extractZipFile(f *zip.File, target string, max int64) error {
	src, err := f.Open()
	if err != nil {
		return err
	}
	defer src.Close()
	if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
		return err
	}
	out, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	n, err := io.Copy(out, io.LimitReader(src, max+1))
	if err == nil && n > max {
		err = fmt.Errorf("backup: entry too large: %s", f.Name)
	}
	if closeErr := out.Close(); err == nil {
		err = closeErr
	}
	return err
}

func copyTree(source, target string) error {
	if _, err := os.Stat(source); os.IsNotExist(err) {
		return nil
	}
	if err := os.MkdirAll(target, 0o700); err != nil {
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
		info, err := entry.Info()
		if err != nil {
			_ = in.Close()
			return err
		}
		if info.Size() > maxRestoreMedia {
			_ = in.Close()
			return fmt.Errorf("backup: entry too large: %s", entry.Name())
		}
		out, err := os.OpenFile(filepath.Join(target, entry.Name()),
			os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
		if err != nil {
			_ = in.Close()
			return err
		}
		if _, err := io.Copy(out, io.LimitReader(in, maxRestoreMedia+1)); err != nil {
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

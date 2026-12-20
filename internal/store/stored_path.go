// SPDX-License-Identifier: MIT

package store

import (
	"errors"
	"path"
	"path/filepath"
	"strings"
)

var errStoredPath = errors.New("store: stored path escapes the data folder")

// cleanStoredPath normalises a relative path read from attachment or document
// rows. Absolute paths, drive names, NUL bytes and parent components are
// rejected so a damaged or tampered database can never reach outside the data
// folder.
func cleanStoredPath(rel string) (string, error) {
	rel = strings.TrimSpace(rel)
	if rel == "" || strings.ContainsRune(rel, 0) {
		return "", errStoredPath
	}
	if strings.ContainsRune(rel, '\\') {
		return "", errStoredPath
	}
	if strings.ContainsRune(rel, ':') {
		return "", errStoredPath
	}
	if strings.HasPrefix(rel, "/") || path.IsAbs(rel) || filepath.IsAbs(filepath.FromSlash(rel)) {
		return "", errStoredPath
	}
	if filepath.VolumeName(filepath.FromSlash(rel)) != "" {
		return "", errStoredPath
	}
	clean := path.Clean(rel)
	if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") {
		return "", errStoredPath
	}
	return clean, nil
}

func storedPath(root, rel string) (string, error) {
	clean, err := cleanStoredPath(rel)
	if err != nil {
		return "", err
	}
	target := filepath.Join(root, filepath.FromSlash(clean))
	reach, err := filepath.Rel(root, target)
	if err != nil || reach == "." || reach == ".." ||
		strings.HasPrefix(reach, ".."+string(filepath.Separator)) || filepath.IsAbs(reach) {
		return "", errStoredPath
	}
	return target, nil
}

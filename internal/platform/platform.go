// SPDX-License-Identifier: MIT

// Package platform contains the few operating system touches the application
// needs: where the data lives and how a document is opened or printed.
package platform

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

// DataFolder is the folder beside the executable that holds the database,
// media, exports and preferences.
const DataFolder = "ColumGoData"

// DataDir returns the folder beside the executable that holds the database,
// media, exports and preferences. The folder is always beside the executable,
// so nothing is written to the user's OS app-data directories.
func DataDir() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("platform: locating the executable: %w", err)
	}
	return dataDir(exe)
}

// dataDir is the testable core of DataDir.
func dataDir(exe string) (string, error) {
	if exe == "" {
		return "", fmt.Errorf("platform: locating the executable: empty path")
	}
	abs, err := filepath.Abs(exe)
	if err != nil {
		return "", fmt.Errorf("platform: locating the executable: %w", err)
	}
	return filepath.Join(filepath.Dir(abs), DataFolder), nil
}

// RedirectUserDirs points the GUI toolkit's preference and cache folders into
// dataDir before the toolkit initialises. Fyne derives those locations from
// these environment variables, so settings stay beside the executable instead
// of the user's config or app-data directories.
func RedirectUserDirs(dataDir string) error {
	if dataDir == "" {
		return fmt.Errorf("platform: redirecting user dirs: empty data directory")
	}
	for key, value := range userDirsEnv(dataDir, runtime.GOOS) {
		if err := os.Setenv(key, value); err != nil {
			return fmt.Errorf("platform: setting %s: %w", key, err)
		}
	}
	dirs := []string{filepath.Join(dataDir, "cache")}
	if runtime.GOOS != "windows" {
		dirs = append(dirs, filepath.Join(dataDir, "config"))
	}
	for _, dir := range dirs {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return fmt.Errorf("platform: preparing %s: %w", dir, err)
		}
	}
	return nil
}

func userDirsEnv(dataDir, goos string) map[string]string {
	if goos == "windows" {
		return map[string]string{
			"USERPROFILE":  dataDir,
			"LOCALAPPDATA": filepath.Join(dataDir, "cache"),
		}
	}
	return map[string]string{
		"XDG_CONFIG_HOME": filepath.Join(dataDir, "config"),
		"XDG_CACHE_HOME":  filepath.Join(dataDir, "cache"),
	}
}

// ExportsDir is the folder where generated documents are written.
func ExportsDir() (string, error) {
	dir, err := DataDir()
	if err != nil {
		return "", err
	}
	out := filepath.Join(dir, "exports")
	if err := os.MkdirAll(out, 0o700); err != nil {
		return "", fmt.Errorf("platform: creating %s: %w", out, err)
	}
	return out, nil
}

// Open shows a file with the system default application.
func Open(path string) error {
	switch runtime.GOOS {
	case "windows":
		return exec.Command("cmd", "/c", "start", "", path).Start()
	case "darwin":
		return exec.Command("open", path).Start()
	default:
		return exec.Command("xdg-open", path).Start()
	}
}

// Print sends a document to the default printer.
//
// On Linux it uses CUPS (lp) with A4; on Windows it asks the shell to use the
// print verb of the associated PDF reader. When the system cannot print, the
// caller still has the file and can open it.
func Print(path string) error {
	switch runtime.GOOS {
	case "windows":
		return exec.Command("cmd", "/c", "start", "", "/p", path).Run()
	default:
		if _, err := exec.LookPath("lp"); err != nil {
			return fmt.Errorf("platform: no printer command (lp) available")
		}
		return exec.Command("lp", "-o", "media=A4", "-o", "fit-to-page", path).Run()
	}
}

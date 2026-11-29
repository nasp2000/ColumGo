// SPDX-License-Identifier: MIT

// Command columgo-cli runs ColumGo without a window: it prints information,
// generates documents and manages local backups.
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/nasp2000/columgo/assets"
	"github.com/nasp2000/columgo/internal/demo"
	"github.com/nasp2000/columgo/internal/doc"
	"github.com/nasp2000/columgo/internal/i18n"
	"github.com/nasp2000/columgo/internal/platform"
	"github.com/nasp2000/columgo/internal/store"
)

// Version is replaced by the build with -ldflags.
var Version = "0.1.0-dev"

func main() {
	cat := i18n.New(i18n.DefaultLang)
	if len(os.Args) < 2 {
		usage(cat)
		os.Exit(2)
	}
	switch os.Args[1] {
	case "version", "--version", "-v":
		fmt.Printf("ColumGo %s (%s/%s)\n", Version, runtime.GOOS, runtime.GOARCH)
	case "info":
		fmt.Printf("ColumGo %s\n", Version)
		fmt.Printf("go      %s\n", runtime.Version())
		fmt.Printf("os/arch %s/%s\n", runtime.GOOS, runtime.GOARCH)
	case "pdf":
		if err := pdfCommand(os.Args[2:], cat); err != nil {
			fail(cat, err)
		}
	case "backup":
		if err := backupCommand(os.Args[2:], cat); err != nil {
			fail(cat, err)
		}
	case "restore":
		if err := restoreCommand(os.Args[2:], cat); err != nil {
			fail(cat, err)
		}
	case "help", "-h", "--help":
		usage(cat)
	default:
		fmt.Fprintln(os.Stderr, cat.Tf("cli.unknown", os.Args[1]))
		usage(cat)
		os.Exit(2)
	}
}

func fail(cat *i18n.Catalog, err error) {
	fmt.Fprintln(os.Stderr, cat.Tf("cli.error", err))
	os.Exit(1)
}

func usage(cat *i18n.Catalog) {
	fmt.Fprint(os.Stderr, cat.T("cli.usage"))
}

// resolveDBPath uses the explicit --db value or the system data directory.
func resolveDBPath(value string) (string, error) {
	if value != "" {
		return value, nil
	}
	dir, err := platform.DataDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "database", "columgo.sqlite"), nil
}

func pdfCommand(args []string, cat *i18n.Catalog) error {
	fs := flag.NewFlagSet("pdf", flag.ContinueOnError)
	out := fs.String("out", "pedigree.pdf", cat.T("cli.flag.out"))
	generations := fs.Int("generations", 4, cat.T("cli.flag.generations"))
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *generations < 3 || *generations > 6 {
		return errors.New(cat.T("cli.generations"))
	}

	raw, err := assets.Template("pedigree-4.json")
	if err != nil {
		return err
	}
	style, err := doc.LoadStyle(raw)
	if err != nil {
		return err
	}
	style.Generations = *generations

	d := doc.Pedigree(doc.PedigreeInput{
		Title:        "PEDIGREE",
		Loft:         demo.Contacts()[0],
		Contacts:     demo.Contacts(),
		Tree:         demo.Tree(),
		Style:        style,
		Generated:    time.Now(),
		COI:          0.0625,
		Completeness: 0.75,
	})
	pdf, err := doc.RenderPDF(d)
	if err != nil {
		return err
	}
	if dir := filepath.Dir(*out); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	if err := os.WriteFile(*out, pdf, 0o644); err != nil {
		return err
	}
	fmt.Print(cat.Tf("cli.pdf.written", *out, len(pdf)))
	return nil
}

// backupCommand writes a consistent copy of the database to the given path.
func backupCommand(args []string, cat *i18n.Catalog) error {
	fs := flag.NewFlagSet("backup", flag.ContinueOnError)
	dbFlag := fs.String("db", "", cat.T("cli.flag.db"))
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		return errors.New(cat.Tf("cli.args", "backup", "destino"))
	}
	dbPath, err := resolveDBPath(*dbFlag)
	if err != nil {
		return err
	}
	if _, err := os.Stat(dbPath); err != nil {
		if os.IsNotExist(err) {
			return errors.New(cat.Tf("cli.db.missing", dbPath))
		}
		return err
	}
	s, err := store.Open(dbPath)
	if err != nil {
		return err
	}
	defer s.Close()

	dest := fs.Arg(0)
	if err := s.Backup(dest); err != nil {
		return err
	}
	info, err := os.Stat(dest)
	if err != nil {
		return err
	}
	fmt.Print(cat.Tf("cli.backup.written", dest, info.Size()))
	return nil
}

// restoreCommand validates a backup file and replaces the database with it.
func restoreCommand(args []string, cat *i18n.Catalog) error {
	fs := flag.NewFlagSet("restore", flag.ContinueOnError)
	dbFlag := fs.String("db", "", cat.T("cli.flag.db"))
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		return errors.New(cat.Tf("cli.args", "restore", "ficheiro"))
	}
	dbPath, err := resolveDBPath(*dbFlag)
	if err != nil {
		return err
	}
	source := fs.Arg(0)
	if err := store.Restore(source, dbPath); err != nil {
		return err
	}
	fmt.Print(cat.Tf("cli.restore.done", dbPath, source))
	return nil
}

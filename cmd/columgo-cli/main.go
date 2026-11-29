// SPDX-License-Identifier: MIT

// Command columgo-cli runs ColumGo without a window: it prints information,
// generates documents and manages local backups.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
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
	case "doctor":
		if err := doctorCommand(os.Args[2:], cat, os.Stdout); err != nil {
			fail(cat, err)
		}
	case "pombos":
		if err := pombosCommand(os.Args[2:], cat, os.Stdout); err != nil {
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

// demoGenerated is fixed so the example document is byte-for-byte stable.
var demoGenerated = time.Date(2026, 11, 28, 0, 0, 0, 0, time.UTC)

func pdfCommand(args []string, cat *i18n.Catalog) error {
	fs := flag.NewFlagSet("pdf", flag.ContinueOnError)
	out := fs.String("out", "pedigree.pdf", cat.T("cli.flag.out"))
	generations := fs.Int("generations", 4, cat.T("cli.flag.generations"))
	demoMode := fs.Bool("demo", false, cat.T("cli.flag.demo"))
	if err := fs.Parse(args); err != nil {
		return err
	}

	target := *out
	generated := time.Now()
	levels := *generations
	message := "cli.pdf.written"
	if *demoMode {
		dir, err := platform.ExportsDir()
		if err != nil {
			return err
		}
		target = filepath.Join(dir, "pedigree-demo.pdf")
		generated = demoGenerated
		levels = 4
		message = "cli.pdf.demo.written"
	} else if levels < 3 || levels > 6 {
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
	style.Generations = levels

	d := doc.Pedigree(doc.PedigreeInput{
		Title:        strings.ToUpper(cat.T("pedigree.title")),
		Loft:         demo.Contacts()[0],
		Contacts:     demo.Contacts(),
		Tree:         demo.Tree(),
		Style:        style,
		Generated:    generated,
		COI:          0.0625,
		Completeness: 0.75,
	})
	pdf, err := doc.RenderPDF(d)
	if err != nil {
		return err
	}
	if dir := filepath.Dir(target); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	if err := os.WriteFile(target, pdf, 0o644); err != nil {
		return err
	}
	fmt.Print(cat.Tf(message, target, len(pdf)))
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

// backupDir returns the backups folder beside the database. A database kept
// in the standard "database" child folder uses its sibling "backups" folder.
func backupDir(dbPath string) string {
	dir := filepath.Dir(dbPath)
	if filepath.Base(dir) == "database" {
		return filepath.Join(filepath.Dir(dir), "backups")
	}
	return filepath.Join(dir, "backups")
}

// lastBackup finds the most recent regular file in a backup folder. A missing
// folder is reported as "no backup", not as an error.
func lastBackup(dir string) (path string, modified time.Time, size int64, err error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return "", time.Time{}, 0, nil
		}
		return "", time.Time{}, 0, err
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			return "", time.Time{}, 0, err
		}
		if path == "" || info.ModTime().After(modified) {
			path = filepath.Join(dir, entry.Name())
			modified = info.ModTime()
			size = info.Size()
		}
	}
	return path, modified, size, nil
}

// doctorCommand reports version, paths, database integrity and the last
// backup without modifying the database.
func doctorCommand(args []string, cat *i18n.Catalog, out io.Writer) error {
	fs := flag.NewFlagSet("doctor", flag.ContinueOnError)
	dbFlag := fs.String("db", "", cat.T("cli.flag.db"))
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return errors.New(cat.T("cli.args.doctor"))
	}
	dbPath, err := resolveDBPath(*dbFlag)
	if err != nil {
		return err
	}
	dataDir, err := platform.DataDir()
	if err != nil {
		return err
	}

	fmt.Fprint(out, cat.Tf("cli.doctor.version", Version))
	fmt.Fprint(out, cat.Tf("cli.doctor.data", dataDir))
	fmt.Fprint(out, cat.Tf("cli.doctor.db", dbPath))

	if err := store.Check(dbPath); err != nil {
		fmt.Fprint(out, cat.Tf("cli.doctor.integrity.bad", err))
		return err
	}
	fmt.Fprint(out, cat.T("cli.doctor.integrity.ok"))

	path, modified, size, err := lastBackup(backupDir(dbPath))
	if err != nil {
		return err
	}
	if path == "" {
		fmt.Fprint(out, cat.T("cli.doctor.backup.none"))
		return nil
	}
	fmt.Fprint(out, cat.Tf("cli.doctor.backup.at", path, modified.Format("2006-01-02 15:04"), size))
	if time.Since(modified) > 7*24*time.Hour {
		fmt.Fprint(out, cat.T("cli.doctor.backup.old"))
	}
	return nil
}

// existingDB resolves --db and refuses to create a database for commands
// that expect an existing one.
func existingDB(value string, cat *i18n.Catalog) (string, error) {
	dbPath, err := resolveDBPath(value)
	if err != nil {
		return "", err
	}
	if _, err := os.Stat(dbPath); err != nil {
		if os.IsNotExist(err) {
			return "", errors.New(cat.Tf("cli.db.missing", dbPath))
		}
		return "", err
	}
	return dbPath, nil
}

// pombosCommand dispatches the pigeon subcommands.
func pombosCommand(args []string, cat *i18n.Catalog, out io.Writer) error {
	if len(args) == 0 {
		return errors.New(cat.T("cli.args.pombos"))
	}
	switch args[0] {
	case "list":
		return pombosListCommand(args[1:], cat, out)
	case "add":
		return pombosAddCommand(args[1:], cat, out)
	case "edit":
		return pombosEditCommand(args[1:], cat, out)
	case "archive":
		return pombosArchiveCommand(args[1:], cat, out)
	default:
		return errors.New(cat.Tf("cli.pombos.subcommand", args[0]))
	}
}

// pombosListCommand lists pigeons with the same filters as the interface.
// Query matches ring, ring number, name and code; pombal accepts an id or a name.
// Without --estado the list is the active collection: archived birds are only
// shown when their status is asked for explicitly.
func pombosListCommand(args []string, cat *i18n.Catalog, out io.Writer) error {
	fs := flag.NewFlagSet("pombos list", flag.ContinueOnError)
	dbFlag := fs.String("db", "", cat.T("cli.flag.db"))
	queryFlag := fs.String("query", "", cat.T("cli.flag.query"))
	loftFlag := fs.String("pombal", "", cat.T("cli.flag.pombal"))
	sexFlag := fs.String("sexo", "", cat.T("cli.flag.sexo"))
	statusFlag := fs.String("estado", "", cat.T("cli.flag.estado"))
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return errors.New(cat.T("cli.args.pombos"))
	}
	dbPath, err := existingDB(*dbFlag, cat)
	if err != nil {
		return err
	}

	filter := store.PigeonFilter{
		Query:  *queryFlag,
		Status: strings.ToLower(strings.TrimSpace(*statusFlag)),
	}
	if sex := strings.ToUpper(strings.TrimSpace(*sexFlag)); sex != "" {
		if sex != "M" && sex != "F" && sex != "?" {
			return errors.New(cat.Tf(store.KeySexInvalid, *sexFlag))
		}
		filter.Sex = sex
	}
	s, err := store.Open(dbPath)
	if err != nil {
		return err
	}
	defer s.Close()
	if value := strings.TrimSpace(*loftFlag); value != "" {
		id, found, err := s.ResolveLoft(value)
		if err != nil {
			return err
		}
		if !found {
			return errors.New(cat.Tf("cli.pombal.missing", value))
		}
		filter.LoftID = id
	}
	birds, err := s.ListPigeons(filter)
	if err != nil {
		return err
	}
	if filter.Status == "" {
		active := 0
		for _, p := range birds {
			if p.Status == "arquivado" {
				continue
			}
			birds[active] = p
			active++
		}
		birds = birds[:active]
	}
	fmt.Fprint(out, cat.T("cli.pombos.header"))
	for _, p := range birds {
		loft, err := s.GetLoft(p.LoftID)
		if err != nil {
			return err
		}
		fmt.Fprintf(out, cat.T("cli.pombos.row"), p.Ring, p.Name, p.Sex, loft.Name, p.Status)
	}
	fmt.Fprintf(out, cat.T("cli.pombos.count"), len(birds))
	return nil
}

// storeError renders a store rejection with the chosen catalogue. Validation
// keys are data in the store, never translated messages written in the CLI.
func storeError(cat *i18n.Catalog, err error) error {
	var rejection *store.Error
	if !errors.As(err, &rejection) {
		return err
	}
	msg := cat.T(rejection.Key)
	if rejection.Value != "" && strings.Contains(msg, "%s") {
		return errors.New(fmt.Sprintf(msg, rejection.Value))
	}
	return errors.New(msg)
}

// pombosAddCommand registers one pigeon after checking every field. Nothing
// is printed until the store has accepted the write.
func pombosAddCommand(args []string, cat *i18n.Catalog, out io.Writer) error {
	fs := flag.NewFlagSet("pombos add", flag.ContinueOnError)
	dbFlag := fs.String("db", "", cat.T("cli.flag.db"))
	ringFlag := fs.String("anilha", "", cat.T("cli.flag.anilha"))
	nameFlag := fs.String("nome", "", cat.T("cli.flag.nome"))
	loftFlag := fs.String("pombal", "", cat.T("cli.flag.pombal"))
	sexFlag := fs.String("sexo", "", cat.T("cli.flag.sexo"))
	birthFlag := fs.String("nascimento", "", cat.T("cli.flag.nascimento"))
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return errors.New(cat.T("cli.args.pombos.add"))
	}
	dbPath, err := existingDB(*dbFlag, cat)
	if err != nil {
		return err
	}

	if strings.TrimSpace(*ringFlag) == "" {
		return errors.New(cat.T(store.KeyRingRequired))
	}
	sex := strings.ToUpper(strings.TrimSpace(*sexFlag))
	if sex == "" {
		sex = "?"
	}
	if sex != "M" && sex != "F" && sex != "?" {
		return errors.New(cat.Tf(store.KeySexInvalid, *sexFlag))
	}
	birth := strings.TrimSpace(*birthFlag)
	precision := ""
	if birth != "" {
		if _, err := time.Parse("2006-01-02", birth); err != nil {
			return errors.New(cat.Tf("cli.pigeon.birth.invalid", birth))
		}
		precision = "dia"
	}
	loftValue := strings.TrimSpace(*loftFlag)
	if loftValue == "" {
		return errors.New(cat.T("cli.pombal.required"))
	}

	s, err := store.Open(dbPath)
	if err != nil {
		return err
	}
	defer s.Close()
	loftID, found, err := s.ResolveLoft(loftValue)
	if err != nil {
		return err
	}
	if !found {
		return errors.New(cat.Tf("cli.pombal.missing", loftValue))
	}
	p, err := s.CreatePigeon(store.PigeonInput{
		LoftID: loftID, Ring: *ringFlag, Name: *nameFlag,
		Sex: sex, BirthDate: birth, BirthPrecision: precision,
	})
	if err != nil {
		return storeError(cat, err)
	}
	fmt.Fprintf(out, cat.T("cli.pombos.added"), p.Ring, p.ID)
	return nil
}

// pombosEditCommand changes only the fields named on the command line. The
// bird is found by ring in any written form; every check runs before the
// store writes anything.
func pombosEditCommand(args []string, cat *i18n.Catalog, out io.Writer) error {
	fs := flag.NewFlagSet("pombos edit", flag.ContinueOnError)
	dbFlag := fs.String("db", "", cat.T("cli.flag.db"))
	ringFlag := fs.String("anilha", "", cat.T("cli.flag.anilha"))
	nameFlag := fs.String("nome", "", cat.T("cli.flag.nome"))
	sexFlag := fs.String("sexo", "", cat.T("cli.flag.sexo"))
	birthFlag := fs.String("nascimento", "", cat.T("cli.flag.nascimento"))
	loftFlag := fs.String("pombal", "", cat.T("cli.flag.pombal"))
	codeFlag := fs.String("codigo", "", cat.T("cli.flag.codigo"))
	statusFlag := fs.String("estado", "", cat.T("cli.flag.estado"))
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return errors.New(cat.T("cli.args.pombos.edit"))
	}
	set := make(map[string]bool)
	fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
	dbPath, err := existingDB(*dbFlag, cat)
	if err != nil {
		return err
	}
	if strings.TrimSpace(*ringFlag) == "" {
		return errors.New(cat.T(store.KeyRingRequired))
	}

	sex := ""
	if set["sexo"] {
		sex = strings.ToUpper(strings.TrimSpace(*sexFlag))
		if sex != "M" && sex != "F" && sex != "?" {
			return errors.New(cat.Tf(store.KeySexInvalid, *sexFlag))
		}
	}
	birth, precision := "", ""
	if set["nascimento"] {
		birth = strings.TrimSpace(*birthFlag)
		if _, err := time.Parse("2006-01-02", birth); err != nil {
			return errors.New(cat.Tf("cli.pigeon.birth.invalid", *birthFlag))
		}
		precision = "dia"
	}
	status := ""
	if set["estado"] {
		status = strings.ToLower(strings.TrimSpace(*statusFlag))
	}
	loftValue := ""
	if set["pombal"] {
		loftValue = strings.TrimSpace(*loftFlag)
		if loftValue == "" {
			return errors.New(cat.T("cli.pombal.required"))
		}
	}

	s, err := store.Open(dbPath)
	if err != nil {
		return err
	}
	defer s.Close()
	p, err := s.GetPigeonByRing(*ringFlag)
	if err != nil {
		return storeError(cat, err)
	}
	if set["nome"] {
		p.Name = *nameFlag
	}
	if set["sexo"] {
		p.Sex = sex
	}
	if set["nascimento"] {
		p.BirthDate, p.BirthPrecision = birth, precision
	}
	if set["codigo"] {
		p.Code = strings.TrimSpace(*codeFlag)
	}
	if set["estado"] {
		p.Status = status
	}
	if set["pombal"] {
		id, found, err := s.ResolveLoft(loftValue)
		if err != nil {
			return err
		}
		if !found {
			return errors.New(cat.Tf("cli.pombal.missing", loftValue))
		}
		p.LoftID = id
	}
	if err := s.UpdatePigeon(*p); err != nil {
		return storeError(cat, err)
	}
	updated, err := s.GetPigeon(p.ID)
	if err != nil {
		return err
	}
	fmt.Fprintf(out, cat.T("cli.pombos.edited"), updated.Ring, updated.ID)
	return nil
}

// pombosArchiveCommand keeps the bird and its history but removes it from
// the normal list by giving it the archived status.
func pombosArchiveCommand(args []string, cat *i18n.Catalog, out io.Writer) error {
	fs := flag.NewFlagSet("pombos archive", flag.ContinueOnError)
	dbFlag := fs.String("db", "", cat.T("cli.flag.db"))
	ringFlag := fs.String("anilha", "", cat.T("cli.flag.anilha"))
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return errors.New(cat.T("cli.args.pombos.archive"))
	}
	dbPath, err := existingDB(*dbFlag, cat)
	if err != nil {
		return err
	}
	if strings.TrimSpace(*ringFlag) == "" {
		return errors.New(cat.T(store.KeyRingRequired))
	}
	s, err := store.Open(dbPath)
	if err != nil {
		return err
	}
	defer s.Close()
	p, err := s.GetPigeonByRing(*ringFlag)
	if err != nil {
		return storeError(cat, err)
	}
	if err := s.ArchivePigeon(p.ID); err != nil {
		return storeError(cat, err)
	}
	fmt.Fprintf(out, cat.T("cli.pombos.archived"), p.Ring, p.ID)
	return nil
}

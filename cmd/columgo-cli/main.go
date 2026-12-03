// SPDX-License-Identifier: MIT

// Command columgo-cli runs ColumGo without a window: it prints information,
// generates documents and manages local backups.
package main

import (
	"bufio"
	"database/sql"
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
	case "pombais":
		if err := pombaisCommand(os.Args[2:], cat, os.Stdout); err != nil {
			fail(cat, err)
		}
	case "contactos":
		if err := contactosCommand(os.Args[2:], cat, os.Stdout); err != nil {
			fail(cat, err)
		}
	case "reproducao":
		if err := reproducaoCommand(os.Args[2:], cat, os.Stdout); err != nil {
			fail(cat, err)
		}
	case "concursos":
		if err := concursosCommand(os.Args[2:], cat, os.Stdout); err != nil {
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
	generations := fs.Int("generations", 0, cat.T("cli.flag.generations"))
	demoMode := fs.Bool("demo", false, cat.T("cli.flag.demo"))
	templateID := fs.String("template", "pedigree-4", cat.T("cli.flag.template"))
	list := fs.Bool("list", false, cat.T("cli.flag.templates"))
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *list {
		return listTemplates(cat, os.Stdout)
	}

	target := *out
	generated := time.Now()
	levels := *generations
	message := "cli.pdf.written"
	name := *templateID
	if *demoMode {
		dir, err := platform.ExportsDir()
		if err != nil {
			return err
		}
		target = filepath.Join(dir, "pedigree-demo.pdf")
		generated = demoGenerated
		levels = 4
		name = "pedigree-4"
		message = "cli.pdf.demo.written"
	} else if levels != 0 && (levels < 3 || levels > 6) {
		return errors.New(cat.T("cli.generations"))
	}

	raw, err := assets.Template(name + ".json")
	if err != nil {
		return errors.New(cat.Tf("cli.pdf.template.unknown", name))
	}
	tpl, err := doc.ParseTemplate(raw)
	if err != nil {
		return err
	}
	style := tpl.Style
	if levels > 0 {
		style.Generations = levels
	}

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

// listTemplates prints every embedded document template with its localised
// name. Every template is parsed, so a broken embedded file is reported instead
// of being listed as usable. Pedigrees show their generation count; other
// kinds show their document kind.
func listTemplates(cat *i18n.Catalog, out io.Writer) error {
	fmt.Fprint(out, cat.T("cli.pdf.templates"))
	for _, id := range assets.TemplateNames() {
		raw, err := assets.Template(id + ".json")
		if err != nil {
			return err
		}
		tpl, err := doc.ParseTemplate(raw)
		if err != nil {
			return err
		}
		name := cat.T("doc.template." + tpl.ID)
		if tpl.Kind == doc.KindPedigree {
			fmt.Fprintf(out, cat.T("cli.pdf.template.entry"), id, name, tpl.Generations)
		} else {
			fmt.Fprintf(out, cat.T("cli.pdf.template.entry.kindless"), id, name, cat.T("cli.document.kind."+string(tpl.Kind)))
		}
	}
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
	case "show":
		return pombosShowCommand(args[1:], cat, out)
	case "foto":
		return pombosFotoCommand(args[1:], cat, out)
	case "remove":
		return pombosRemoveCommand(args[1:], cat, out)
	case "parents":
		return pombosParentsCommand(args[1:], cat, out)
	case "arvore":
		return pombosArvoreCommand(args[1:], cat, out)
	case "ascendentes":
		return pombosRelativesCommand("ascendentes", args[1:], cat, out)
	case "descendentes":
		return pombosRelativesCommand("descendentes", args[1:], cat, out)
	case "parentes-comuns":
		return pombosParentesComunsCommand(args[1:], cat, out)
	case "coi":
		return pombosCOICommand(args[1:], cat, out)
	case "pedigree":
		return pombosPedigreeCommand(args[1:], cat, out)
	case "flyer":
		return pombosFlyerCommand(args[1:], cat, out)
	case "documentos":
		return pombosDocumentosCommand(args[1:], cat, out)
	case "importar":
		return pombosImportCommand(args[1:], cat, out)
	case "exportar":
		return pombosExportCommand(args[1:], cat, out)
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

// pombosShowCommand prints the detailed sheet of one bird. Every lookup runs
// before the sheet is written, so a missing loft or photo leaves no partial
// output. The photo is shown on its own line and is not repeated among the
// other attachments.
func pombosShowCommand(args []string, cat *i18n.Catalog, out io.Writer) error {
	fs := flag.NewFlagSet("pombos show", flag.ContinueOnError)
	dbFlag := fs.String("db", "", cat.T("cli.flag.db"))
	ringFlag := fs.String("anilha", "", cat.T("cli.flag.anilha"))
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return errors.New(cat.T("cli.args.pombos.show"))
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
	loft, err := s.GetLoft(p.LoftID)
	if err != nil {
		return storeError(cat, err)
	}
	var photo *store.Attachment
	if p.PhotoID != "" {
		photo, err = s.GetAttachment(p.PhotoID)
		if err != nil {
			return storeError(cat, err)
		}
	}
	attachments, err := s.ListAttachments(store.AttachmentPigeon, p.ID)
	if err != nil {
		return err
	}
	var extra []store.Attachment
	for _, a := range attachments {
		if a.ID != p.PhotoID {
			extra = append(extra, a)
		}
	}

	var sheet strings.Builder
	fmt.Fprint(&sheet, cat.T("cli.pombos.show.title"))
	fmt.Fprintf(&sheet, cat.T("cli.pombos.show.id"), p.ID)
	if p.Name != "" {
		fmt.Fprintf(&sheet, cat.T("cli.pombos.show.name"), p.Name)
	}
	if p.Code != "" {
		fmt.Fprintf(&sheet, cat.T("cli.pombos.show.code"), p.Code)
	}
	fmt.Fprintf(&sheet, cat.T("cli.pombos.show.ring"), p.Ring)
	if p.ERing != "" {
		fmt.Fprintf(&sheet, cat.T("cli.pombos.show.ering"), p.ERing)
	}
	if p.BirthDate != "" {
		fmt.Fprintf(&sheet, cat.T("cli.pombos.show.birth"), p.BirthDate)
	}
	fmt.Fprintf(&sheet, cat.T("cli.pombos.show.loft"), loft.Name)
	fmt.Fprintf(&sheet, cat.T("cli.pombos.show.sex"), p.Sex)
	fmt.Fprintf(&sheet, cat.T("cli.pombos.show.status"), p.Status)
	if photo != nil {
		fmt.Fprintf(&sheet, cat.T("cli.pombos.show.photo"), photo.OriginalName, s.AttachmentPath(photo))
	} else {
		fmt.Fprint(&sheet, cat.T("cli.pombos.show.photo.none"))
	}
	if len(extra) == 0 {
		fmt.Fprint(&sheet, cat.T("cli.pombos.show.attachments.none"))
	} else {
		fmt.Fprintf(&sheet, cat.T("cli.pombos.show.attachments"), len(extra))
		for _, a := range extra {
			fmt.Fprintf(&sheet, cat.T("cli.pombos.show.attachment"),
				a.OriginalName, a.MIME, a.Size, s.AttachmentPath(&a))
		}
	}
	_, err = io.WriteString(out, sheet.String())
	return err
}

// stdinIsTerminal reports whether interactive confirmation can be offered.
// Pipes and redirected files are not terminals, so they must pass --yes.
func stdinIsTerminal(r io.Reader) bool {
	f, ok := r.(*os.File)
	if !ok {
		return false
	}
	info, err := f.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}

// pombosRemoveCommand uses the real terminal for confirmation. Tests inject a
// reader and a terminal flag instead of depending on the process stdin.
func pombosRemoveCommand(args []string, cat *i18n.Catalog, out io.Writer) error {
	return pombosRemoveCommandWithInput(args, cat, out, os.Stdin, stdinIsTerminal(os.Stdin))
}

// pombosRemoveCommandWithInput removes a bird for good. Every check, including
// the descendant and reference guards, runs before the confirmation prompt so
// a refused removal writes nothing.
func pombosRemoveCommandWithInput(args []string, cat *i18n.Catalog, out io.Writer,
	in io.Reader, terminal bool) error {
	fs := flag.NewFlagSet("pombos remove", flag.ContinueOnError)
	dbFlag := fs.String("db", "", cat.T("cli.flag.db"))
	ringFlag := fs.String("anilha", "", cat.T("cli.flag.anilha"))
	yesFlag := fs.Bool("yes", false, cat.T("cli.flag.yes"))
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return errors.New(cat.T("cli.args.pombos.remove"))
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
	children, references, err := s.PigeonDeleteBlockers(p.ID)
	if err != nil {
		return err
	}
	if children > 0 {
		return errors.New(cat.Tf(store.KeyPigeonHasOffspring, fmt.Sprintf("%d", children)))
	}
	if references > 0 {
		return errors.New(cat.Tf(store.KeyPigeonInUse, fmt.Sprintf("%d", references)))
	}

	if !*yesFlag {
		if !terminal {
			return errors.New(cat.T("cli.pombos.remove.no.tty"))
		}
		short := strings.ToLower(cat.T("cli.pombos.remove.confirm.short"))
		long := strings.ToLower(cat.T("cli.pombos.remove.confirm.long"))
		fmt.Fprintf(out, cat.T("cli.pombos.remove.prompt"), p.Ring, short)
		line, err := bufio.NewReader(in).ReadString('\n')
		if err != nil && err != io.EOF {
			return err
		}
		answer := strings.ToLower(strings.TrimSpace(line))
		if answer != short && answer != long {
			return errors.New(cat.T("cli.pombos.remove.cancelled"))
		}
	}
	if err := s.DeletePigeon(p.ID); err != nil {
		return storeError(cat, err)
	}
	fmt.Fprintf(out, cat.T("cli.pombos.removed"), p.Ring, p.ID)
	return nil
}

// pombosParentsCommand assigns one or both parents of a bird. Only the flags
// actually supplied are changed; the other link keeps its current value.
// Every lookup and the cycle check finish before the confirmation is written.
func pombosParentsCommand(args []string, cat *i18n.Catalog, out io.Writer) error {
	fs := flag.NewFlagSet("pombos parents", flag.ContinueOnError)
	dbFlag := fs.String("db", "", cat.T("cli.flag.db"))
	ringFlag := fs.String("anilha", "", cat.T("cli.flag.anilha"))
	sireFlag := fs.String("pai", "", cat.T("cli.flag.pai"))
	damFlag := fs.String("mae", "", cat.T("cli.flag.mae"))
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return errors.New(cat.T("cli.args.pombos.parents"))
	}
	set := make(map[string]bool)
	fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
	if !set["pai"] && !set["mae"] {
		return errors.New(cat.T("cli.args.pombos.parents"))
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
	sireID, damID := p.SireID, p.DamID
	if set["pai"] {
		sireID = ""
		if value := strings.TrimSpace(*sireFlag); value != "" {
			parent, err := s.GetPigeonByRing(value)
			if err != nil {
				return storeError(cat, err)
			}
			sireID = parent.ID
		}
	}
	if set["mae"] {
		damID = ""
		if value := strings.TrimSpace(*damFlag); value != "" {
			parent, err := s.GetPigeonByRing(value)
			if err != nil {
				return storeError(cat, err)
			}
			damID = parent.ID
		}
	}
	if err := s.SetPigeonParents(p.ID, sireID, damID); err != nil {
		return storeError(cat, err)
	}
	fmt.Fprintf(out, cat.T("cli.pombos.parents.updated"), p.Ring, p.ID)
	return nil
}

// pombosArvoreCommand prints the family tree of a bird. Every section is
// gathered before anything is written, so a failure leaves no partial output.
func pombosArvoreCommand(args []string, cat *i18n.Catalog, out io.Writer) error {
	fs := flag.NewFlagSet("pombos arvore", flag.ContinueOnError)
	dbFlag := fs.String("db", "", cat.T("cli.flag.db"))
	ringFlag := fs.String("anilha", "", cat.T("cli.flag.anilha"))
	generationsFlag := fs.Int("geracoes", store.DefaultTreeGenerations, cat.T("cli.flag.geracoes"))
	directionFlag := fs.String("direcao", "ambas", cat.T("cli.flag.direcao"))
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return errors.New(cat.T("cli.args.pombos.arvore"))
	}
	dbPath, err := existingDB(*dbFlag, cat)
	if err != nil {
		return err
	}
	if strings.TrimSpace(*ringFlag) == "" {
		return errors.New(cat.T(store.KeyRingRequired))
	}
	generations := *generationsFlag
	if generations < 3 || generations > 6 {
		return errors.New(cat.T(store.KeyGenerationsInvalid))
	}
	direction := strings.ToLower(strings.TrimSpace(*directionFlag))
	if direction != "asc" && direction != "desc" && direction != "ambas" {
		return errors.New(cat.Tf("cli.pombos.arvore.direction.invalid", *directionFlag))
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

	type treeSection struct {
		title   string
		entries []store.PedigreeEntry
	}
	sections := []treeSection{}
	if direction == "asc" || direction == "ambas" {
		entries, err := s.Ancestors(p.ID, generations)
		if err != nil {
			return storeError(cat, err)
		}
		sections = append(sections, treeSection{
			cat.Tf("cli.pombos.arvore.ancestors", generations), entries,
		})
	}
	if direction == "desc" || direction == "ambas" {
		entries, err := s.Descendants(p.ID, generations)
		if err != nil {
			return storeError(cat, err)
		}
		sections = append(sections, treeSection{
			cat.Tf("cli.pombos.arvore.descendants", generations), entries,
		})
	}

	var text strings.Builder
	fmt.Fprintf(&text, cat.T("cli.pombos.arvore.subject"), p.Ring, p.ID)
	for _, section := range sections {
		text.WriteString(section.title)
		if len(section.entries) == 0 {
			fmt.Fprintf(&text, cat.T("cli.pombos.arvore.empty"),
				cat.T("cli.pombos.arvore.indent"))
			continue
		}
		for _, entry := range section.entries {
			indent := strings.Repeat(cat.T("cli.pombos.arvore.indent"), entry.Generation-1)
			name := ""
			if entry.Name != "" {
				name = fmt.Sprintf(cat.T("cli.pombos.arvore.name"), entry.Name)
			}
			fmt.Fprintf(&text, cat.T("cli.pombos.arvore.entry"),
				indent, entry.Generation, entry.Ring, name)
		}
	}
	_, err = io.WriteString(out, text.String())
	return err
}

// pombosParentesComunsCommand prints the ancestors shared by two birds. Both
// lookups and the query finish before anything is written, so a failure leaves
// no partial output. Each line shows the distance from A and from B.
func pombosParentesComunsCommand(args []string, cat *i18n.Catalog, out io.Writer) error {
	fs := flag.NewFlagSet("pombos parentes-comuns", flag.ContinueOnError)
	dbFlag := fs.String("db", "", cat.T("cli.flag.db"))
	aFlag := fs.String("a", "", cat.T("cli.flag.a"))
	bFlag := fs.String("b", "", cat.T("cli.flag.b"))
	generationsFlag := fs.Int("geracoes", store.DefaultTreeGenerations, cat.T("cli.flag.geracoes"))
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return errors.New(cat.T("cli.args.pombos.parentes-comuns"))
	}
	dbPath, err := existingDB(*dbFlag, cat)
	if err != nil {
		return err
	}
	if strings.TrimSpace(*aFlag) == "" || strings.TrimSpace(*bFlag) == "" {
		return errors.New(cat.T(store.KeyRingRequired))
	}
	generations := *generationsFlag
	if generations < 3 || generations > 6 {
		return errors.New(cat.T(store.KeyGenerationsInvalid))
	}

	s, err := store.Open(dbPath)
	if err != nil {
		return err
	}
	defer s.Close()
	a, err := s.GetPigeonByRing(*aFlag)
	if err != nil {
		return storeError(cat, err)
	}
	b, err := s.GetPigeonByRing(*bFlag)
	if err != nil {
		return storeError(cat, err)
	}
	common, err := s.CommonAncestors(a.ID, b.ID, generations)
	if err != nil {
		return storeError(cat, err)
	}

	var text strings.Builder
	fmt.Fprintf(&text, cat.T("cli.pombos.parentes-comuns.header"), a.Ring, b.Ring, generations)
	if len(common) == 0 {
		fmt.Fprintf(&text, cat.T("cli.pombos.parentes-comuns.empty"),
			cat.T("cli.pombos.arvore.indent"))
	}
	for _, entry := range common {
		name := ""
		if entry.Name != "" {
			name = fmt.Sprintf(cat.T("cli.pombos.arvore.name"), entry.Name)
		}
		fmt.Fprintf(&text, cat.T("cli.pombos.parentes-comuns.entry"),
			entry.GenerationA, entry.GenerationB, entry.Ring, name)
	}
	_, err = io.WriteString(out, text.String())
	return err
}

// pombosCOICommand prints Wright's inbreeding coefficient of one bird. The
// lookup and the calculation finish before the confirmation is written, so a
// failure leaves the output empty.
func pombosCOICommand(args []string, cat *i18n.Catalog, out io.Writer) error {
	fs := flag.NewFlagSet("pombos coi", flag.ContinueOnError)
	dbFlag := fs.String("db", "", cat.T("cli.flag.db"))
	ringFlag := fs.String("anilha", "", cat.T("cli.flag.anilha"))
	generationsFlag := fs.Int("geracoes", store.DefaultTreeGenerations, cat.T("cli.flag.geracoes"))
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return errors.New(cat.T("cli.args.pombos.coi"))
	}
	dbPath, err := existingDB(*dbFlag, cat)
	if err != nil {
		return err
	}
	if strings.TrimSpace(*ringFlag) == "" {
		return errors.New(cat.T(store.KeyRingRequired))
	}
	generations := *generationsFlag
	if generations < 3 || generations > 6 {
		return errors.New(cat.T(store.KeyGenerationsInvalid))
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
	value, err := s.COI(p.ID, generations)
	if err != nil {
		return storeError(cat, err)
	}
	fmt.Fprintf(out, cat.T("cli.pombos.coi.result"), p.Ring, p.ID, generations, value)
	return nil
}

// loftByValue resolves --pombal by id or name with a translated rejection.
func loftByValue(s *store.Store, value string, cat *i18n.Catalog) (string, error) {
	id, found, err := s.ResolveLoft(value)
	if err != nil {
		return "", err
	}
	if !found {
		return "", errors.New(cat.Tf("cli.pombal.missing", value))
	}
	return id, nil
}

// loftFields are the flags shared by creating and editing a loft.
type loftFields struct {
	db      *string
	name    *string
	owner   *string
	address *string
	country *string
	phone   *string
	email   *string
	notes   *string
}

func newLoftFlagSet(name string, cat *i18n.Catalog) (*flag.FlagSet, loftFields) {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	return fs, loftFields{
		db:      fs.String("db", "", cat.T("cli.flag.db")),
		name:    fs.String("nome", "", cat.T("cli.flag.nome.pombal")),
		owner:   fs.String("responsavel", "", cat.T("cli.flag.responsavel")),
		address: fs.String("morada", "", cat.T("cli.flag.morada")),
		country: fs.String("pais", "", cat.T("cli.flag.pais")),
		phone:   fs.String("telefone", "", cat.T("cli.flag.telefone")),
		email:   fs.String("email", "", cat.T("cli.flag.email")),
		notes:   fs.String("notas", "", cat.T("cli.flag.notas")),
	}
}

func (f loftFields) input() store.LoftInput {
	return store.LoftInput{
		Name: *f.name, Owner: *f.owner, Address: *f.address,
		Country: *f.country, Phone: *f.phone, Email: *f.email, Notes: *f.notes,
	}
}

// applyNamed overwrites only the fields the caller actually passed.
func (f loftFields) applyNamed(set map[string]bool, in *store.LoftInput) {
	if set["nome"] {
		in.Name = *f.name
	}
	if set["responsavel"] {
		in.Owner = *f.owner
	}
	if set["morada"] {
		in.Address = *f.address
	}
	if set["pais"] {
		in.Country = *f.country
	}
	if set["telefone"] {
		in.Phone = *f.phone
	}
	if set["email"] {
		in.Email = *f.email
	}
	if set["notas"] {
		in.Notes = *f.notes
	}
}

// pombaisCommand dispatches the loft subcommands.
func pombaisCommand(args []string, cat *i18n.Catalog, out io.Writer) error {
	if len(args) == 0 {
		return errors.New(cat.T("cli.args.pombais"))
	}
	switch args[0] {
	case "list":
		return pombaisListCommand(args[1:], cat, out)
	case "add":
		return pombaisAddCommand(args[1:], cat, out)
	case "edit":
		return pombaisEditCommand(args[1:], cat, out)
	case "delete":
		return pombaisDeleteCommand(args[1:], cat, out)
	default:
		return errors.New(cat.Tf("cli.pombais.subcommand", args[0]))
	}
}

func pombaisListCommand(args []string, cat *i18n.Catalog, out io.Writer) error {
	fs := flag.NewFlagSet("pombais list", flag.ContinueOnError)
	dbFlag := fs.String("db", "", cat.T("cli.flag.db"))
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return errors.New(cat.T("cli.args.pombais"))
	}
	dbPath, err := existingDB(*dbFlag, cat)
	if err != nil {
		return err
	}
	s, err := store.Open(dbPath)
	if err != nil {
		return err
	}
	defer s.Close()
	lofts, err := s.ListLofts()
	if err != nil {
		return err
	}
	fmt.Fprint(out, cat.T("cli.pombais.header"))
	for _, l := range lofts {
		fmt.Fprintf(out, cat.T("cli.pombais.row"), l.ID, l.Name, l.Owner, l.Country)
	}
	fmt.Fprintf(out, cat.T("cli.pombais.count"), len(lofts))
	return nil
}

func pombaisAddCommand(args []string, cat *i18n.Catalog, out io.Writer) error {
	fs, f := newLoftFlagSet("pombais add", cat)
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return errors.New(cat.T("cli.args.pombais.add"))
	}
	dbPath, err := existingDB(*f.db, cat)
	if err != nil {
		return err
	}
	if strings.TrimSpace(*f.name) == "" {
		return errors.New(cat.T(store.KeyLoftNameRequired))
	}
	s, err := store.Open(dbPath)
	if err != nil {
		return err
	}
	defer s.Close()
	l, err := s.CreateLoft(f.input())
	if err != nil {
		return storeError(cat, err)
	}
	fmt.Fprintf(out, cat.T("cli.pombais.added"), l.Name, l.ID)
	return nil
}

func pombaisEditCommand(args []string, cat *i18n.Catalog, out io.Writer) error {
	fs, f := newLoftFlagSet("pombais edit", cat)
	targetFlag := fs.String("pombal", "", cat.T("cli.flag.pombal"))
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return errors.New(cat.T("cli.args.pombais.edit"))
	}
	set := make(map[string]bool)
	fs.Visit(func(flag *flag.Flag) { set[flag.Name] = true })
	dbPath, err := existingDB(*f.db, cat)
	if err != nil {
		return err
	}
	value := strings.TrimSpace(*targetFlag)
	if value == "" {
		return errors.New(cat.T("cli.pombal.required"))
	}
	s, err := store.Open(dbPath)
	if err != nil {
		return err
	}
	defer s.Close()
	id, err := loftByValue(s, value, cat)
	if err != nil {
		return err
	}
	l, err := s.GetLoft(id)
	if err != nil {
		return err
	}
	in := store.LoftInput{
		Name: l.Name, Owner: l.Owner, Address: l.Address, Country: l.Country,
		Phone: l.Phone, Email: l.Email, Notes: l.Notes,
	}
	f.applyNamed(set, &in)
	if strings.TrimSpace(in.Name) == "" {
		return errors.New(cat.T(store.KeyLoftNameRequired))
	}
	if err := s.UpdateLoft(id, in); err != nil {
		return storeError(cat, err)
	}
	updated, err := s.GetLoft(id)
	if err != nil {
		return err
	}
	fmt.Fprintf(out, cat.T("cli.pombais.edited"), updated.Name, updated.ID)
	return nil
}

func pombaisDeleteCommand(args []string, cat *i18n.Catalog, out io.Writer) error {
	fs := flag.NewFlagSet("pombais delete", flag.ContinueOnError)
	dbFlag := fs.String("db", "", cat.T("cli.flag.db"))
	targetFlag := fs.String("pombal", "", cat.T("cli.flag.pombal"))
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return errors.New(cat.T("cli.args.pombais.delete"))
	}
	dbPath, err := existingDB(*dbFlag, cat)
	if err != nil {
		return err
	}
	value := strings.TrimSpace(*targetFlag)
	if value == "" {
		return errors.New(cat.T("cli.pombal.required"))
	}
	s, err := store.Open(dbPath)
	if err != nil {
		return err
	}
	defer s.Close()
	id, err := loftByValue(s, value, cat)
	if err != nil {
		return err
	}
	l, err := s.GetLoft(id)
	if err != nil {
		return err
	}
	if err := s.DeleteLoft(id); err != nil {
		return storeError(cat, err)
	}
	fmt.Fprintf(out, cat.T("cli.pombais.deleted"), l.Name)
	return nil
}

// contactosCommand dispatches the contact subcommands.
func contactosCommand(args []string, cat *i18n.Catalog, out io.Writer) error {
	if len(args) == 0 {
		return errors.New(cat.T("cli.args.contactos"))
	}
	switch args[0] {
	case "list":
		return contactosListCommand(args[1:], cat, out)
	case "add":
		return contactosAddCommand(args[1:], cat, out)
	case "edit":
		return contactosEditCommand(args[1:], cat, out)
	case "remove":
		return contactosRemoveCommand(args[1:], cat, out)
	default:
		return errors.New(cat.Tf("cli.contactos.subcommand", args[0]))
	}
}

func contactosListCommand(args []string, cat *i18n.Catalog, out io.Writer) error {
	fs := flag.NewFlagSet("contactos list", flag.ContinueOnError)
	dbFlag := fs.String("db", "", cat.T("cli.flag.db"))
	loftFlag := fs.String("pombal", "", cat.T("cli.flag.pombal"))
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return errors.New(cat.T("cli.args.contactos"))
	}
	dbPath, err := existingDB(*dbFlag, cat)
	if err != nil {
		return err
	}
	s, err := store.Open(dbPath)
	if err != nil {
		return err
	}
	defer s.Close()
	var contacts []store.Contact
	if value := strings.TrimSpace(*loftFlag); value != "" {
		id, err := loftByValue(s, value, cat)
		if err != nil {
			return err
		}
		contacts, err = s.Contacts("loft", id)
	} else {
		contacts, err = s.AllContacts()
	}
	if err != nil {
		return err
	}
	fmt.Fprint(out, cat.T("cli.contactos.header"))
	for _, c := range contacts {
		loftName := ""
		if c.Entity == "loft" {
			l, err := s.GetLoft(c.EntityID)
			if err != nil {
				return err
			}
			loftName = l.Name
		}
		fmt.Fprintf(out, cat.T("cli.contactos.row"), c.ID, c.Name, c.Role, c.Phone, c.Email, loftName)
	}
	fmt.Fprintf(out, cat.T("cli.contactos.count"), len(contacts))
	return nil
}

// contactFields are the flags shared by adding and editing a contact.
type contactFields struct {
	db      *string
	id      *string
	name    *string
	loft    *string
	role    *string
	phone   *string
	email   *string
	address *string
	notes   *string
}

func newContactFlagSet(name string, cat *i18n.Catalog) (*flag.FlagSet, contactFields) {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	return fs, contactFields{
		db:      fs.String("db", "", cat.T("cli.flag.db")),
		id:      fs.String("id", "", cat.T("cli.flag.id")),
		name:    fs.String("nome", "", cat.T("cli.flag.nome.contacto")),
		loft:    fs.String("pombal", "", cat.T("cli.flag.pombal")),
		role:    fs.String("funcao", "", cat.T("cli.flag.funcao")),
		phone:   fs.String("telefone", "", cat.T("cli.flag.telefone")),
		email:   fs.String("email", "", cat.T("cli.flag.email")),
		address: fs.String("morada", "", cat.T("cli.flag.morada")),
		notes:   fs.String("notas", "", cat.T("cli.flag.notas")),
	}
}

func (f contactFields) input() store.ContactInput {
	return store.ContactInput{
		Name: *f.name, Role: *f.role, Phone: *f.phone,
		Email: *f.email, Address: *f.address, Notes: *f.notes,
	}
}

// applyNamed overwrites only the fields the caller actually passed.
func (f contactFields) applyNamed(set map[string]bool, in *store.ContactInput) {
	if set["nome"] {
		in.Name = *f.name
	}
	if set["funcao"] {
		in.Role = *f.role
	}
	if set["telefone"] {
		in.Phone = *f.phone
	}
	if set["email"] {
		in.Email = *f.email
	}
	if set["morada"] {
		in.Address = *f.address
	}
	if set["notas"] {
		in.Notes = *f.notes
	}
}

// resolveEntity keeps the CLI's rule: a named loft binds the contact to it,
// an explicitly empty --pombal makes it a general address book entry.
func (f contactFields) resolveEntity(s *store.Store, cat *i18n.Catalog, in *store.ContactInput) error {
	value := strings.TrimSpace(*f.loft)
	if value == "" {
		in.Entity, in.EntityID = "", ""
		return nil
	}
	id, err := loftByValue(s, value, cat)
	if err != nil {
		return err
	}
	in.Entity, in.EntityID = "loft", id
	return nil
}

func contactosAddCommand(args []string, cat *i18n.Catalog, out io.Writer) error {
	fs, f := newContactFlagSet("contactos add", cat)
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return errors.New(cat.T("cli.args.contactos.add"))
	}
	dbPath, err := existingDB(*f.db, cat)
	if err != nil {
		return err
	}
	if strings.TrimSpace(*f.name) == "" {
		return errors.New(cat.T(store.KeyContactNameRequired))
	}
	s, err := store.Open(dbPath)
	if err != nil {
		return err
	}
	defer s.Close()
	in := f.input()
	if err := f.resolveEntity(s, cat, &in); err != nil {
		return err
	}
	c, err := s.AddContact(in)
	if err != nil {
		return storeError(cat, err)
	}
	fmt.Fprintf(out, cat.T("cli.contactos.added"), c.Name, c.ID)
	return nil
}

func contactosEditCommand(args []string, cat *i18n.Catalog, out io.Writer) error {
	fs, f := newContactFlagSet("contactos edit", cat)
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return errors.New(cat.T("cli.args.contactos.edit"))
	}
	dbPath, err := existingDB(*f.db, cat)
	if err != nil {
		return err
	}
	if strings.TrimSpace(*f.id) == "" {
		return errors.New(cat.T("cli.contacto.required"))
	}
	s, err := store.Open(dbPath)
	if err != nil {
		return err
	}
	defer s.Close()
	existing, err := s.GetContact(*f.id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return errors.New(cat.T(store.KeyContactMissing))
		}
		return err
	}
	in := store.ContactInput{
		Name: existing.Name, Entity: existing.Entity, EntityID: existing.EntityID,
		Role: existing.Role, Phone: existing.Phone, Email: existing.Email,
		Address: existing.Address, Notes: existing.Notes,
	}
	set := make(map[string]bool)
	fs.Visit(func(flag *flag.Flag) { set[flag.Name] = true })
	f.applyNamed(set, &in)
	delete(set, "id")
	delete(set, "db")
	if set["pombal"] {
		if err := f.resolveEntity(s, cat, &in); err != nil {
			return err
		}
	} else {
		in.Entity, in.EntityID = existing.Entity, existing.EntityID
	}
	if err := s.UpdateContact(existing.ID, in); err != nil {
		return storeError(cat, err)
	}
	updated, err := s.GetContact(existing.ID)
	if err != nil {
		return err
	}
	fmt.Fprintf(out, cat.T("cli.contactos.edited"), updated.Name, updated.ID)
	return nil
}

func contactosRemoveCommand(args []string, cat *i18n.Catalog, out io.Writer) error {
	fs := flag.NewFlagSet("contactos remove", flag.ContinueOnError)
	dbFlag := fs.String("db", "", cat.T("cli.flag.db"))
	idFlag := fs.String("id", "", cat.T("cli.flag.id"))
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return errors.New(cat.T("cli.args.contactos.remove"))
	}
	dbPath, err := existingDB(*dbFlag, cat)
	if err != nil {
		return err
	}
	if strings.TrimSpace(*idFlag) == "" {
		return errors.New(cat.T("cli.contacto.required"))
	}
	s, err := store.Open(dbPath)
	if err != nil {
		return err
	}
	defer s.Close()
	existing, err := s.GetContact(*idFlag)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return errors.New(cat.T(store.KeyContactMissing))
		}
		return err
	}
	if err := s.DeleteContact(existing.ID); err != nil {
		return storeError(cat, err)
	}
	fmt.Fprintf(out, cat.T("cli.contactos.removed"), existing.Name)
	return nil
}

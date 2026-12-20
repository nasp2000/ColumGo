// SPDX-License-Identifier: MIT

package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/nasp2000/columgo/assets"
	"github.com/nasp2000/columgo/internal/doc"
	"github.com/nasp2000/columgo/internal/i18n"
	"github.com/nasp2000/columgo/internal/platform"
	"github.com/nasp2000/columgo/internal/service"
	"github.com/nasp2000/columgo/internal/store"
)

// printPDF is replaced by tests so no command depends on a system printer.
var printPDF = platform.Print

type pedigreeParams struct {
	Template    string `json:"template"`
	Generations int    `json:"generations"`
}

// pedigreeTree builds the same ancestry the printable document uses. Missing
// rows end a branch. The visited set follows the current lineage only, so a
// common ancestor still appears in every slot while a legacy cycle is cut.
func pedigreeTree(s *store.Store, subject *store.Pigeon, generations int) *doc.Tree {
	var build func(*store.Pigeon, int, map[string]bool) *doc.Tree
	build = func(bird *store.Pigeon, gen int, ancestors map[string]bool) *doc.Tree {
		if bird == nil || gen >= generations || ancestors[bird.ID] {
			return nil
		}
		node := &doc.Tree{Self: doc.Individual{
			Ring: bird.Ring, Name: bird.Name, Sex: bird.Sex,
			Strain: bird.Strain, Note: bird.Notes,
			Photo: service.PhotoImage(s, bird.PhotoID),
		}}
		lineage := make(map[string]bool, len(ancestors)+1)
		for id := range ancestors {
			lineage[id] = true
		}
		lineage[bird.ID] = true
		for _, link := range []struct {
			id   string
			sire bool
		}{{bird.SireID, true}, {bird.DamID, false}} {
			if link.id == "" {
				continue
			}
			parent, err := s.GetPigeon(link.id)
			if err != nil {
				continue
			}
			if link.sire {
				node.Sire = build(parent, gen+1, lineage)
			} else {
				node.Dam = build(parent, gen+1, lineage)
			}
		}
		return node
	}
	return build(subject, 0, map[string]bool{})
}

// pedigreeFooter uses the loft and its contacts instead of demonstration data.
func pedigreeFooter(s *store.Store, bird *store.Pigeon) (string, []string) {
	loftName := ""
	if loft, err := s.GetLoft(bird.LoftID); err == nil {
		loftName = loft.Name
	}
	contacts := []string{}
	if rows, err := s.Contacts(store.AttachmentLoft, bird.LoftID); err == nil {
		for _, c := range rows {
			line := c.Name
			if c.Phone != "" {
				line += " " + c.Phone
			}
			if c.Email != "" {
				line += " " + c.Email
			}
			contacts = append(contacts, line)
		}
	}
	return loftName, contacts
}

// pombosPedigreeCommand previews or produces the A4 pedigree of one pigeon.
// A preview has no side effects; a generated PDF is recorded in Document
// before the optional print, so a printer failure never loses the file.
func pombosPedigreeCommand(args []string, cat *i18n.Catalog, out io.Writer) error {
	fs := flag.NewFlagSet("pombos pedigree", flag.ContinueOnError)
	dbFlag := fs.String("db", "", cat.T("cli.flag.db"))
	ringFlag := fs.String("anilha", "", cat.T("cli.flag.anilha"))
	generationsFlag := fs.Int("geracoes", 0, cat.T("cli.flag.geracoes"))
	templateFlag := fs.String("template", "pedigree-4", cat.T("cli.flag.template"))
	previewFlag := fs.Bool("preview", false, cat.T("cli.flag.preview"))
	printFlag := fs.Bool("print", false, cat.T("cli.flag.print"))
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return errors.New(cat.T("cli.args.pombos.pedigree"))
	}
	if *previewFlag && *printFlag {
		return errors.New(cat.T("cli.pedigree.mutually.exclusive"))
	}
	dbPath, err := existingDB(*dbFlag, cat)
	if err != nil {
		return err
	}
	if strings.TrimSpace(*ringFlag) == "" {
		return errors.New(cat.T(store.KeyRingRequired))
	}

	raw, err := assets.Template(*templateFlag + ".json")
	if err != nil {
		return errors.New(cat.Tf("cli.pdf.template.unknown", *templateFlag))
	}
	tpl, err := doc.ParseTemplate(raw)
	if err != nil {
		return err
	}
	generations := *generationsFlag
	if generations == 0 {
		generations = tpl.Generations
	} else if generations < 3 || generations > 6 {
		return errors.New(cat.T(store.KeyGenerationsInvalid))
	}

	s, err := store.Open(dbPath)
	if err != nil {
		return err
	}
	defer s.Close()
	bird, err := s.GetPigeonByRing(*ringFlag)
	if err != nil {
		return storeError(cat, err)
	}
	tree := pedigreeTree(s, bird, generations)

	if *previewFlag {
		fmt.Fprintf(out, cat.T("cli.pedigree.preview.header"), bird.Ring, generations)
		for _, row := range doc.Outline(tree, generations) {
			if !row.Known {
				fmt.Fprintf(out, cat.T("cli.pedigree.preview.unknown"), strings.Repeat("  ", row.Generation))
				continue
			}
			fmt.Fprintf(out, cat.T("cli.pedigree.preview.known"),
				strings.Repeat("  ", row.Generation), row.Ring, row.Name)
		}
		return nil
	}

	coi, err := s.COI(bird.ID, generations)
	if err != nil {
		return storeError(cat, err)
	}
	loftName, contacts := pedigreeFooter(s, bird)
	params, err := json.Marshal(pedigreeParams{Template: tpl.ID, Generations: generations})
	if err != nil {
		return err
	}
	style := tpl.Style
	if generations > 0 {
		style.Generations = generations
	}
	pdf, err := doc.RenderPDF(doc.Pedigree(doc.PedigreeInput{
		Title:      strings.ToUpper(cat.T("pedigree.title")),
		Loft:       loftName,
		Contacts:   contacts,
		Tree:       tree,
		Style:      style,
		Generated:  time.Now(),
		COI:        coi,
		FooterInfo: service.LoftFooterLines(s, bird, cat.T("pigeons.loft.owner"), cat.T("pigeons.field.loft")),
	}))
	if err != nil {
		return err
	}
	record, err := s.RecordDocument(store.DocumentInput{
		Kind: store.DocumentPedigree, TemplateID: tpl.ID, EntityID: bird.ID,
		Params: string(params), Data: pdf,
	})
	if err != nil {
		return storeError(cat, err)
	}
	target := s.DocumentPath(record)

	if *printFlag {
		if err := printPDF(target); err != nil {
			return errors.New(cat.Tf("cli.pedigree.print.failed", target, err))
		}
		fmt.Fprintf(out, cat.T("cli.pedigree.printed"), bird.Ring, target, record.ID)
		return nil
	}
	fmt.Fprintf(out, cat.T("cli.pedigree.written"), bird.Ring, target, len(pdf), record.ID)
	return nil
}

// pombosDocumentosCommand lists the generated documents recorded for a bird.
func pombosDocumentosCommand(args []string, cat *i18n.Catalog, out io.Writer) error {
	fs := flag.NewFlagSet("pombos documentos", flag.ContinueOnError)
	dbFlag := fs.String("db", "", cat.T("cli.flag.db"))
	ringFlag := fs.String("anilha", "", cat.T("cli.flag.anilha"))
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return errors.New(cat.T("cli.args.pombos.documentos"))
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
	bird, err := s.GetPigeonByRing(*ringFlag)
	if err != nil {
		return storeError(cat, err)
	}
	records, err := s.Documents(bird.ID)
	if err != nil {
		return err
	}
	fmt.Fprintf(out, cat.T("cli.pombos.documentos.header"), bird.Ring)
	if len(records) == 0 {
		fmt.Fprint(out, cat.T("cli.pombos.documentos.empty"))
		return nil
	}
	for _, record := range records {
		fmt.Fprintf(out, cat.T("cli.pombos.documentos.entry"),
			cat.T("cli.document.kind."+record.Kind), record.ID, record.TemplateID,
			record.CreatedAt.Format("2006-01-02"), s.DocumentPath(&record))
	}
	return nil
}

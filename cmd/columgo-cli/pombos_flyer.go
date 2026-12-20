// SPDX-License-Identifier: MIT

package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"

	"github.com/nasp2000/columgo/internal/i18n"
	"github.com/nasp2000/columgo/internal/service"
	"github.com/nasp2000/columgo/internal/store"
)

type flyerParams struct {
	Template string `json:"template"`
}

// pombosFlyerCommand previews or produces the A4 flyer of one pigeon. A preview
// has no side effects; a generated PDF is recorded before the optional print,
// so a printer failure never loses the file.
func pombosFlyerCommand(args []string, cat *i18n.Catalog, out io.Writer) error {
	fs := flag.NewFlagSet("pombos flyer", flag.ContinueOnError)
	dbFlag := fs.String("db", "", cat.T("cli.flag.db"))
	ringFlag := fs.String("anilha", "", cat.T("cli.flag.anilha"))
	templateFlag := fs.String("template", "flyer-a4", cat.T("cli.flag.flyer.template"))
	previewFlag := fs.Bool("preview", false, cat.T("cli.flag.preview"))
	printFlag := fs.Bool("print", false, cat.T("cli.flag.print"))
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return errors.New(cat.T("cli.args.pombos.flyer"))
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

	labels := service.FlyerLabels{
		Title:    strings.ToUpper(cat.T("flyer.title")),
		Contacts: cat.T("flyer.contacts"),
		Owner:    cat.T("pigeons.loft.owner"),
		Loft:     cat.T("pigeons.field.loft"),
	}
	translate := func(err error) error {
		if errors.Is(err, service.ErrFlyerTemplate) {
			return errors.New(cat.Tf("cli.flyer.template.wrong", *templateFlag))
		}
		return storeError(cat, err)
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

	if *previewFlag {
		in, err := service.FlyerData(dbPath, bird.Ring, *templateFlag, labels)
		if err != nil {
			return translate(err)
		}
		fmt.Fprintf(out, cat.T("cli.flyer.preview.header"), in.Ring)
		for _, line := range append(append([]string{in.Name, in.Ring}, in.Details...), in.Contacts...) {
			fmt.Fprintf(out, cat.T("cli.flyer.preview.line"), line)
		}
		return nil
	}

	pdf, err := service.FlyerPDFFor(s, bird, *templateFlag, labels)
	if err != nil {
		return translate(err)
	}
	params, err := json.Marshal(flyerParams{Template: *templateFlag})
	if err != nil {
		return err
	}
	record, err := s.RecordDocument(store.DocumentInput{
		Kind: store.DocumentFlyer, TemplateID: *templateFlag, EntityID: bird.ID,
		Params: string(params), Data: pdf,
	})
	if err != nil {
		return storeError(cat, err)
	}
	target := s.DocumentPath(record)

	if *printFlag {
		if err := printPDF(target); err != nil {
			return errors.New(cat.Tf("cli.flyer.print.failed", target, err))
		}
		fmt.Fprintf(out, cat.T("cli.flyer.printed"), bird.Ring, target, record.ID)
		return nil
	}
	fmt.Fprintf(out, cat.T("cli.flyer.written"), bird.Ring, target, len(pdf), record.ID)
	return nil
}

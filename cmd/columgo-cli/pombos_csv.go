// SPDX-License-Identifier: MIT

package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/nasp2000/columgo/internal/i18n"
	"github.com/nasp2000/columgo/internal/service"
)

const maxPigeonCSV = 4 << 20

func pombosImportCommand(args []string, cat *i18n.Catalog, out io.Writer) error {
	fs := flag.NewFlagSet("pombos importar", flag.ContinueOnError)
	dbFlag := fs.String("db", "", cat.T("cli.flag.db"))
	fileFlag := fs.String("ficheiro", "", cat.T("cli.flag.file"))
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 || *fileFlag == "" {
		return errors.New(cat.T("cli.args.pombos.import"))
	}
	dbPath, err := existingDB(*dbFlag, cat)
	if err != nil {
		return err
	}
	info, err := os.Stat(*fileFlag)
	if err != nil {
		return err
	}
	if info.Size() > maxPigeonCSV {
		return errors.New(cat.T("cli.pombos.import.large"))
	}
	data, err := os.ReadFile(*fileFlag)
	if err != nil {
		return err
	}
	result, err := service.ImportPigeons(dbPath, data)
	if err != nil {
		return err
	}
	fmt.Fprintf(out, cat.T("cli.pombos.import.done"),
		result.Created, result.Updated, result.MissingParents)
	return nil
}

func pombosExportCommand(args []string, cat *i18n.Catalog, out io.Writer) error {
	fs := flag.NewFlagSet("pombos exportar", flag.ContinueOnError)
	dbFlag := fs.String("db", "", cat.T("cli.flag.db"))
	fileFlag := fs.String("ficheiro", "", cat.T("cli.flag.file"))
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 || *fileFlag == "" {
		return errors.New(cat.T("cli.args.pombos.export"))
	}
	dbPath, err := existingDB(*dbFlag, cat)
	if err != nil {
		return err
	}
	data, err := service.ExportPigeons(dbPath)
	if err != nil {
		return err
	}
	if err := os.WriteFile(*fileFlag, data, 0o644); err != nil {
		return err
	}
	fmt.Fprintf(out, cat.T("cli.pombos.export.done"), *fileFlag, len(data))
	return nil
}

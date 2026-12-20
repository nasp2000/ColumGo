// SPDX-License-Identifier: MIT

package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/nasp2000/columgo/internal/i18n"
	"github.com/nasp2000/columgo/internal/service"
	"github.com/nasp2000/columgo/internal/store"
)

// pombosFotoCommand imports a resized photo for the pigeon named by ring. The
// import rule lives in internal/service so the GUI and this command behave the
// same way for non-image and oversized inputs.
func pombosFotoCommand(args []string, cat *i18n.Catalog, out io.Writer) error {
	fs := flag.NewFlagSet("pombos foto", flag.ContinueOnError)
	dbFlag := fs.String("db", "", cat.T("cli.flag.db"))
	ringFlag := fs.String("anilha", "", cat.T("cli.flag.anilha"))
	fileFlag := fs.String("ficheiro", "", cat.T("cli.flag.foto"))
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return errors.New(cat.T("cli.args.pombos.foto"))
	}
	dbPath, err := existingDB(*dbFlag, cat)
	if err != nil {
		return err
	}
	if *ringFlag == "" {
		return errors.New(cat.T("cli.args.pombos.foto"))
	}
	if *fileFlag == "" {
		return errors.New(cat.T("cli.args.pombos.foto"))
	}
	file, err := os.Open(*fileFlag)
	if err != nil {
		return errors.New(cat.Tf("cli.photo.read.failed", *fileFlag))
	}
	data, readErr := io.ReadAll(io.LimitReader(file, store.MaxAttachmentBytes+1))
	_ = file.Close()
	if readErr != nil {
		return errors.New(cat.Tf("cli.photo.read.failed", *fileFlag))
	}
	result, err := service.ImportPigeonPhoto(dbPath, *ringFlag, filepath.Base(*fileFlag), data)
	if err != nil {
		return storeError(cat, err)
	}
	fmt.Fprintf(out, cat.T("cli.photo.imported"),
		result.Attachment.OriginalName, result.Width, result.Height, result.OutputBytes)
	return nil
}

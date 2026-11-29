// SPDX-License-Identifier: MIT

package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"

	"github.com/nasp2000/columgo/internal/i18n"
	"github.com/nasp2000/columgo/internal/store"
)

// pombosRelativesCommand lists one direction of a pigeon's family, one
// generation at a time. It shares the store walk and the line format with
// "pombos arvore" but prints a single, self-contained list. Nothing is written
// to out until every lookup has succeeded.
func pombosRelativesCommand(kind string, args []string, cat *i18n.Catalog, out io.Writer) error {
	fs := flag.NewFlagSet("pombos "+kind, flag.ContinueOnError)
	dbFlag := fs.String("db", "", cat.T("cli.flag.db"))
	ringFlag := fs.String("anilha", "", cat.T("cli.flag.anilha"))
	generationsFlag := fs.Int("geracoes", store.DefaultTreeGenerations, cat.T("cli.flag.geracoes"))
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return errors.New(cat.T("cli.args.pombos." + kind))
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
	if kind != "ascendentes" && kind != "descendentes" {
		return errors.New(cat.Tf("cli.pombos.subcommand", kind))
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
	var entries []store.PedigreeEntry
	if kind == "ascendentes" {
		entries, err = s.Ancestors(bird.ID, generations)
	} else {
		entries, err = s.Descendants(bird.ID, generations)
	}
	if err != nil {
		return storeError(cat, err)
	}

	var text strings.Builder
	fmt.Fprintf(&text, cat.T("cli.pombos.relatives.header"),
		cat.T("cli.pombos.relatives.kind."+kind), bird.Ring, generations)
	if len(entries) == 0 {
		fmt.Fprintf(&text, cat.T("cli.pombos.arvore.empty"),
			cat.T("cli.pombos.arvore.indent"))
	}
	for _, entry := range entries {
		indent := strings.Repeat(cat.T("cli.pombos.arvore.indent"), entry.Generation-1)
		name := ""
		if entry.Name != "" {
			name = fmt.Sprintf(cat.T("cli.pombos.arvore.name"), entry.Name)
		}
		fmt.Fprintf(&text, cat.T("cli.pombos.arvore.entry"),
			indent, entry.Generation, entry.Ring, name)
	}
	_, err = io.WriteString(out, text.String())
	return err
}

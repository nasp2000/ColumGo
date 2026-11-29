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

// reproducaoCommand dispatches the headless breeding commands. Seasons and
// planned pairs are written through the same store API the window will use.
func reproducaoCommand(args []string, cat *i18n.Catalog, out io.Writer) error {
	if len(args) < 2 {
		return errors.New(cat.T("cli.args.reproducao"))
	}
	switch args[0] {
	case "epoca":
		switch args[1] {
		case "add":
			return reproducaoSeasonAddCommand(args[2:], cat, out)
		case "list":
			return reproducaoSeasonListCommand(args[2:], cat, out)
		}
	case "casal":
		switch args[1] {
		case "planear", "add":
			return reproducaoPairPlanCommand(args[2:], cat, out)
		case "list":
			return reproducaoPairListCommand(args[2:], cat, out)
		}
	}
	return errors.New(cat.T("cli.args.reproducao"))
}

func reproducaoSeasonAddCommand(args []string, cat *i18n.Catalog, out io.Writer) error {
	fs := flag.NewFlagSet("reproducao epoca add", flag.ContinueOnError)
	dbFlag := fs.String("db", "", cat.T("cli.flag.db"))
	nameFlag := fs.String("nome", "", cat.T("cli.flag.nome.epoca"))
	kindFlag := fs.String("tipo", "", cat.T("cli.flag.tipo"))
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return errors.New(cat.T("cli.args.reproducao"))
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
	season, err := s.CreateSeason(store.SeasonInput{Name: *nameFlag, Kind: *kindFlag})
	if err != nil {
		return storeError(cat, err)
	}
	fmt.Fprintf(out, cat.T("cli.reproducao.season.added"), season.Name, season.ID)
	return nil
}

func reproducaoSeasonListCommand(args []string, cat *i18n.Catalog, out io.Writer) error {
	fs := flag.NewFlagSet("reproducao epoca list", flag.ContinueOnError)
	dbFlag := fs.String("db", "", cat.T("cli.flag.db"))
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return errors.New(cat.T("cli.args.reproducao"))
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
	seasons, err := s.Seasons()
	if err != nil {
		return err
	}
	fmt.Fprint(out, cat.T("cli.reproducao.seasons.header"))
	for _, season := range seasons {
		fmt.Fprintf(out, cat.T("cli.reproducao.seasons.row"), season.Name, season.Kind, season.ID)
	}
	if len(seasons) == 0 {
		fmt.Fprint(out, cat.T("cli.reproducao.seasons.empty"))
	}
	fmt.Fprintf(out, cat.T("cli.reproducao.seasons.count"), len(seasons))
	return nil
}

func reproducaoPairPlanCommand(args []string, cat *i18n.Catalog, out io.Writer) error {
	fs := flag.NewFlagSet("reproducao casal planear", flag.ContinueOnError)
	dbFlag := fs.String("db", "", cat.T("cli.flag.db"))
	cockFlag := fs.String("macho", "", cat.T("cli.flag.macho"))
	henFlag := fs.String("femea", "", cat.T("cli.flag.femea"))
	seasonFlag := fs.String("epoca", "", cat.T("cli.flag.epoca"))
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return errors.New(cat.T("cli.args.reproducao"))
	}
	dbPath, err := existingDB(*dbFlag, cat)
	if err != nil {
		return err
	}
	for _, value := range []string{*cockFlag, *henFlag} {
		if strings.TrimSpace(value) == "" {
			return errors.New(cat.T(store.KeyRingRequired))
		}
	}
	if strings.TrimSpace(*seasonFlag) == "" {
		return errors.New(cat.T("cli.reproducao.season.required"))
	}

	s, err := store.Open(dbPath)
	if err != nil {
		return err
	}
	defer s.Close()
	season, err := findSeason(s, *seasonFlag, cat)
	if err != nil {
		return err
	}
	cock, err := s.GetPigeonByRing(*cockFlag)
	if err != nil {
		return storeError(cat, err)
	}
	hen, err := s.GetPigeonByRing(*henFlag)
	if err != nil {
		return storeError(cat, err)
	}
	pair, err := s.PlanPair(store.BreedingPairInput{
		CockID: cock.ID, HenID: hen.ID, SeasonID: season.ID,
	})
	if err != nil {
		return storeError(cat, err)
	}
	fmt.Fprintf(out, cat.T("cli.reproducao.pair.planned"),
		cock.Ring, hen.Ring, season.Name, pair.ID)
	return nil
}

func reproducaoPairListCommand(args []string, cat *i18n.Catalog, out io.Writer) error {
	fs := flag.NewFlagSet("reproducao casal list", flag.ContinueOnError)
	dbFlag := fs.String("db", "", cat.T("cli.flag.db"))
	seasonFlag := fs.String("epoca", "", cat.T("cli.flag.epoca"))
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return errors.New(cat.T("cli.args.reproducao"))
	}
	if strings.TrimSpace(*seasonFlag) == "" {
		return errors.New(cat.T("cli.reproducao.season.required"))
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
	season, err := findSeason(s, *seasonFlag, cat)
	if err != nil {
		return err
	}
	pairs, err := s.BreedingPairs(season.ID)
	if err != nil {
		return err
	}
	fmt.Fprintf(out, cat.T("cli.reproducao.pairs.header"), season.Name)
	for _, pair := range pairs {
		cock, err := s.GetPigeon(pair.CockID)
		if err != nil {
			return err
		}
		hen, err := s.GetPigeon(pair.HenID)
		if err != nil {
			return err
		}
		fmt.Fprintf(out, cat.T("cli.reproducao.pairs.row"),
			cock.Ring, hen.Ring, pair.Status)
	}
	if len(pairs) == 0 {
		fmt.Fprint(out, cat.T("cli.reproducao.pairs.empty"))
	}
	fmt.Fprintf(out, cat.T("cli.reproducao.pairs.count"), len(pairs))
	return nil
}

func findSeason(s *store.Store, value string, cat *i18n.Catalog) (*store.Season, error) {
	season, found, err := s.FindSeason(value)
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, errors.New(cat.Tf("cli.reproducao.season.missing", value))
	}
	return season, nil
}

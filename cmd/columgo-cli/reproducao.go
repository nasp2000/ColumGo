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
		case "ativar":
			return reproducaoPairActivateCommand(args[2:], cat, out)
		case "ativos":
			return reproducaoActivePairsCommand(args[2:], cat, out)
		}
	case "ninhada":
		switch args[1] {
		case "registar", "add":
			return reproducaoClutchAddCommand(args[2:], cat, out)
		case "list":
			return reproducaoClutchListCommand(args[2:], cat, out)
		}
	case "descendencia":
		switch args[1] {
		case "registar", "add":
			return reproducaoOffspringAddCommand(args[2:], cat, out)
		case "list":
			return reproducaoOffspringListCommand(args[2:], cat, out)
		}
	case "relatorio":
		switch args[1] {
		case "fertilidade":
			return reproducaoFertilityReportCommand(args[2:], cat, out)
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

func reproducaoPairActivateCommand(args []string, cat *i18n.Catalog, out io.Writer) error {
	fs := flag.NewFlagSet("reproducao casal ativar", flag.ContinueOnError)
	dbFlag := fs.String("db", "", cat.T("cli.flag.db"))
	idFlag := fs.String("id", "", cat.T("cli.flag.casal"))
	nestFlag := fs.String("ninho", "", cat.T("cli.flag.ninho"))
	startFlag := fs.String("inicio", "", cat.T("cli.flag.inicio"))
	notesFlag := fs.String("notas", "", cat.T("cli.flag.notas"))
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return errors.New(cat.T("cli.args.reproducao"))
	}
	if strings.TrimSpace(*idFlag) == "" {
		return errors.New(cat.T("cli.reproducao.pair.required"))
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
	pair, err := findBreedingPair(s, *idFlag, cat)
	if err != nil {
		return err
	}
	cock, err := s.GetPigeon(pair.CockID)
	if err != nil {
		return err
	}
	hen, err := s.GetPigeon(pair.HenID)
	if err != nil {
		return err
	}
	active, err := s.ActivatePair(pair.ID, store.PairActivation{
		Nest: *nestFlag, StartDate: *startFlag, Notes: *notesFlag,
	})
	if err != nil {
		return storeError(cat, err)
	}
	fmt.Fprintf(out, cat.T("cli.reproducao.pair.activated"),
		cock.Ring, hen.Ring, active.Nest, active.ID)
	return nil
}

func reproducaoActivePairsCommand(args []string, cat *i18n.Catalog, out io.Writer) error {
	fs := flag.NewFlagSet("reproducao casal ativos", flag.ContinueOnError)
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
	pairs, err := s.ActiveBreedingPairs(season.ID)
	if err != nil {
		return err
	}
	fmt.Fprintf(out, cat.T("cli.reproducao.pairs.active.header"), season.Name)
	for _, pair := range pairs {
		cock, err := s.GetPigeon(pair.CockID)
		if err != nil {
			return err
		}
		hen, err := s.GetPigeon(pair.HenID)
		if err != nil {
			return err
		}
		fmt.Fprintf(out, cat.T("cli.reproducao.pairs.active.row"),
			cock.Ring, hen.Ring, pair.Nest, pair.StartDate)
	}
	if len(pairs) == 0 {
		fmt.Fprint(out, cat.T("cli.reproducao.pairs.active.empty"))
	}
	fmt.Fprintf(out, cat.T("cli.reproducao.pairs.active.count"), len(pairs))
	return nil
}

func reproducaoClutchAddCommand(args []string, cat *i18n.Catalog, out io.Writer) error {
	fs := flag.NewFlagSet("reproducao ninhada registar", flag.ContinueOnError)
	dbFlag := fs.String("db", "", cat.T("cli.flag.db"))
	idFlag := fs.String("casal", "", cat.T("cli.flag.casal"))
	eggsFlag := fs.Int("ovos", 0, cat.T("cli.flag.ovos"))
	layFlag := fs.String("postura", "", cat.T("cli.flag.postura"))
	notesFlag := fs.String("notas", "", cat.T("cli.flag.notas"))
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return errors.New(cat.T("cli.args.reproducao"))
	}
	if strings.TrimSpace(*idFlag) == "" {
		return errors.New(cat.T("cli.reproducao.pair.required"))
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
	pair, err := findBreedingPair(s, *idFlag, cat)
	if err != nil {
		return err
	}
	clutch, err := s.RecordClutch(pair.ID, store.ClutchInput{
		Eggs: *eggsFlag, LayDate: *layFlag, Notes: *notesFlag,
	})
	if err != nil {
		return storeError(cat, err)
	}
	fmt.Fprintf(out, cat.T("cli.reproducao.clutch.added"), clutch.ID, clutch.Eggs)
	return nil
}

func reproducaoClutchListCommand(args []string, cat *i18n.Catalog, out io.Writer) error {
	fs := flag.NewFlagSet("reproducao ninhada list", flag.ContinueOnError)
	dbFlag := fs.String("db", "", cat.T("cli.flag.db"))
	idFlag := fs.String("casal", "", cat.T("cli.flag.casal"))
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return errors.New(cat.T("cli.args.reproducao"))
	}
	if strings.TrimSpace(*idFlag) == "" {
		return errors.New(cat.T("cli.reproducao.pair.required"))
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
	pair, err := findBreedingPair(s, *idFlag, cat)
	if err != nil {
		return err
	}
	clutches, err := s.Clutches(pair.ID)
	if err != nil {
		return err
	}
	fmt.Fprintf(out, cat.T("cli.reproducao.clutches.header"), pair.ID)
	for _, clutch := range clutches {
		fmt.Fprintf(out, cat.T("cli.reproducao.clutches.row"),
			clutch.ID, clutch.Eggs, clutch.Hatched, clutch.HatchDate)
	}
	if len(clutches) == 0 {
		fmt.Fprint(out, cat.T("cli.reproducao.clutches.empty"))
	}
	fmt.Fprintf(out, cat.T("cli.reproducao.clutches.count"), len(clutches))
	return nil
}

func reproducaoOffspringAddCommand(args []string, cat *i18n.Catalog, out io.Writer) error {
	fs := flag.NewFlagSet("reproducao descendencia registar", flag.ContinueOnError)
	dbFlag := fs.String("db", "", cat.T("cli.flag.db"))
	clutchFlag := fs.String("ninhada", "", cat.T("cli.flag.ninhada"))
	ringsFlag := fs.String("anilhas", "", cat.T("cli.flag.anilhas"))
	hatchFlag := fs.String("nascimento", "", cat.T("cli.flag.nascimento"))
	sexFlag := fs.String("sexo", "", cat.T("cli.flag.sexo"))
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return errors.New(cat.T("cli.args.reproducao"))
	}
	if strings.TrimSpace(*clutchFlag) == "" {
		return errors.New(cat.T("cli.reproducao.clutch.required"))
	}
	if strings.TrimSpace(*ringsFlag) == "" {
		return errors.New(cat.T("cli.reproducao.rings.required"))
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
	clutch, err := findClutch(s, *clutchFlag, cat)
	if err != nil {
		return err
	}
	rings := strings.Split(*ringsFlag, ",")
	offspring, err := s.RegisterOffspring(clutch.ID, *hatchFlag,
		strings.ToUpper(strings.TrimSpace(*sexFlag)), rings)
	if err != nil {
		return storeError(cat, err)
	}
	fmt.Fprintf(out, cat.T("cli.reproducao.offspring.added"), len(offspring), clutch.ID)
	return nil
}

func reproducaoOffspringListCommand(args []string, cat *i18n.Catalog, out io.Writer) error {
	fs := flag.NewFlagSet("reproducao descendencia list", flag.ContinueOnError)
	dbFlag := fs.String("db", "", cat.T("cli.flag.db"))
	idFlag := fs.String("casal", "", cat.T("cli.flag.casal"))
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return errors.New(cat.T("cli.args.reproducao"))
	}
	if strings.TrimSpace(*idFlag) == "" {
		return errors.New(cat.T("cli.reproducao.pair.required"))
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
	pair, err := findBreedingPair(s, *idFlag, cat)
	if err != nil {
		return err
	}
	birds, err := s.Offspring(pair.ID)
	if err != nil {
		return err
	}
	fmt.Fprintf(out, cat.T("cli.reproducao.offspring.header"), pair.ID)
	for _, bird := range birds {
		fmt.Fprintf(out, cat.T("cli.reproducao.offspring.row"),
			bird.Ring, bird.Sex, bird.BirthDate)
	}
	if len(birds) == 0 {
		fmt.Fprint(out, cat.T("cli.reproducao.offspring.empty"))
	}
	fmt.Fprintf(out, cat.T("cli.reproducao.offspring.count"), len(birds))
	return nil
}

// reproducaoFertilityReportCommand prints a fertility summary built only from
// recorded clutches and hatched birds. Without --epoca it covers all seasons.
func reproducaoFertilityReportCommand(args []string, cat *i18n.Catalog, out io.Writer) error {
	fs := flag.NewFlagSet("reproducao relatorio fertilidade", flag.ContinueOnError)
	dbFlag := fs.String("db", "", cat.T("cli.flag.db"))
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
	s, err := store.Open(dbPath)
	if err != nil {
		return err
	}
	defer s.Close()

	seasonID := ""
	label := cat.T("cli.reproducao.relatorio.todas")
	if strings.TrimSpace(*seasonFlag) != "" {
		season, err := findSeason(s, *seasonFlag, cat)
		if err != nil {
			return err
		}
		seasonID, label = season.ID, season.Name
	}
	report, err := s.FertilityReport(seasonID)
	if err != nil {
		return storeError(cat, err)
	}

	fmt.Fprintf(out, cat.T("cli.reproducao.relatorio.header"), label)
	fmt.Fprintf(out, cat.T("cli.reproducao.relatorio.pairs"), report.Total.Pairs)
	fmt.Fprintf(out, cat.T("cli.reproducao.relatorio.clutches"), report.Total.Clutches)
	fmt.Fprintf(out, cat.T("cli.reproducao.relatorio.eggs"), report.Total.Eggs)
	fmt.Fprintf(out, cat.T("cli.reproducao.relatorio.hatched"), report.Total.Hatched)
	fmt.Fprintf(out, cat.T("cli.reproducao.relatorio.unhatched"), report.Total.Unhatched)
	fmt.Fprintf(out, cat.T("cli.reproducao.relatorio.rate"), report.Total.HatchRate)

	if seasonID == "" && len(report.Seasons) > 0 {
		fmt.Fprint(out, cat.T("cli.reproducao.relatorio.seasons.header"))
		for _, season := range report.Seasons {
			name := season.Name
			if name == "" {
				name = cat.T("cli.reproducao.relatorio.sem.epoca")
			}
			fmt.Fprintf(out, cat.T("cli.reproducao.relatorio.seasons.row"),
				name, season.Pairs, season.Clutches, season.Eggs, season.Hatched,
				season.HatchRate)
		}
	}
	if len(report.Pairs) == 0 {
		fmt.Fprint(out, cat.T("cli.reproducao.relatorio.empty"))
		return nil
	}
	fmt.Fprint(out, cat.T("cli.reproducao.relatorio.pairs.header"))
	for _, entry := range report.Pairs {
		pair, found, err := s.FindBreedingPair(entry.ID)
		if err != nil {
			return err
		}
		if !found {
			continue
		}
		cock, err := s.GetPigeon(pair.CockID)
		if err != nil {
			return err
		}
		hen, err := s.GetPigeon(pair.HenID)
		if err != nil {
			return err
		}
		fmt.Fprintf(out, cat.T("cli.reproducao.relatorio.pairs.row"),
			cock.Ring, hen.Ring, entry.Clutches, entry.Eggs, entry.Hatched,
			entry.HatchRate)
	}
	return nil
}

func findBreedingPair(s *store.Store, value string, cat *i18n.Catalog) (*store.BreedingPair, error) {
	pair, found, err := s.FindBreedingPair(value)
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, errors.New(cat.Tf("cli.reproducao.pair.missing", value))
	}
	return pair, nil
}

func findClutch(s *store.Store, value string, cat *i18n.Catalog) (*store.Clutch, error) {
	clutch, found, err := s.FindClutch(value)
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, errors.New(cat.Tf("cli.reproducao.clutch.missing", value))
	}
	return clutch, nil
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

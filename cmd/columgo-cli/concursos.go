// SPDX-License-Identifier: MIT

package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"

	"github.com/nasp2000/columgo/internal/core/units"
	"github.com/nasp2000/columgo/internal/i18n"
	"github.com/nasp2000/columgo/internal/service"
	"github.com/nasp2000/columgo/internal/store"
)

// concursosCommand dispatches the headless race commands. Inscriptions and
// arrivals are written through the same store API the window will use.
func concursosCommand(args []string, cat *i18n.Catalog, out io.Writer) error {
	if len(args) < 2 {
		return errors.New(cat.T("cli.args.concursos"))
	}
	switch args[0] {
	case "add":
		return concursosAddCommand(args[1:], cat, out)
	case "list":
		return concursosListCommand(args[1:], cat, out)
	case "inscrever":
		return concursosInscreverCommand(args[1:], cat, out)
	case "chegada":
		return concursosChegadaCommand(args[1:], cat, out)
	case "classifica":
		return concursosClassificaCommand(args[1:], cat, out)
	case "importar":
		return concursosImportarCommand(args[1:], cat, out)
	}
	return errors.New(cat.T("cli.args.concursos"))
}

func concursosAddCommand(args []string, cat *i18n.Catalog, out io.Writer) error {
	fs := flag.NewFlagSet("concursos add", flag.ContinueOnError)
	dbFlag := fs.String("db", "", cat.T("cli.flag.db"))
	nameFlag := fs.String("nome", "", cat.T("cli.flag.nome"))
	seasonFlag := fs.String("epoca", "", cat.T("cli.flag.epoca"))
	orgFlag := fs.String("organizacao", "", cat.T("cli.flag.organizacao"))
	categoryFlag := fs.String("categoria", "", cat.T("cli.flag.categoria"))
	releasePlaceFlag := fs.String("local-solta", "", cat.T("cli.flag.local.solta"))
	arrivalPlaceFlag := fs.String("local-chegada", "", cat.T("cli.flag.local.chegada"))
	releaseFlag := fs.String("hora-solta", "", cat.T("cli.flag.hora.solta"))
	distanceFlag := fs.String("distancia", "", cat.T("cli.flag.distancia"))
	kindFlag := fs.String("tipo", "", cat.T("cli.flag.tipo.concurso"))
	notesFlag := fs.String("notas", "", cat.T("cli.flag.notas"))
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return errors.New(cat.T("cli.args.concursos"))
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
	if strings.TrimSpace(*seasonFlag) != "" {
		season, err := findSeason(s, *seasonFlag, cat)
		if err != nil {
			return err
		}
		seasonID = season.ID
	}
	distance := 0.0
	if strings.TrimSpace(*distanceFlag) != "" {
		distance, err = units.ParseDistance(*distanceFlag)
		if err != nil {
			return errors.New(cat.Tf(store.KeyRaceDistanceInvalid, *distanceFlag))
		}
	}
	race, err := s.CreateRace(store.RaceInput{
		SeasonID: seasonID, Name: *nameFlag, Organisation: *orgFlag,
		Category: *categoryFlag, ReleasePlace: *releasePlaceFlag,
		ArrivalPlace: *arrivalPlaceFlag, ReleaseAt: *releaseFlag,
		DistanceM: distance, Kind: *kindFlag, Notes: *notesFlag,
	})
	if err != nil {
		return storeError(cat, err)
	}
	fmt.Fprintf(out, cat.T("cli.concursos.race.added"), race.Name, race.ID)
	return nil
}

func concursosListCommand(args []string, cat *i18n.Catalog, out io.Writer) error {
	fs := flag.NewFlagSet("concursos list", flag.ContinueOnError)
	dbFlag := fs.String("db", "", cat.T("cli.flag.db"))
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return errors.New(cat.T("cli.args.concursos"))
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
	races, err := s.Races()
	if err != nil {
		return err
	}
	fmt.Fprint(out, cat.T("cli.concursos.races.header"))
	for _, race := range races {
		fmt.Fprintf(out, cat.T("cli.concursos.races.row"),
			race.Name, race.Kind, race.Status, race.ID)
	}
	if len(races) == 0 {
		fmt.Fprint(out, cat.T("cli.concursos.races.empty"))
	}
	fmt.Fprintf(out, cat.T("cli.concursos.races.count"), len(races))
	return nil
}

// findRaceForCommand resolves a race id or reports the translated miss.
func findRaceForCommand(s *store.Store, value string, cat *i18n.Catalog) (*store.Race, error) {
	race, found, err := s.FindRace(value)
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, errors.New(cat.Tf("cli.concursos.race.missing", value))
	}
	return race, nil
}

func concursosInscreverCommand(args []string, cat *i18n.Catalog, out io.Writer) error {
	fs := flag.NewFlagSet("concursos inscrever", flag.ContinueOnError)
	dbFlag := fs.String("db", "", cat.T("cli.flag.db"))
	raceFlag := fs.String("concurso", "", cat.T("cli.flag.concurso"))
	ringFlag := fs.String("anilha", "", cat.T("cli.flag.anilha"))
	numberFlag := fs.String("numero", "", cat.T("cli.flag.numero"))
	notesFlag := fs.String("notas", "", cat.T("cli.flag.notas"))
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return errors.New(cat.T("cli.args.concursos"))
	}
	if strings.TrimSpace(*raceFlag) == "" {
		return errors.New(cat.T("cli.concursos.race.required"))
	}
	if strings.TrimSpace(*ringFlag) == "" {
		return errors.New(cat.T("cli.concursos.ring.required"))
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
	race, err := findRaceForCommand(s, *raceFlag, cat)
	if err != nil {
		return err
	}
	pigeon, err := s.GetPigeonByRing(*ringFlag)
	if err != nil {
		return storeError(cat, err)
	}
	entry, err := s.EnterRace(race.ID, store.RaceEntryInput{
		PigeonID: pigeon.ID, EntrantNo: *numberFlag, Notes: *notesFlag,
	})
	if err != nil {
		return storeError(cat, err)
	}
	fmt.Fprintf(out, cat.T("cli.concursos.entry.added"),
		entry.RingSnapshot, race.Name, entry.DistanceM, entry.ID)
	return nil
}

func concursosChegadaCommand(args []string, cat *i18n.Catalog, out io.Writer) error {
	fs := flag.NewFlagSet("concursos chegada", flag.ContinueOnError)
	dbFlag := fs.String("db", "", cat.T("cli.flag.db"))
	raceFlag := fs.String("concurso", "", cat.T("cli.flag.concurso"))
	ringFlag := fs.String("anilha", "", cat.T("cli.flag.anilha"))
	arrivalFlag := fs.String("hora", "", cat.T("cli.flag.hora.chegada"))
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return errors.New(cat.T("cli.args.concursos"))
	}
	if strings.TrimSpace(*raceFlag) == "" {
		return errors.New(cat.T("cli.concursos.race.required"))
	}
	if strings.TrimSpace(*ringFlag) == "" {
		return errors.New(cat.T("cli.concursos.ring.required"))
	}
	if strings.TrimSpace(*arrivalFlag) == "" {
		return errors.New(cat.T("cli.concursos.arrival.required"))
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
	race, err := findRaceForCommand(s, *raceFlag, cat)
	if err != nil {
		return err
	}
	pigeon, err := s.GetPigeonByRing(*ringFlag)
	if err != nil {
		return storeError(cat, err)
	}
	entry, found, err := s.FindRaceEntry(race.ID, pigeon.ID)
	if err != nil {
		return err
	}
	if !found {
		return errors.New(cat.Tf("cli.concursos.entry.missing", *ringFlag))
	}
	arrived, err := s.RecordArrival(entry.ID, *arrivalFlag)
	if err != nil {
		return storeError(cat, err)
	}
	fmt.Fprintf(out, cat.T("cli.concursos.arrival.recorded"),
		arrived.RingSnapshot, arrived.FlightS, arrived.SpeedMMin, arrived.Status)
	return nil
}

// concursosClassificaCommand lists the arrivals of one race under rules
// chosen on the command line, with neutral defaults for omitted flags.
func concursosClassificaCommand(args []string, cat *i18n.Catalog, out io.Writer) error {
	fs := flag.NewFlagSet("concursos classifica", flag.ContinueOnError)
	dbFlag := fs.String("db", "", cat.T("cli.flag.db"))
	raceFlag := fs.String("concurso", "", cat.T("cli.flag.concurso"))
	unitFlag := fs.String("unidade", "", cat.T("cli.flag.unidade"))
	roundingFlag := fs.String("arredondamento", "", cat.T("cli.flag.arredondamento"))
	tieFlag := fs.String("desempate", "", cat.T("cli.flag.desempate"))
	minimumFlag := fs.String("minimo", "", cat.T("cli.flag.minimo"))
	qualifyFlag := fs.String("apurados", "", cat.T("cli.flag.apurados"))
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return errors.New(cat.T("cli.args.concursos"))
	}
	if strings.TrimSpace(*raceFlag) == "" {
		return errors.New(cat.T("cli.concursos.race.required"))
	}
	profile, err := service.ParseClassificationProfile(*unitFlag, *roundingFlag,
		*tieFlag, *minimumFlag, *qualifyFlag)
	if err != nil {
		return storeError(cat, err)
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
	race, err := findRaceForCommand(s, *raceFlag, cat)
	if err != nil {
		return err
	}
	report, err := s.RaceClassification(race.ID, profile)
	if err != nil {
		return storeError(cat, err)
	}
	fmt.Fprintf(out, cat.T("cli.concursos.classification.header"), race.Name, profile.Unit)
	if report.Arrived == 0 {
		fmt.Fprint(out, cat.T("cli.concursos.classification.empty"))
		return nil
	}
	if report.Excluded > 0 {
		fmt.Fprintf(out, cat.T("cli.concursos.classification.excluded"), report.Excluded)
	}
	if !report.Valid {
		fmt.Fprintf(out, cat.T("cli.concursos.classification.below.minimum"), report.Minimum)
		return nil
	}
	fmt.Fprint(out, cat.T("cli.concursos.classification.ranks.header"))
	for _, rank := range report.Ranks {
		speed := fmt.Sprintf("%.*f %s", profile.RoundingDigits, rank.Speed, rank.Unit)
		fmt.Fprintf(out, cat.T("cli.concursos.classification.row"),
			rank.Position, rank.Ring, speed, rank.FlightS)
	}
	fmt.Fprintf(out, cat.T("cli.concursos.classification.count"), len(report.Ranks))
	if profile.QualifyTop > 0 && report.QualifiedCount > 0 {
		fmt.Fprintf(out, cat.T("cli.concursos.classification.qualified"), report.QualifiedCount)
	}
	return nil
}

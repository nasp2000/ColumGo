// SPDX-License-Identifier: MIT

package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/nasp2000/columgo/internal/service"
	"github.com/nasp2000/columgo/internal/store"
)

type selfTestStep struct {
	Name  string `json:"name"`
	OK    bool   `json:"ok"`
	Error string `json:"error,omitempty"`
}

// toolSelfTest exercises the data surface on a throwaway database: lofts,
// pigeons, parents, CSV, breeding, backup/restore and the navigation audit.
// It never reads or writes the user's database.
func (s *Server) toolSelfTest(context.Context, json.RawMessage) (any, error) {
	dir, err := os.MkdirTemp("", "columgo-selftest-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	db := filepath.Join(dir, "database", "columgo.sqlite")
	steps := make([]selfTestStep, 0, 8)
	add := func(name string, fn func() error) {
		step := selfTestStep{Name: name, OK: true}
		if err := fn(); err != nil {
			step.OK = false
			step.Error = err.Error()
		}
		steps = append(steps, step)
	}

	var loft *store.Loft
	var male, female, child *store.Pigeon
	add("loft", func() error {
		created, err := service.AddLoft(db, store.LoftInput{Name: "Smoke", Owner: "Test"})
		loft = created
		return err
	})
	add("pigeon", func() error {
		var err error
		male, err = service.AddPigeon(db, store.PigeonInput{
			LoftID: loft.ID, Ring: "POR 24 9000001", Name: "Macho", Sex: "M",
		})
		if err != nil {
			return err
		}
		female, err = service.AddPigeon(db, store.PigeonInput{
			LoftID: loft.ID, Ring: "POR 24 9000002", Name: "Fêmea", Sex: "F",
		})
		if err != nil {
			return err
		}
		child, err = service.AddPigeon(db, store.PigeonInput{
			LoftID: loft.ID, Ring: "POR 24 9000003", Name: "Filho", Sex: "?",
		})
		return err
	})
	add("parents", func() error {
		if err := service.SetPigeonParents(db, child.Ring, male.Ring, female.Ring); err != nil {
			return err
		}
		got, err := service.GetPigeon(db, child.Ring)
		if err != nil {
			return err
		}
		if got.SireID != male.ID || got.DamID != female.ID {
			return fmt.Errorf("parents = %q, %q", got.SireID, got.DamID)
		}
		return nil
	})
	add("csv", func() error {
		data, err := service.ExportPigeons(db)
		if err != nil {
			return err
		}
		result, err := service.ImportPigeons(filepath.Join(dir, "copy.sqlite"), data)
		if err != nil {
			return err
		}
		if result.Created != 3 {
			return fmt.Errorf("imported %d birds, want 3", result.Created)
		}
		return nil
	})
	add("breeding", func() error {
		pair, err := service.PlanBreedingPair(db, "2026", male.ID, female.ID)
		if err != nil {
			return err
		}
		if err := service.ActivateBreedingPair(db, pair.ID, "Ninho", "2026-03-01"); err != nil {
			return err
		}
		clutch, err := service.RecordClutch(db, pair.ID, 2, "2026-03-05", "")
		if err != nil {
			return err
		}
		if _, err := service.RegisterOffspring(db, clutch.ID, "2026-03-20",
			[]string{"POR 24 9000004", "POR 24 9000005"}); err != nil {
			return err
		}
		report, err := service.FertilityReport(db, "")
		if err != nil {
			return err
		}
		if report.Total.Hatched != 2 {
			return fmt.Errorf("hatched = %d, want 2", report.Total.Hatched)
		}
		return nil
	})
	add("backup", func() error {
		archive := filepath.Join(dir, "bundle.zip")
		if err := service.BackupBundle(db, archive); err != nil {
			return err
		}
		target := filepath.Join(dir, "restored", "database", "columgo.sqlite")
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		s, err := store.Open(target)
		if err != nil {
			return err
		}
		if err := s.Close(); err != nil {
			return err
		}
		if err := service.RestoreBundle(archive, target); err != nil {
			return err
		}
		birds, err := service.Pigeons(target, "9000003")
		if err != nil {
			return err
		}
		if len(birds) != 1 || birds[0].SireID == "" {
			return fmt.Errorf("restored bird = %+v", birds)
		}
		return nil
	})
	add("menu", func() error {
		if issues := auditNavigation(s.cat); len(issues) != 0 {
			return fmt.Errorf("navigation: %v", issues)
		}
		return nil
	})

	ok := true
	for _, step := range steps {
		if !step.OK {
			ok = false
		}
	}
	return struct {
		OK    bool           `json:"ok"`
		Steps []selfTestStep `json:"steps"`
	}{ok, steps}, nil
}

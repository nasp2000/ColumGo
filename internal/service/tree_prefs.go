// SPDX-License-Identifier: MIT

package service

import (
	"strconv"

	"github.com/nasp2000/columgo/internal/store"
)

// Settings keys used to pre-fill the family tree on the next start. They live
// in the database so the choice travels with a backup of the data folder.
const (
	TreeSettingRing        = "tree.subject"
	TreeSettingDirection   = "tree.direction"
	TreeSettingGenerations = "tree.generations"
)

// TreePrefs is the last family tree the user looked at.
type TreePrefs struct {
	Ring        string
	Direction   string
	Generations int
}

// LoadTreePrefs reads the stored selection. A fresh database returns zero
// values rather than an error, so the view can choose its own first subject.
func LoadTreePrefs(dbPath string) (TreePrefs, error) {
	s, err := store.Open(dbPath)
	if err != nil {
		return TreePrefs{}, err
	}
	defer s.Close()
	ring, err := s.GetSetting(TreeSettingRing)
	if err != nil {
		return TreePrefs{}, err
	}
	direction, err := s.GetSetting(TreeSettingDirection)
	if err != nil {
		return TreePrefs{}, err
	}
	rawGenerations, err := s.GetSetting(TreeSettingGenerations)
	if err != nil {
		return TreePrefs{}, err
	}
	prefs := TreePrefs{Ring: ring, Direction: direction}
	if rawGenerations != "" {
		prefs.Generations, _ = strconv.Atoi(rawGenerations)
	}
	return prefs, nil
}

// SaveTreePrefs records the current selection. Empty or unknown values are
// stored as they are; the view sanitises them before loading the tree.
func SaveTreePrefs(dbPath string, prefs TreePrefs) error {
	s, err := store.Open(dbPath)
	if err != nil {
		return err
	}
	defer s.Close()
	if err := s.SetSetting(TreeSettingRing, prefs.Ring); err != nil {
		return err
	}
	if err := s.SetSetting(TreeSettingDirection, prefs.Direction); err != nil {
		return err
	}
	return s.SetSetting(TreeSettingGenerations, strconv.Itoa(prefs.Generations))
}

// SPDX-License-Identifier: MIT

package service

import (
	"strings"

	"github.com/nasp2000/columgo/internal/store"
)

// SaleLineSetting stores the optional custom sale/auction line printed on
// documents. Empty means no line is printed.
const SaleLineSetting = "documents.sale_line"

func LoadSaleLine(dbPath string) (string, error) {
	s, err := store.Open(dbPath)
	if err != nil {
		return "", err
	}
	defer s.Close()
	line, err := s.GetSetting(SaleLineSetting)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(line), nil
}

func SaveSaleLine(dbPath, line string) error {
	s, err := store.Open(dbPath)
	if err != nil {
		return err
	}
	defer s.Close()
	return s.SetSetting(SaleLineSetting, strings.Join(strings.Fields(line), " "))
}

func saleLine(s *store.Store) string {
	line, err := s.GetSetting(SaleLineSetting)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(line)
}

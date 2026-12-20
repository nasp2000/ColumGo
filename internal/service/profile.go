// SPDX-License-Identifier: MIT

package service

import (
	"bytes"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"os"
	"path/filepath"
	"strings"

	"github.com/nasp2000/columgo/internal/core/photo"
	"github.com/nasp2000/columgo/internal/store"
)

const (
	profileNameKey     = "profile.loft_name"
	profileContactsKey = "profile.loft_contacts"
	profileLogoFile    = "loft-logo"
	maxLogoBytes       = 1 << 20
)

// LoftProfile is the repeated header of printed documents.
type LoftProfile struct {
	Name     string
	Contacts string
	Logo     image.Image
}

func readProfile(s *store.Store, dbPath string) LoftProfile {
	p := LoftProfile{}
	if v, err := s.GetSetting(profileNameKey); err == nil {
		p.Name = strings.TrimSpace(v)
	}
	if v, err := s.GetSetting(profileContactsKey); err == nil {
		p.Contacts = strings.TrimSpace(v)
	}
	path := filepath.Join(mediaDir(dbPath), profileLogoFile)
	if info, err := os.Stat(path); err == nil && !info.IsDir() && info.Size() > 0 && info.Size() <= maxLogoBytes {
		if data, err := os.ReadFile(path); err == nil {
			img, _, err := image.Decode(bytes.NewReader(data))
			if err == nil {
				p.Logo = img
			}
		}
	}
	return p
}

func LoadLoftProfile(dbPath string) (LoftProfile, error) {
	s, err := store.Open(dbPath)
	if err != nil {
		return LoftProfile{}, err
	}
	defer s.Close()
	return readProfile(s, dbPath), nil
}

func SaveLoftProfile(dbPath, name, contacts string) error {
	s, err := store.Open(dbPath)
	if err != nil {
		return err
	}
	defer s.Close()
	if err := s.SetSetting(profileNameKey, strings.TrimSpace(name)); err != nil {
		return err
	}
	return s.SetSetting(profileContactsKey, strings.TrimSpace(contacts))
}

func ImportLoftLogo(dbPath, name string, data []byte) error {
	if len(data) == 0 || len(data) > maxLogoBytes {
		return &store.Error{Key: store.KeyProfileLogoTooLarge}
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || (format != "png" && format != "jpeg") || !photo.ValidImportDimensions(cfg.Width, cfg.Height) {
		return &store.Error{Key: store.KeyProfileLogoInvalid}
	}
	dir := mediaDir(dbPath)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, profileLogoFile), data, 0o600)
}

func RemoveLoftLogo(dbPath string) error {
	err := os.Remove(filepath.Join(mediaDir(dbPath), profileLogoFile))
	if os.IsNotExist(err) {
		return nil
	}
	return err
}

// SPDX-License-Identifier: MIT

package service

import (
	"image"
	"os"
	"strings"

	"github.com/nasp2000/columgo/internal/core/photo"
	"github.com/nasp2000/columgo/internal/store"
)

// ScaledPhotoByID loads one current photo and returns an on-screen copy no
// larger than maxSide, so a gallery never keeps full print masters in memory.
func ScaledPhotoByID(dbPath, photoID string, maxSide int) image.Image {
	if maxSide <= 0 {
		return PhotoImageByID(dbPath, photoID)
	}
	s, err := store.Open(dbPath)
	if err != nil {
		return nil
	}
	defer s.Close()
	img := PhotoImage(s, photoID)
	if img == nil {
		return nil
	}
	return photo.Resize(img, maxSide)
}

// Gallery photo kinds. Only pigeon photos open a pedigree when clicked.
const (
	GalleryPigeon  = "pigeon"
	GalleryContact = "contact"
)

// GalleryPhoto is one current photo in the database, with metadata only so a
// large gallery does not load every image into memory at once.
type GalleryPhoto struct {
	PhotoID string
	Kind    string
	Ring    string
	Name    string
}

// PhotoGallery lists the current photos of pigeons and contacts in a stable
// order (pigeons by ring, contacts by name). Missing or empty files are skipped
// so the slideshow never lands on a broken entry.
func PhotoGallery(dbPath string) ([]GalleryPhoto, error) {
	s, err := store.Open(dbPath)
	if err != nil {
		return nil, err
	}
	defer s.Close()
	birds, err := s.ListPigeons(store.PigeonFilter{})
	if err != nil {
		return nil, err
	}
	contacts, err := s.AllContacts()
	if err != nil {
		return nil, err
	}
	photos := make([]GalleryPhoto, 0)
	seen := map[string]bool{}
	add := func(photoID, kind, ring, name string) {
		if strings.TrimSpace(photoID) == "" || seen[photoID] {
			return
		}
		attachment, err := s.GetAttachment(photoID)
		if err != nil || attachment == nil {
			return
		}
		path := s.AttachmentPath(attachment)
		if path == "" {
			return
		}
		info, err := os.Stat(path)
		if err != nil || info.IsDir() || info.Size() == 0 {
			return
		}
		seen[photoID] = true
		photos = append(photos, GalleryPhoto{PhotoID: photoID, Kind: kind, Ring: ring, Name: name})
	}
	for _, bird := range birds {
		add(bird.PhotoID, GalleryPigeon, bird.Ring, bird.Name)
	}
	for _, contact := range contacts {
		add(contact.PhotoID, GalleryContact, "", contact.Name)
	}
	return photos, nil
}

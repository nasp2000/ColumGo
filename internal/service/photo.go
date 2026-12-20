// SPDX-License-Identifier: MIT

package service

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	_ "image/png" // register PNG for image.Decode
	"io"
	"os"
	"strconv"

	"github.com/nasp2000/columgo/internal/core/photo"
	"github.com/nasp2000/columgo/internal/store"
)

// PhotoImport describes what was stored after importing a bird's photo. The
// byte counts make the size reduction observable to callers and tests.
type PhotoImport struct {
	Attachment  *store.Attachment
	Width       int
	Height      int
	InputBytes  int
	OutputBytes int
}

// ImportPigeonPhoto decodes, resizes and compresses an image before attaching
// it to the pigeon named by ring. Oversized and non-image inputs are rejected
// with the existing neutral store keys, so GUI and CLI share one rule.
func ImportPigeonPhoto(dbPath, ring, name string, data []byte) (*PhotoImport, error) {
	encoded, resized, inputBytes, err := preparePhoto(name, data)
	if err != nil {
		return nil, err
	}
	s, err := store.Open(dbPath)
	if err != nil {
		return nil, err
	}
	defer s.Close()
	bird, err := s.GetPigeonByRing(ring)
	if err != nil {
		return nil, err
	}
	attachment, err := s.AddPigeonPhoto(bird.ID, store.AddAttachmentInput{
		EntityType:   store.AttachmentPigeon,
		EntityID:     bird.ID,
		OriginalName: name,
		MIME:         "image/jpeg",
		Data:         encoded,
	})
	if err != nil {
		return nil, err
	}
	return &PhotoImport{
		Attachment:  attachment,
		Width:       resized.X,
		Height:      resized.Y,
		InputBytes:  inputBytes,
		OutputBytes: len(encoded),
	}, nil
}

// ImportContactPhoto stores a photo for a fancier's contact card. It shares the
// same decode, resize and compression rules as the bird photo.
func ImportContactPhoto(dbPath, contactID, name string, data []byte) (*PhotoImport, error) {
	encoded, resized, inputBytes, err := preparePhoto(name, data)
	if err != nil {
		return nil, err
	}
	s, err := store.Open(dbPath)
	if err != nil {
		return nil, err
	}
	defer s.Close()
	attachment, err := s.AddContactPhoto(contactID, store.AddAttachmentInput{
		EntityType:   store.AttachmentContact,
		EntityID:     contactID,
		OriginalName: name,
		MIME:         "image/jpeg",
		Data:         encoded,
	})
	if err != nil {
		return nil, err
	}
	return &PhotoImport{
		Attachment:  attachment,
		Width:       resized.X,
		Height:      resized.Y,
		InputBytes:  inputBytes,
		OutputBytes: len(encoded),
	}, nil
}

// preparePhoto validates and normalises the bytes once, so both import paths
// accept exactly the same files and produce the same JPEG.
func preparePhoto(name string, data []byte) ([]byte, image.Point, int, error) {
	if name == "" {
		return nil, image.Point{}, 0, &store.Error{Key: store.KeyAttachmentName}
	}
	if len(data) == 0 {
		return nil, image.Point{}, 0, &store.Error{Key: store.KeyAttachmentEmpty, Value: name}
	}
	if len(data) > store.MaxAttachmentBytes {
		return nil, image.Point{}, 0, &store.Error{Key: store.KeyAttachmentLarge, Value: strconv.Itoa(len(data))}
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, image.Point{}, 0, &store.Error{Key: store.KeyPhotoNotImage, Value: name, Cause: err}
	}
	if !photo.ValidImportDimensions(cfg.Width, cfg.Height) {
		dims := strconv.Itoa(cfg.Width) + "x" + strconv.Itoa(cfg.Height)
		return nil, image.Point{}, 0, &store.Error{Key: store.KeyPhotoTooLarge, Value: dims}
	}
	decoded, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, image.Point{}, 0, &store.Error{Key: store.KeyPhotoNotImage, Value: name, Cause: err}
	}
	resized := photo.Resize(decoded, photo.TargetSide)
	if resized == nil {
		return nil, image.Point{}, 0, &store.Error{Key: store.KeyPhotoNotImage, Value: name}
	}

	// The PDF draws a square JPEG-derived image onto white; flattening here
	// keeps transparent PNG input from turning dark at the edges.
	flat := image.NewRGBA(resized.Bounds())
	draw.Draw(flat, flat.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
	draw.Draw(flat, flat.Bounds(), resized, image.Point{}, draw.Over)

	var encoded bytes.Buffer
	if err := jpeg.Encode(&encoded, flat, &jpeg.Options{Quality: photo.JPEGQuality}); err != nil {
		return nil, image.Point{}, 0, &store.Error{Key: store.KeyPhotoNotImage, Value: name, Cause: err}
	}
	return encoded.Bytes(), resized.Bounds().Size(), len(data), nil
}

// PhotoImage decodes the attachment linked to a pigeon. A missing, unreadable
// or non-image attachment is skipped so a legacy row never blocks a document.
func PhotoImage(s *store.Store, photoID string) image.Image {
	if s == nil || photoID == "" {
		return nil
	}
	attachment, err := s.GetAttachment(photoID)
	if err != nil {
		return nil
	}
	data, err := readStoredPhoto(s, attachment)
	if err != nil {
		return nil
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil
	}

	// The PDF renderer re-encodes the image as PNG. A decoded JPEG has a
	// YCbCr colour model, which Go's PNG writer stores at 16 bits per channel
	// and the PDF image reader rejects. An RGBA copy stays at 8 bits.
	if rgba, ok := img.(*image.RGBA); ok {
		return rgba
	}
	rgba := image.NewRGBA(img.Bounds())
	draw.Draw(rgba, rgba.Bounds(), img, img.Bounds().Min, draw.Src)
	return rgba
}

// PhotoBytesByID reads the stored bytes for each photo id, opening the store
// once. Missing or unreadable photos are skipped so a broken row never blocks
// the list. Callers can hand the bytes to an image resource without decoding
// and re-encoding every photo on the window goroutine.
func PhotoBytesByID(dbPath string, photoIDs []string) map[string][]byte {
	out := map[string][]byte{}
	if len(photoIDs) == 0 {
		return out
	}
	s, err := store.Open(dbPath)
	if err != nil {
		return out
	}
	defer s.Close()
	for _, id := range photoIDs {
		if id == "" {
			continue
		}
		if _, seen := out[id]; seen {
			continue
		}
		attachment, err := s.GetAttachment(id)
		if err != nil {
			continue
		}
		data, err := readStoredPhoto(s, attachment)
		if err != nil {
			continue
		}
		out[id] = data
	}
	return out
}

// readStoredPhoto caps reads even if a damaged or tampered attachment row
// claims a larger size, so previewing a document cannot exhaust memory.
func readStoredPhoto(s *store.Store, attachment *store.Attachment) ([]byte, error) {
	f, err := os.Open(s.AttachmentPath(attachment))
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, store.MaxAttachmentBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > store.MaxAttachmentBytes {
		return nil, &store.Error{Key: store.KeyAttachmentLarge, Value: attachment.OriginalName}
	}
	return data, nil
}

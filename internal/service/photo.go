// SPDX-License-Identifier: MIT

package service

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	_ "image/png" // register PNG for image.Decode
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
	if name == "" {
		return nil, &store.Error{Key: store.KeyAttachmentName}
	}
	if len(data) == 0 {
		return nil, &store.Error{Key: store.KeyAttachmentEmpty, Value: name}
	}
	if len(data) > store.MaxAttachmentBytes {
		return nil, &store.Error{Key: store.KeyAttachmentLarge, Value: strconv.Itoa(len(data))}
	}
	decoded, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, &store.Error{Key: store.KeyPhotoNotImage, Value: name, Cause: err}
	}
	resized := photo.Resize(decoded, photo.TargetSide)
	if resized == nil {
		return nil, &store.Error{Key: store.KeyPhotoNotImage, Value: name}
	}

	// The PDF draws a square JPEG-derived image onto white; flattening here
	// keeps transparent PNG input from turning dark at the edges.
	flat := image.NewRGBA(resized.Bounds())
	draw.Draw(flat, flat.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
	draw.Draw(flat, flat.Bounds(), resized, image.Point{}, draw.Over)

	var encoded bytes.Buffer
	if err := jpeg.Encode(&encoded, flat, &jpeg.Options{Quality: photo.JPEGQuality}); err != nil {
		return nil, &store.Error{Key: store.KeyPhotoNotImage, Value: name, Cause: err}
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
		Data:         encoded.Bytes(),
	})
	if err != nil {
		return nil, err
	}
	return &PhotoImport{
		Attachment:  attachment,
		Width:       resized.Bounds().Dx(),
		Height:      resized.Bounds().Dy(),
		InputBytes:  len(data),
		OutputBytes: encoded.Len(),
	}, nil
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
	data, err := os.ReadFile(s.AttachmentPath(attachment))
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
	rgba := image.NewRGBA(img.Bounds())
	draw.Draw(rgba, rgba.Bounds(), img, img.Bounds().Min, draw.Src)
	return rgba
}

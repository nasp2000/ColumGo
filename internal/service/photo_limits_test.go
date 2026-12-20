// SPDX-License-Identifier: MIT

package service

import (
	"encoding/binary"
	"hash/crc32"
	"testing"

	"github.com/nasp2000/columgo/internal/store"
)

// hugePNGHeader builds only the PNG signature and IHDR chunk with attacker
// chosen dimensions. DecodeConfig reads it without allocating pixel data.
func hugePNGHeader(width, height uint32) []byte {
	png := append([]byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a}, 0, 0, 0, 13)
	chunk := append([]byte("IHDR"), 0, 0, 0, 0, 0, 0, 0, 0, 8, 2, 0, 0, 0)
	binary.BigEndian.PutUint32(chunk[4:8], width)
	binary.BigEndian.PutUint32(chunk[8:12], height)
	// Rebuild the 13-byte payload + type for the CRC.
	crc := crc32.ChecksumIEEE(append([]byte("IHDR"), chunk[4:]...))
	var sum [4]byte
	binary.BigEndian.PutUint32(sum[:], crc)
	return append(append(png, chunk...), sum[:]...)
}

// Invalid case: a tiny PNG header claiming 50,000 x 50,000 is rejected from
// its header before image.Decode allocates the bitmap.
func TestImportPhotoRejectsHugeDimensions(t *testing.T) {
	db, ring, _ := photoFixture(t)
	err := importError(t, db, ring, "bomba.png", hugePNGHeader(50000, 50000))
	if got := errorKey(err); got != store.KeyPhotoTooLarge {
		t.Fatalf("error = %v, want %s", err, store.KeyPhotoTooLarge)
	}
}

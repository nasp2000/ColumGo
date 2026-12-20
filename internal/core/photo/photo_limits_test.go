// SPDX-License-Identifier: MIT

package photo

import "testing"

// Typical case: a normal camera photo is accepted. Limit case: the maximum
// side and 40 MP budget are inclusive, while one pixel over either is refused.
// Invalid case: zero and negative dimensions are rejected.
func TestValidImportDimensions(t *testing.T) {
	if !ValidImportDimensions(4000, 3000) {
		t.Fatal("normal camera dimensions rejected")
	}
	if !ValidImportDimensions(MaxImportSide, int(MaxImportPixels/MaxImportSide)) {
		t.Fatal("limit dimensions rejected")
	}
	if ValidImportDimensions(MaxImportSide, int(MaxImportPixels/MaxImportSide)+1) ||
		ValidImportDimensions(MaxImportSide+1, 1) {
		t.Fatal("oversized dimensions accepted")
	}
	if ValidImportDimensions(0, 10) || ValidImportDimensions(10, -1) {
		t.Fatal("degenerate dimensions accepted")
	}
}

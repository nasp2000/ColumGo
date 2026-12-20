// SPDX-License-Identifier: MIT

package store

import (
	"strings"
	"testing"
)

// FuzzParseCSV keeps malformed CSV, quotes and huge columns from panicking or
// returning a nil sheet with a nil error.
func FuzzParseCSV(f *testing.F) {
	f.Add("ring,name,sex\nPOR 24 1234567,Alcance,M\n")
	f.Add("")
	f.Add("\"unterminated,,\n")
	f.Add("a,b,c\n1,2,3,4,5\n")
	f.Fuzz(func(t *testing.T, raw string) {
		sheet, err := ParseCSV(strings.NewReader(raw))
		if err != nil {
			return
		}
		if sheet == nil {
			t.Fatal("nil sheet without an error")
		}
		_ = SuggestMapping(sheet.Header)
	})
}

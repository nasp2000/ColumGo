// SPDX-License-Identifier: MIT

package dates

import (
	"testing"
	"time"
)

func TestParsePrecision(t *testing.T) {
	tests := []struct {
		in   string
		want Precision
		out  string
	}{
		{"2024", YearOnly, "2024"},
		{"2024-05", MonthOnly, "05/2024"},
		{"2024-05-12", Day, "12/05/2024"},
		{"2024-05-12T10:30:00Z", Day, "12/05/2024"},
	}
	for _, tc := range tests {
		got, p, err := Parse(tc.in)
		if err != nil {
			t.Fatalf("Parse(%q): %v", tc.in, err)
		}
		if p != tc.want {
			t.Fatalf("Parse(%q) precision = %v, want %v", tc.in, p, tc.want)
		}
		if out := Format(got, p); out != tc.out {
			t.Fatalf("Format(%q) = %q, want %q", tc.in, out, tc.out)
		}
	}
}

func TestParseInvalid(t *testing.T) {
	for _, in := range []string{"", "12/05/2024", "2024-13", "abc"} {
		if _, _, err := Parse(in); err == nil {
			t.Fatalf("Parse(%q) should fail", in)
		}
	}
}

func TestFormatUnknown(t *testing.T) {
	if got := Format(time.Time{}, Unknown); got != "" {
		t.Fatalf("Format(unknown) = %q", got)
	}
}

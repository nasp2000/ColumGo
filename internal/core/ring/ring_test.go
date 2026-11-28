// SPDX-License-Identifier: MIT

package ring

import "testing"

func TestParse(t *testing.T) {
	tests := []struct {
		in      string
		country string
		year    int
		series  string
		number  string
		wantErr bool
	}{
		{in: "POR 24 1234567", country: "POR", year: 2024, number: "1234567"},
		{in: "POR24 1234567", country: "POR", year: 2024, number: "1234567"},
		{in: "POR-24-1234567", country: "POR", year: 2024, number: "1234567"},
		{in: "POR 2024 1234567", country: "POR", year: 2024, number: "1234567"},
		{in: "1234567/24", year: 2024, number: "1234567"},
		{in: "B 24 123456", year: 2024, series: "B", number: "123456"},
		{in: "24 1234567", year: 2024, number: "1234567"},
		{in: "", wantErr: true},
		{in: "POR", wantErr: true},
	}
	for _, tc := range tests {
		t.Run(tc.in, func(t *testing.T) {
			got, err := Parse(tc.in)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("Parse(%q) = %+v, want error", tc.in, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("Parse(%q) error: %v", tc.in, err)
			}
			if got.Country != tc.country || got.Year != tc.year || got.Series != tc.series || got.Number != tc.number {
				t.Fatalf("Parse(%q) = %+v, want country=%q year=%d series=%q number=%q",
					tc.in, got, tc.country, tc.year, tc.series, tc.number)
			}
		})
	}
}

func TestShortAndString(t *testing.T) {
	r, err := Parse("POR 2024 1234567")
	if err != nil {
		t.Fatal(err)
	}
	if got := r.Short(); got != "1234567/24" {
		t.Fatalf("Short = %q", got)
	}
	if got := r.String(); got != "POR 2024 1234567" {
		t.Fatalf("String = %q", got)
	}
	if err := r.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
}

func TestValidateRejectsShortNumber(t *testing.T) {
	r := Ring{Country: "POR", Year: 2024, Number: "12"}
	if err := r.Validate(); err == nil {
		t.Fatal("expected an error for a short number")
	}
}

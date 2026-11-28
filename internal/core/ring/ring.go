// SPDX-License-Identifier: MIT

// Package ring parses and formats pigeon ring numbers.
//
// A ring is kept as separate parts (country, year, series, number) so that
// searches, validation and printing do not depend on one free-text format.
package ring

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"unicode"
)

// ErrInvalid is returned when a ring cannot be understood.
var ErrInvalid = errors.New("ring: invalid ring number")

// Ring is the parsed form of a ring number.
type Ring struct {
	Country string // optional ISO-like three letter code, e.g. "POR"
	Year    int    // four digit year, zero when unknown
	Series  string // optional series letter(s), e.g. "B"
	Number  string // the numeric part, kept as text to preserve zeros
}

// Parse reads the usual written forms of a racing pigeon ring.
//
// Accepted: "POR 24 1234567", "POR24 1234567", "POR-24-1234567",
// "POR 2024 1234567", "1234567/24", "B 24 123456" and "24 1234567".
func Parse(s string) (Ring, error) {
	var r Ring
	raw := strings.TrimSpace(s)
	if raw == "" {
		return r, ErrInvalid
	}

	// "number/year" is common on certificates.
	if i := strings.LastIndex(raw, "/"); i > 0 && i < len(raw)-1 {
		left := strings.TrimSpace(raw[:i])
		right := strings.TrimSpace(raw[i+1:])
		if year, ok := parseYear(right); ok {
			r.Year = year
			r.Number = digitsOnly(left)
			if r.Number == "" {
				return r, ErrInvalid
			}
			return r, nil
		}
	}

	s = strings.ToUpper(raw)
	s = strings.NewReplacer("-", " ", "_", " ", "/", " ").Replace(s)
	tokens := splitLettersAndDigits(s)
	if len(tokens) == 0 {
		return r, ErrInvalid
	}

	for _, tok := range tokens {
		switch {
		case isLetters(tok):
			if r.Country == "" && len(tok) >= 2 && len(tok) <= 3 && len(tokens) > 1 {
				r.Country = tok
				continue
			}
			if r.Series == "" {
				r.Series = tok
				continue
			}
		case isDigits(tok):
			if year, ok := parseYear(tok); ok && r.Year == 0 && len(tok) <= 4 {
				r.Year = year
				continue
			}
			if r.Number == "" {
				if len(tok) >= 4 {
					r.Number = tok
					continue
				}
			}
			if r.Number == "" && len(tok) > 0 {
				r.Number = tok
			}
		}
	}
	if r.Number == "" {
		return r, ErrInvalid
	}
	return r, nil
}

// String renders the ring in a stable, human readable form.
func (r Ring) String() string {
	parts := make([]string, 0, 4)
	if r.Country != "" {
		parts = append(parts, r.Country)
	}
	if r.Year != 0 {
		parts = append(parts, strconv.Itoa(r.Year))
	}
	if r.Series != "" {
		parts = append(parts, r.Series)
	}
	parts = append(parts, r.Number)
	return strings.Join(parts, " ")
}

// Short renders the compact certificate form, e.g. "1234567/24".
func (r Ring) Short() string {
	if r.Year == 0 {
		return r.Number
	}
	return fmt.Sprintf("%s/%02d", r.Number, r.Year%100)
}

// Validate rejects a ring built by hand with missing parts.
func (r Ring) Validate() error {
	if r.Number == "" {
		return fmt.Errorf("%w: number is empty", ErrInvalid)
	}
	if len(r.Number) < 3 {
		return fmt.Errorf("%w: number is too short", ErrInvalid)
	}
	if r.Country != "" && len(r.Country) > 3 {
		return fmt.Errorf("%w: country code is too long", ErrInvalid)
	}
	return nil
}

func parseYear(tok string) (int, bool) {
	if !isDigits(tok) {
		return 0, false
	}
	switch len(tok) {
	case 2:
		y, err := strconv.Atoi(tok)
		if err != nil {
			return 0, false
		}
		return 2000 + y, true
	case 4:
		y, err := strconv.Atoi(tok)
		if err != nil || y < 1900 || y > 2100 {
			return 0, false
		}
		return y, true
	default:
		return 0, false
	}
}

func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, c := range s {
		if !unicode.IsDigit(c) {
			return false
		}
	}
	return true
}

func isLetters(s string) bool {
	if s == "" {
		return false
	}
	for _, c := range s {
		if !unicode.IsLetter(c) {
			return false
		}
	}
	return true
}

func digitsOnly(s string) string {
	var b strings.Builder
	for _, c := range s {
		if unicode.IsDigit(c) {
			b.WriteRune(c)
		}
	}
	return b.String()
}

// splitLettersAndDigits separates runs such as "POR24" into "POR" and "24".
func splitLettersAndDigits(s string) []string {
	var out []string
	var cur []rune
	curDigit := false
	flush := func() {
		if len(cur) > 0 {
			out = append(out, string(cur))
			cur = cur[:0]
		}
	}
	for _, c := range s {
		switch {
		case unicode.IsSpace(c):
			flush()
		case unicode.IsLetter(c):
			if len(cur) > 0 && curDigit {
				flush()
			}
			cur = append(cur, c)
			curDigit = false
		case unicode.IsDigit(c):
			if len(cur) > 0 && !curDigit {
				flush()
			}
			cur = append(cur, c)
			curDigit = true
		default:
			flush()
		}
	}
	flush()
	return out
}

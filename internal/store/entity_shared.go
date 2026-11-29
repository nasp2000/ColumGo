// SPDX-License-Identifier: MIT

package store

import (
	"strings"
	"time"

	"github.com/google/uuid"
)

// newID makes an application-generated identifier. Database rows are never
// keyed by the ring, which is data and can be corrected.
func newID() string { return uuid.NewString() }

func nowStamp() string { return Timestamp(time.Now()) }

func stamp(s string) time.Time {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return time.Time{}
	}
	return t
}

// nullableText turns an empty optional link into SQL NULL. An empty string
// would be a value and fail a foreign key check.
func nullableText(value string) any {
	if strings.TrimSpace(value) == "" {
		return nil
	}
	return value
}

// required trims a value and turns an empty one into a catalogue-keyed error.
func required(value, key string) (string, error) {
	v := strings.TrimSpace(value)
	if v == "" {
		return "", invalid(key, value)
	}
	return v, nil
}

// exists reports whether a row with id lives in table.
func (s *Store) exists(table, id string) (bool, error) {
	var n int
	err := s.db.QueryRow("SELECT count(*) FROM "+table+" WHERE id = ?", id).Scan(&n)
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

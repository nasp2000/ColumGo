// SPDX-License-Identifier: MIT

// Package units holds the canonical quantities used by the domain.
//
// Distances are stored in metres, speeds in metres per minute and durations
// as time.Duration. Conversion happens only when a value is presented.
package units

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

var (
	// ErrNegativeDistance is returned when a distance below zero is given.
	ErrNegativeDistance = errors.New("units: distance must not be negative")
	// ErrZeroDuration is returned when a flight time of zero or less is given.
	ErrZeroDuration = errors.New("units: flight time must be greater than zero")
	// ErrNotFinite is returned when a value is NaN or infinite.
	ErrNotFinite = errors.New("units: value must be finite")
)

// SpeedMPerMin returns the speed in metres per minute for a flight.
func SpeedMPerMin(distanceM float64, flight time.Duration) (float64, error) {
	if math.IsNaN(distanceM) || math.IsInf(distanceM, 0) || math.IsNaN(float64(flight)) {
		return 0, ErrNotFinite
	}
	if distanceM < 0 {
		return 0, ErrNegativeDistance
	}
	if flight <= 0 {
		return 0, ErrZeroDuration
	}
	return distanceM / flight.Minutes(), nil
}

// KMH converts a speed in metres per minute to kilometres per hour.
func KMH(mPerMin float64) float64 { return mPerMin * 60 / 1000 }

// MPH converts a speed in metres per minute to miles per hour.
func MPH(mPerMin float64) float64 { return mPerMin * 60 / 1609.344 }

// ParseDistance reads a distance written by a person and returns metres.
//
// Accepted forms: "740", "740 m", "740km", "740,5 km", "1 200 m" and
// "1.200,5 m". A bare number is read as metres. A period is treated as a
// thousands separator when a comma is also present.
func ParseDistance(s string) (float64, error) {
	orig := s
	s = strings.ToLower(strings.TrimSpace(s))
	if s == "" {
		return 0, fmt.Errorf("units: empty distance")
	}
	unit := 1.0 // metres
	switch {
	case strings.HasSuffix(s, "km"):
		unit = 1000
		s = strings.TrimSpace(strings.TrimSuffix(s, "km"))
	case strings.HasSuffix(s, "m"):
		s = strings.TrimSpace(strings.TrimSuffix(s, "m"))
	}
	s = strings.ReplaceAll(s, " ", "")
	if strings.Contains(s, ",") {
		s = strings.ReplaceAll(s, ".", "")
		s = strings.ReplaceAll(s, ",", ".")
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0, fmt.Errorf("units: cannot parse distance %q: %w", orig, err)
	}
	if v < 0 {
		return 0, ErrNegativeDistance
	}
	return v * unit, nil
}

// FormatSpeed renders a speed for display with the requested unit.
func FormatSpeed(mPerMin float64, unit string) string {
	switch strings.ToLower(unit) {
	case "kmh", "km/h":
		return fmt.Sprintf("%.2f km/h", KMH(mPerMin))
	case "mph":
		return fmt.Sprintf("%.2f mph", MPH(mPerMin))
	default:
		return fmt.Sprintf("%.2f m/min", mPerMin)
	}
}

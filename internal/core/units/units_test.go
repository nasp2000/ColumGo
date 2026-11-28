// SPDX-License-Identifier: MIT

package units

import (
	"errors"
	"math"
	"testing"
	"time"
)

func TestSpeedMPerMin(t *testing.T) {
	tests := []struct {
		name     string
		distance float64
		flight   time.Duration
		want     float64
		wantErr  error
	}{
		{"typical race", 740_000, 12*time.Hour + 20*time.Minute, 1000, nil},
		{"short training", 50_000, 50 * time.Minute, 1000, nil},
		{"exact hour", 120_000, time.Hour, 2000, nil},
		{"zero distance", 0, time.Hour, 0, nil},
		{"negative distance", -1, time.Hour, 0, ErrNegativeDistance},
		{"zero flight", 1000, 0, 0, ErrZeroDuration},
		{"NaN distance", math.NaN(), time.Hour, 0, ErrNotFinite},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := SpeedMPerMin(tc.distance, tc.flight)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("error = %v, want %v", err, tc.wantErr)
			}
			if tc.wantErr == nil && math.Abs(got-tc.want) > 0.001 {
				t.Fatalf("speed = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestParseDistance(t *testing.T) {
	tests := []struct {
		in      string
		want    float64
		wantErr bool
	}{
		{"740", 740, false},
		{"740 m", 740, false},
		{"740km", 740_000, false},
		{"740,5 km", 740_500, false},
		{"1 200 m", 1200, false},
		{"1.200,5 m", 1200.5, false},
		{"", 0, true},
		{"abc", 0, true},
		{"-5 km", 0, true},
	}
	for _, tc := range tests {
		got, err := ParseDistance(tc.in)
		if tc.wantErr {
			if err == nil {
				t.Fatalf("ParseDistance(%q) = %v, want error", tc.in, got)
			}
			continue
		}
		if err != nil {
			t.Fatalf("ParseDistance(%q) error: %v", tc.in, err)
		}
		if math.Abs(got-tc.want) > 0.001 {
			t.Fatalf("ParseDistance(%q) = %v, want %v", tc.in, got, tc.want)
		}
	}
}

func TestFormatSpeed(t *testing.T) {
	if got := FormatSpeed(1000, "kmh"); got != "60.00 km/h" {
		t.Fatalf("kmh = %q", got)
	}
	if got := FormatSpeed(1000, "m/min"); got != "1000.00 m/min" {
		t.Fatalf("m/min = %q", got)
	}
}

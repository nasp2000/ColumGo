// SPDX-License-Identifier: MIT

package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

const (
	footprintSchema  = 1
	startupBudgetMs  = 2000
	rssBudgetBytes   = 300 << 20
	arm64BudgetBytes = 80 << 20
	win64BudgetBytes = 90 << 20
)

type footprintTarget struct {
	MedianMS     float64   `json:"median_ms"`
	PeakRSSBytes int       `json:"peak_rss_bytes"`
	Samples      []float64 `json:"samples_ms"`
}

type footprint struct {
	Schema  int `json:"schema"`
	Budgets struct {
		StartupMs          int `json:"startup_ms"`
		PeakRSSBytes       int `json:"peak_rss_bytes"`
		BinaryLinuxARM64   int `json:"binary_bytes_linux_arm64"`
		BinaryWindowsAMD64 int `json:"binary_bytes_windows_amd64"`
	} `json:"budgets"`
	BinaryBytes int                        `json:"binary_bytes"`
	Targets     map[string]footprintTarget `json:"targets"`
}

func checkFootprint(rec footprint) []string {
	problems := []string{}
	if rec.Schema != footprintSchema {
		return append(problems, "schema")
	}
	b := rec.Budgets
	if b.StartupMs != startupBudgetMs || b.PeakRSSBytes != rssBudgetBytes ||
		b.BinaryLinuxARM64 != arm64BudgetBytes || b.BinaryWindowsAMD64 != win64BudgetBytes {
		problems = append(problems, "budgets")
	}
	if len(rec.Targets) != 2 {
		problems = append(problems, "targets")
	}
	if rec.BinaryBytes <= 0 || rec.BinaryBytes > arm64BudgetBytes {
		problems = append(problems, "binary size")
	}
	for name, target := range rec.Targets {
		if len(target.Samples) < 3 {
			problems = append(problems, name+" samples")
		}
		if target.MedianMS <= 0 || target.MedianMS > float64(b.StartupMs) {
			problems = append(problems, name+" startup")
		}
		if target.PeakRSSBytes <= 0 || target.PeakRSSBytes > b.PeakRSSBytes {
			problems = append(problems, name+" rss")
		}
	}
	return problems
}

func readFootprint(t *testing.T) footprint {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "docs", "measurements.json"))
	if err != nil {
		t.Fatal(err)
	}
	var rec footprint
	if err := json.Unmarshal(raw, &rec); err != nil {
		t.Fatal(err)
	}
	return rec
}

// Typical case: the committed measurement exists and stays inside the limit
// documented in the plan (< 2 s startup, < 300 MB RSS, < 80 MB ARM64 binary).
func TestFootprintRecord(t *testing.T) {
	rec := readFootprint(t)
	if problems := checkFootprint(rec); len(problems) > 0 {
		t.Fatalf("record problems: %v", problems)
	}
	for _, name := range []string{"startup", "pdf-demo"} {
		if _, ok := rec.Targets[name]; !ok {
			t.Fatalf("missing target %q", name)
		}
	}
}

// Limit case: values exactly at the budget pass; one byte or one millisecond
// over fails.
func TestFootprintBudgetBoundary(t *testing.T) {
	rec := readFootprint(t)
	atLimit := rec
	atLimit.Targets = map[string]footprintTarget{
		"startup":  {MedianMS: startupBudgetMs, PeakRSSBytes: rssBudgetBytes, Samples: []float64{1, 2, 3}},
		"pdf-demo": {MedianMS: startupBudgetMs, PeakRSSBytes: rssBudgetBytes, Samples: []float64{1, 2, 3}},
	}
	atLimit.BinaryBytes = arm64BudgetBytes
	if problems := checkFootprint(atLimit); len(problems) > 0 {
		t.Fatalf("boundary record failed: %v", problems)
	}
	over := atLimit
	over.BinaryBytes++
	if problems := checkFootprint(over); len(problems) == 0 {
		t.Fatal("oversized binary was accepted")
	}
	over = atLimit
	over.Targets["startup"] = footprintTarget{
		MedianMS: startupBudgetMs + 1, PeakRSSBytes: rssBudgetBytes, Samples: []float64{1, 2, 3},
	}
	if problems := checkFootprint(over); len(problems) == 0 {
		t.Fatal("over-budget startup was accepted")
	}
}

// Invalid case: an unknown schema, absent targets and malformed JSON all fail
// instead of silently skipping the gate.
func TestFootprintInvalidRecord(t *testing.T) {
	rec := readFootprint(t)
	bad := rec
	bad.Schema++
	if problems := checkFootprint(bad); len(problems) == 0 {
		t.Fatal("unknown schema was accepted")
	}
	bad = rec
	bad.Targets = map[string]footprintTarget{}
	if problems := checkFootprint(bad); len(problems) == 0 {
		t.Fatal("record without targets was accepted")
	}
	var parsed footprint
	if err := json.Unmarshal([]byte("{not json"), &parsed); err == nil {
		t.Fatal("malformed JSON was accepted")
	}
}

// SPDX-License-Identifier: MIT

package i18n

import "testing"

func TestDefaultIsPortuguese(t *testing.T) {
	c := New("")
	if c.Lang() != DefaultLang {
		t.Fatalf("Lang = %q, want %q", c.Lang(), DefaultLang)
	}
	if got := c.T("nav.pigeons"); got != "Pombos" {
		t.Fatalf("nav.pigeons = %q", got)
	}
}

func TestEnglish(t *testing.T) {
	c := New("en")
	if got := c.T("nav.pigeons"); got != "Pigeons" {
		t.Fatalf("nav.pigeons = %q", got)
	}
	if got := c.T("app.name"); got != "ColumGo" {
		t.Fatalf("app.name = %q", got)
	}
}

func TestEveryKeyExistsInBothLanguages(t *testing.T) {
	pt := load("pt-PT")
	en := load("en")
	for k := range pt {
		if _, ok := en[k]; !ok {
			t.Errorf("missing English translation for %q", k)
		}
	}
	for k := range en {
		if _, ok := pt[k]; !ok {
			t.Errorf("missing Portuguese translation for %q", k)
		}
	}
}

func TestUnknownKeyIsVisible(t *testing.T) {
	c := New("pt-PT")
	if got := c.T("does.not.exist"); got != "does.not.exist" {
		t.Fatalf("unknown key = %q", got)
	}
}

func TestFallbackToPortuguese(t *testing.T) {
	c := New("en")
	c.messages = map[string]string{}
	if got := c.T("nav.pigeons"); got != "Pombos" {
		t.Fatalf("fallback = %q, want Pombos", got)
	}
}

// SPDX-License-Identifier: MIT

// Package demo holds the synthetic data the interface and the command line
// show before a database exists. No real bird, breeder or loft is
// represented.
package demo

import "github.com/nasp2000/columgo/internal/doc"

// Row is one line of the pigeon table.
type Row struct {
	Ring   string
	Name   string
	Sex    string
	Year   string
	Status string
}

// Pigeons returns a small synthetic list for the first screen.
func Pigeons() []Row {
	return []Row{
		{"POR 24 1234567", "Alcance", "M", "2024", "Reprodutor"},
		{"POR 24 1234568", "Sereno", "F", "2024", "Voador"},
		{"POR 23 9988771", "Vento", "M", "2023", "Reprodutor"},
		{"POR 23 9988772", "Serra", "F", "2023", "Ativo"},
		{"POR 22 4455667", "Raio", "M", "2022", "Ativo"},
		{"POR 22 4455668", "Nuvem", "F", "2022", "Ativo"},
		{"POR 21 3333333", "Escuro", "M", "2021", "Arquivado"},
		{"POR 21 3333334", "Branca", "F", "2021", "Ativo"},
	}
}

// Tree builds a complete four generation family.
func Tree() *doc.Tree {
	leaf := func(ring, name, sex string) *doc.Tree {
		return &doc.Tree{Self: doc.Individual{
			Ring: ring, Name: name, Sex: sex, Strain: "Linha demo",
		}}
	}
	pair := func(ring, name, sex, sireRing, sireName, damRing, damName string) *doc.Tree {
		return &doc.Tree{
			Self: doc.Individual{Ring: ring, Name: name, Sex: sex, Strain: "Linha demo"},
			Sire: leaf(sireRing, sireName, "M"),
			Dam:  leaf(damRing, damName, "F"),
		}
	}
	sire := pair("POR 22 4455667", "Vento", "M", "POR 20 1111111", "Raio", "POR 20 2222222", "Nuvem")
	dam := pair("POR 22 7788990", "Serra", "F", "POR 21 3333333", "Escuro", "POR 21 4444444", "Branca")

	sire.Sire.Sire, sire.Sire.Dam = leaf("POR 18 5550001", "Norte", "M"), leaf("POR 18 5550002", "Aurora", "F")
	sire.Dam.Sire, sire.Dam.Dam = leaf("POR 18 5550003", "Cinza", "M"), leaf("POR 18 5550004", "Orvalho", "F")
	dam.Sire.Sire, dam.Sire.Dam = leaf("POR 19 6660001", "Falcão", "M"), leaf("POR 19 6660002", "Íris", "F")
	dam.Dam.Sire, dam.Dam.Dam = leaf("POR 19 6660003", "Rocha", "M"), leaf("POR 19 6660004", "Alva", "F")

	return &doc.Tree{
		Self: doc.Individual{Ring: "POR 24 1234567", Name: "Alcance", Sex: "M"},
		Sire: sire,
		Dam:  dam,
	}
}

// Contacts are the fictional loft details printed in the footer.
func Contacts() []string {
	return []string{"Pombal de Demonstração", "Rua do Exemplo, 1", "+351 000 000 000", "demo@example.pt"}
}

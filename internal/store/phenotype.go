// SPDX-License-Identifier: MIT

package store

import "strings"

// Phenotype dimensions. Each one is a closed catalogue in the product; the
// imported legacy lookup tables are not recreated as tables. Labels live in
// assets/i18n as phenotype.<dimension>.<code>.
const (
	PhenotypeRace    = "race"
	PhenotypeColour  = "colour"
	PhenotypeEyes    = "eyes"
	PhenotypeFeather = "feather"
	PhenotypeWing    = "wing"
	PhenotypeAspect  = "aspect"
)

// phenotypeCatalogue lists every accepted code per dimension. Colour is the
// existing free-text pigeon column: its codes are offered for display and
// migration mapping, but a file in use may contain any spelling, so writes are
// not restricted to this list. The other dimensions are new columns and are
// validated on every write.
var phenotypeCatalogue = map[string]map[string]bool{
	PhenotypeRace: {
		"velocidade": true, "meio_fundo": true,
		"fundo": true, "gran_fundo": true,
	},
	PhenotypeColour: {
		"azul": true, "azul_barrado": true, "branco": true, "cinzento": true,
		"castanho": true, "pedres": true, "preto": true, "vermelho": true,
	},
	PhenotypeEyes: {
		"laranja": true, "perola": true, "vermelho": true, "touro": true,
	},
	PhenotypeFeather: {"lisa": true},
	PhenotypeWing:    {"normal": true},
	PhenotypeAspect:  {"tipo": true},
}

// normalisePhenotype trims and lowercases a catalogue code. An empty value is
// allowed because the phenotype is optional; an unknown code is rejected with
// the dimension and value so the interface can name what failed.
func normalisePhenotype(dimension, value string) (string, error) {
	code := strings.ToLower(strings.TrimSpace(value))
	if code == "" {
		return "", nil
	}
	if !phenotypeCatalogue[dimension][code] {
		return "", invalid(KeyPhenotypeInvalid, dimension+"="+code)
	}
	return code, nil
}

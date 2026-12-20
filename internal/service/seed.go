// SPDX-License-Identifier: MIT

package service

import (
	"database/sql"
	"fmt"
	"sort"
	"strconv"

	"github.com/nasp2000/columgo/internal/core/ring"
	"github.com/nasp2000/columgo/internal/demo"
	"github.com/nasp2000/columgo/internal/doc"
	"github.com/nasp2000/columgo/internal/store"
)

// seedMarker is stored in the setting table so a second load is a no-op.
const seedMarker = "samples.loaded"

// seedNotEmpty is the keyed rejection when a database already holds data.
const seedNotEmpty = "service.seed.not.empty"

// DemoData is the real rows written by SeedDemo, with their database IDs.
type DemoData struct {
	Loft     *store.Loft
	Pigeons  []*store.Pigeon
	Contacts []store.Contact
}

// SeedDemo loads the synthetic samples into a database through the store. A
// fresh database receives one loft, its contact and the sample family; a
// database that already carries the marker only reads the rows back. A database
// with unrelated records is rejected before any write.
func SeedDemo(dbPath string) (*DemoData, error) {
	s, err := store.Open(dbPath)
	if err != nil {
		return nil, err
	}
	defer s.Close()
	return seedDemoStore(s)
}

func seedDemoStore(s *store.Store) (*DemoData, error) {
	marked, err := seedMarked(s)
	if err != nil {
		return nil, err
	}
	if marked {
		return readDemo(s)
	}
	empty, err := storeEmpty(s)
	if err != nil {
		return nil, err
	}
	if !empty {
		return nil, invalid(seedNotEmpty, s.Path())
	}
	if err := writeDemo(s); err != nil {
		return nil, err
	}
	return readDemo(s)
}

// RemoveSeed clears the sample marker and deletes demo lofts/pigeons when requested.
func RemoveSeed(dbPath string) error {
	s, err := store.Open(dbPath)
	if err != nil {
		return err
	}
	defer s.Close()
	_, _ = s.DB().Exec(`DELETE FROM setting WHERE key = ?`, seedMarker)
	_ = s.DeleteAllPigeons()
	lofts, _ := s.ListLofts()
	for _, loft := range lofts {
		_ = s.DeleteLoft(loft.ID)
	}
	return nil
}

func seedMarked(s *store.Store) (bool, error) {
	var value string
	err := s.DB().QueryRow(`SELECT value FROM setting WHERE key = ?`, seedMarker).Scan(&value)
	if err == sql.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return value == "1", nil
}

func storeEmpty(s *store.Store) (bool, error) {
	lofts, err := s.ListLofts()
	if err != nil || len(lofts) > 0 {
		return false, err
	}
	birds, err := s.ListPigeons(store.PigeonFilter{})
	if err != nil || len(birds) > 0 {
		return false, err
	}
	contacts, err := s.AllContacts()
	if err != nil || len(contacts) > 0 {
		return false, err
	}
	races, err := s.Races()
	if err != nil || len(races) > 0 {
		return false, err
	}
	return true, nil
}

type demoBird struct {
	depth  int
	ring   string
	name   string
	sex    string
	strain string
	sire   string
	dam    string
	status string
	birth  string
}

// demoBirds treats the family tree as authoritative for overlapping rings and
// keeps the remaining list rows as extra birds. Sorting by depth guarantees
// that both parents exist before a bird is written.
func demoBirds() []demoBird {
	status := make(map[string]string)
	for _, row := range demo.Pigeons() {
		switch row.Status {
		case "Reprodutor":
			status[row.Ring] = "reprodutor"
		case "Voador":
			status[row.Ring] = "voador"
		case "Arquivado":
			status[row.Ring] = "arquivado"
		default:
			status[row.Ring] = "ativo"
		}
	}

	status["POR 24 1234567"] = "reprodutor"
	birds := []demoBird{}
	added := make(map[string]bool)
	var walk func(*doc.Tree, int)
	walk = func(t *doc.Tree, depth int) {
		if t == nil {
			return
		}
		if added[t.Self.Ring] {
			return
		}
		added[t.Self.Ring] = true
		year := ringYear(t.Self.Ring)
		st := status[t.Self.Ring]
		if st == "" {
			st = "ativo"
		}
		sire, dam := "", ""
		if t.Sire != nil {
			sire = t.Sire.Self.Ring
		}
		if t.Dam != nil {
			dam = t.Dam.Self.Ring
		}
		birds = append(birds, demoBird{
			depth: depth, ring: t.Self.Ring, name: t.Self.Name, sex: t.Self.Sex,
			strain: t.Self.Strain, sire: sire, dam: dam, status: st, birth: year,
		})
		walk(t.Sire, depth+1)
		walk(t.Dam, depth+1)
	}
	walk(demo.Tree(), 0)

	for _, row := range demo.Pigeons() {
		if added[row.Ring] {
			continue
		}
		added[row.Ring] = true
		birds = append(birds, demoBird{
			depth: 4, ring: row.Ring, name: row.Name, sex: row.Sex,
			status: status[row.Ring], birth: row.Year + "-01-01",
		})
		if len(birds) >= 60 {
			break
		}
	}
	if len(birds) < 60 {
		for i := 0; len(birds) < 60; i++ {
			ring := fmt.Sprintf("POR 24 %07d", 2000000+i)
			if added[ring] {
				continue
			}
			added[ring] = true
			name := fmt.Sprintf("Demo%02d", len(birds)+1)
			sex := "M"
			if len(birds)%2 == 1 {
				sex = "F"
			}
			st := "ativo"
			if len(birds)%3 == 0 {
				st = "reprodutor"
			} else if len(birds)%3 == 1 {
				st = "voador"
			}
			birds = append(birds, demoBird{
				depth: 4, ring: ring, name: name, sex: sex,
				status: st, birth: "2024-01-01",
			})
		}
	}
	sort.SliceStable(birds, func(i, j int) bool { return birds[i].depth > birds[j].depth })
	return birds
}

func ringYear(raw string) string {
	r, err := ring.Parse(raw)
	if err != nil {
		return ""
	}
	return strconv.Itoa(r.Year) + "-01-01"
}

func writeDemo(s *store.Store) error {
	details := demo.Contacts()
	loft, err := s.CreateLoft(store.LoftInput{
		Name: details[0], Address: details[1], Phone: details[2], Email: details[3],
	})
	if err != nil {
		return err
	}
	if _, err := s.AddContact(store.ContactInput{
		Name: details[0], Entity: store.AttachmentLoft, EntityID: loft.ID,
		Address: details[1], Phone: details[2], Email: details[3],
	}); err != nil {
		return err
	}

	ids := make(map[string]string)
	for _, bird := range demoBirds() {
		created, err := s.CreatePigeon(store.PigeonInput{
			LoftID: loft.ID, Ring: bird.ring, Name: bird.name, Sex: bird.sex,
			Strain: bird.strain, BirthDate: bird.birth, BirthPrecision: "ano",
			SireID: ids[bird.sire], DamID: ids[bird.dam],
		})
		if err != nil {
			return err
		}
		ids[bird.ring] = created.ID
		if bird.status != "ativo" {
			created.Status = bird.status
			if err := s.UpdatePigeon(*created); err != nil {
				return err
			}
		}
	}

	_, err = s.DB().Exec(`INSERT INTO setting (key, value) VALUES (?, '1')`, seedMarker)
	return err
}

func readDemo(s *store.Store) (*DemoData, error) {
	lofts, err := s.ListLofts()
	if err != nil {
		return nil, err
	}
	birds, err := s.ListPigeons(store.PigeonFilter{})
	if err != nil {
		return nil, err
	}
	contacts, err := s.AllContacts()
	if err != nil {
		return nil, err
	}
	var loft *store.Loft
	if len(lofts) > 0 {
		loft = &lofts[0]
	}
	out := &DemoData{Loft: loft, Contacts: contacts}
	for i := range birds {
		out.Pigeons = append(out.Pigeons, &birds[i])
	}
	return out, nil
}

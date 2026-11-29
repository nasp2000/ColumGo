// SPDX-License-Identifier: MIT

package store

import "strings"

// FertilityCounts aggregates the recorded clutches of one scope. HatchRate is
// a percentage of hatched birds over recorded eggs; it is zero when no eggs
// were recorded, because the rate is then undefined.
type FertilityCounts struct {
	Pairs     int
	Clutches  int
	Eggs      int
	Hatched   int
	Unhatched int
	HatchRate float64
}

// FertilityPair is one pair's recorded fertility. Pairs without a clutch are
// not part of the report.
type FertilityPair struct {
	ID string
	FertilityCounts
}

// FertilitySeason is one season's recorded fertility. An empty ID groups
// clutches that are not attached to a season.
type FertilitySeason struct {
	ID   string
	Name string
	FertilityCounts
}

// FertilityReport summarises only data already in the database: clutch egg
// counts and the hatched counts filled in by RegisterOffspring. An empty
// SeasonID covers every season; a set one restricts the report to that season.
type FertilityReport struct {
	SeasonID string
	Total    FertilityCounts
	Seasons  []FertilitySeason
	Pairs    []FertilityPair
}

func fertilityCounts(clutches, eggs, hatched int) FertilityCounts {
	unhatched := eggs - hatched
	if unhatched < 0 {
		// An unobserved egg count (zero) can still have hatched birds.
		unhatched = 0
	}
	rate := 0.0
	if eggs > 0 {
		rate = float64(hatched) / float64(eggs) * 100
	}
	return FertilityCounts{
		Clutches: clutches, Eggs: eggs, Hatched: hatched,
		Unhatched: unhatched, HatchRate: rate,
	}
}

// FertilityReport builds a fertility summary from recorded clutches and
// offspring. Unknown season ids are rejected before any data is read.
func (s *Store) FertilityReport(seasonID string) (*FertilityReport, error) {
	seasonID = strings.TrimSpace(seasonID)
	if seasonID != "" {
		found, err := s.exists("season", seasonID)
		if err != nil {
			return nil, err
		}
		if !found {
			return nil, invalid(KeySeasonMissing, seasonID)
		}
	}

	seasonNames := map[string]string{}
	seasonRows, err := s.db.Query(`SELECT id, name FROM season`)
	if err != nil {
		return nil, err
	}
	for seasonRows.Next() {
		var id, name string
		if err := seasonRows.Scan(&id, &name); err != nil {
			seasonRows.Close()
			return nil, err
		}
		seasonNames[id] = name
	}
	if err := seasonRows.Close(); err != nil {
		return nil, err
	}

	type totals struct {
		clutches int
		eggs     int
		hatched  int
	}
	perPair := map[string]totals{}
	pairSeason := map[string]string{}
	pairOrder := make([]string, 0)
	rows, err := s.db.Query(`SELECT bp.id, COALESCE(bp.season_id,''),
		count(c.id), COALESCE(sum(c.eggs),0), COALESCE(sum(c.hatched),0)
		FROM breeding_pair bp
		JOIN clutch c ON c.pair_id = bp.id
		WHERE (? = '' OR bp.season_id = ?)
		GROUP BY bp.id
		ORDER BY COALESCE(bp.season_id,''), bp.id`, seasonID, seasonID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var pairID, season string
		var t totals
		if err := rows.Scan(&pairID, &season, &t.clutches, &t.eggs, &t.hatched); err != nil {
			return nil, err
		}
		perPair[pairID] = t
		pairSeason[pairID] = season
		pairOrder = append(pairOrder, pairID)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	report := &FertilityReport{
		SeasonID: seasonID,
		Seasons:  make([]FertilitySeason, 0),
		Pairs:    make([]FertilityPair, 0),
	}
	perSeason := map[string]*FertilitySeason{}
	seasonOrder := make([]string, 0)
	all := totals{}
	for _, pairID := range pairOrder {
		t := perPair[pairID]
		counts := fertilityCounts(t.clutches, t.eggs, t.hatched)
		counts.Pairs = 1
		report.Pairs = append(report.Pairs, FertilityPair{ID: pairID, FertilityCounts: counts})

		key := pairSeason[pairID]
		entry := perSeason[key]
		if entry == nil {
			entry = &FertilitySeason{ID: key, Name: seasonNames[key]}
			perSeason[key] = entry
			seasonOrder = append(seasonOrder, key)
		}
		entry.Pairs++
		entry.Clutches += t.clutches
		entry.Eggs += t.eggs
		entry.Hatched += t.hatched

		all.clutches += t.clutches
		all.eggs += t.eggs
		all.hatched += t.hatched
	}
	for _, key := range seasonOrder {
		entry := perSeason[key]
		counts := fertilityCounts(entry.Clutches, entry.Eggs, entry.Hatched)
		counts.Pairs = entry.Pairs
		entry.FertilityCounts = counts
		report.Seasons = append(report.Seasons, *entry)
	}
	report.Total = fertilityCounts(all.clutches, all.eggs, all.hatched)
	report.Total.Pairs = len(report.Pairs)
	return report, nil
}

# Test plan

## Unit tests

Every implementation ships with at least three variations: a typical case, a
boundary case (empty, one element, extreme value, tie) and an invalid or
degenerate case. A calculation includes a reference value.

| Area | Package | Cases |
|---|---|---|
| Ring numbers | `internal/core/ring` | written forms, year only, compact form, empty, letters only |
| Units | `internal/core/units` | m/min, km/h, comma decimals, negative, zero duration, NaN |
| Dates | `internal/core/dates` | year, month, day, instant, invalid |
| Inbreeding | `internal/core/coi` | siblings, half-siblings, first cousins, parent × offspring, unrelated, unknown parents, cycle |
| Layout | `internal/doc` | A4 page size, empty document, template parsing |

## Integration tests

- Schema creation and idempotent migration.
- Foreign keys and self-parenting rejected by the database.
- Insert and query of a pigeon with its loft.
- Backup through `VACUUM INTO`, reopened and verified with
  `PRAGMA integrity_check`.
- Clean-machine restore: a backup and its attachments move into an empty
  folder; every table row and every file hash is compared and written to a
  divergence report. An empty database and a damaged attachment are covered.
- Migration from schema v1 to the current version with data preserved, the new
  contact column and unique ring index present, and duplicate rings rejected
  without leaving a partial migration behind.
- CSV import with valid and invalid rows (phase 2).
- Document generation with and without photographs (phase 3).

## Document tests

1. The PDF starts with `%PDF-` and its `MediaBox` is 595 × 842 pt.
2. Text extraction returns the ring, the name and the contacts.
3. Every rune used by the catalogues and the sample data exists in the
   embedded font (glyph coverage).
4. The same template yields the same document on Windows and Linux, compared
   by text structure.
5. Visual checklist against the layout reference, kept out of the repository
   because it carries personal data.

## Platform tests

| Scenario | Windows amd64 | Pi 4 / Pi 5 arm64 |
|---|---|---|
| Start and open the window | required | required |
| Generate the A4 pedigree | required | required |
| Print on a real A4 printer | required | required |
| Backup, restore, integrity check | required | required |
| Clean-folder restore and v1 migration report | required | required |
| Application icon in the window, menu and package | required | required |
| Paths with accents and spaces | required | required |
| No network available | required | required |

## Data

Synthetic only: a thousand birds, five generations, ten seasons, a hundred
races, results and attachments. Real breeder data never enters the tests.

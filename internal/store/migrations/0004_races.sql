-- SPDX-License-Identifier: MIT
-- Race and race_entry are defined in 0001_init.sql. This migration completes
-- them for the Fase 5 results model: the ring is snapshotted on entry so a
-- later correction to a bird cannot rewrite a historical result, and the
-- race/entry listings get indexes. No existing table or row is recreated.

ALTER TABLE race_entry ADD COLUMN ring_snapshot TEXT;

CREATE INDEX race_season ON race (season_id, name);
CREATE INDEX race_entry_race ON race_entry (race_id, status);

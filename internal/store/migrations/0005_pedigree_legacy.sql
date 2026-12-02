-- SPDX-License-Identifier: MIT
-- D17 pedigree metadata. Origin country is optional per bird and is the value
-- a linked parent contributes to its offspring. sire_origin and dam_origin
-- keep the origin of a parent that exists only as text; they stay empty while
-- the parent link is set. The phenotype columns hold catalogue codes instead
-- of the imported legacy lookup tables. SQLite cannot add CHECK constraints to
-- an existing table, so the store validates the codes on every write.

ALTER TABLE pigeon ADD COLUMN origin_country TEXT;
ALTER TABLE pigeon ADD COLUMN sire_origin TEXT;
ALTER TABLE pigeon ADD COLUMN dam_origin TEXT;
ALTER TABLE pigeon ADD COLUMN race TEXT;
ALTER TABLE pigeon ADD COLUMN eyes TEXT;
ALTER TABLE pigeon ADD COLUMN feather TEXT;
ALTER TABLE pigeon ADD COLUMN wing TEXT;
ALTER TABLE pigeon ADD COLUMN aspect TEXT;

-- SPDX-License-Identifier: MIT
-- Contacts carry the fancier's team name and an optional photo. The photo is
-- one of the contact's own image attachments, so deleting the contact leaves
-- no orphan file behind (SQLite cannot add a foreign key to an existing table;
-- the store checks ownership on every write, as it does for pigeon photos).

ALTER TABLE contact ADD COLUMN team TEXT;
ALTER TABLE contact ADD COLUMN photo_id TEXT;

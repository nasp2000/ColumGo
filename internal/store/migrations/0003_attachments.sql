-- SPDX-License-Identifier: MIT
-- A pigeon photo is an attachment. SQLite cannot add a foreign key to an
-- existing table, so triggers enforce the link without rewriting pigeon and
-- risking the rows that reference it.

CREATE INDEX pigeon_photo ON pigeon (photo_id);

CREATE TRIGGER pigeon_photo_insert_fk BEFORE INSERT ON pigeon
WHEN NEW.photo_id IS NOT NULL AND NEW.photo_id <> ''
 AND NOT EXISTS (SELECT 1 FROM attachment WHERE id = NEW.photo_id)
BEGIN
    SELECT RAISE(ABORT, 'store: photo attachment not found');
END;

CREATE TRIGGER pigeon_photo_update_fk BEFORE UPDATE OF photo_id ON pigeon
WHEN NEW.photo_id IS NOT NULL AND NEW.photo_id <> ''
 AND NOT EXISTS (SELECT 1 FROM attachment WHERE id = NEW.photo_id)
BEGIN
    SELECT RAISE(ABORT, 'store: photo attachment not found');
END;

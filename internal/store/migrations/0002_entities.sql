-- SPDX-License-Identifier: MIT
-- Entity CRUD: contacts can belong to one loft, and a written ring identifies
-- one bird. The ring remains data; it is never a primary key.

ALTER TABLE contact ADD COLUMN entity_id TEXT;
CREATE INDEX contact_entity ON contact (entity, entity_id);

CREATE UNIQUE INDEX pigeon_ring_unique ON pigeon (ring);

-- SPDX-License-Identifier: MIT
-- Initial schema. Identifiers are application generated UUIDs; the ring
-- number is data, never a primary key.

CREATE TABLE loft (
    id          TEXT PRIMARY KEY,
    name        TEXT NOT NULL,
    owner       TEXT,
    address     TEXT,
    country     TEXT,
    latitude    REAL,
    longitude   REAL,
    phone       TEXT,
    email       TEXT,
    notes       TEXT,
    created_at  TEXT NOT NULL,
    updated_at  TEXT NOT NULL
);

CREATE TABLE contact (
    id       TEXT PRIMARY KEY,
    name     TEXT NOT NULL,
    entity   TEXT,
    role     TEXT,
    phone    TEXT,
    email    TEXT,
    address  TEXT,
    notes    TEXT
);

CREATE TABLE attachment (
    id            TEXT PRIMARY KEY,
    entity_type   TEXT NOT NULL,
    entity_id     TEXT NOT NULL,
    path          TEXT NOT NULL,
    original_name TEXT,
    mime          TEXT,
    size          INTEGER NOT NULL DEFAULT 0,
    sha256        TEXT,
    created_at    TEXT NOT NULL
);
CREATE INDEX attachment_entity ON attachment (entity_type, entity_id);

CREATE TABLE pigeon (
    id              TEXT PRIMARY KEY,
    loft_id         TEXT NOT NULL REFERENCES loft (id),
    code            TEXT,
    ring            TEXT,
    ring_country    TEXT,
    ring_year       INTEGER,
    ring_series     TEXT,
    ring_number     TEXT,
    e_ring          TEXT,
    name            TEXT,
    sex             TEXT NOT NULL DEFAULT '?' CHECK (sex IN ('M', 'F', '?')),
    birth_date      TEXT,
    birth_precision TEXT NOT NULL DEFAULT 'desconhecida'
                    CHECK (birth_precision IN ('dia', 'mes', 'ano', 'desconhecida')),
    colour          TEXT,
    pattern         TEXT,
    strain          TEXT,
    breeder_id      TEXT REFERENCES contact (id),
    owner_id        TEXT REFERENCES contact (id),
    sire_id         TEXT REFERENCES pigeon (id),
    dam_id          TEXT REFERENCES pigeon (id),
    status          TEXT NOT NULL DEFAULT 'ativo'
                    CHECK (status IN ('ativo', 'reprodutor', 'voador', 'vendido',
                                      'oferecido', 'perdido', 'falecido', 'arquivado')),
    entry_date      TEXT,
    exit_date       TEXT,
    photo_id        TEXT,
    notes           TEXT,
    created_at      TEXT NOT NULL,
    updated_at      TEXT NOT NULL,
    CHECK (sire_id IS NULL OR sire_id <> id),
    CHECK (dam_id IS NULL OR dam_id <> id)
);
CREATE INDEX pigeon_loft ON pigeon (loft_id);
CREATE INDEX pigeon_ring ON pigeon (ring_number);
CREATE INDEX pigeon_name ON pigeon (name);
CREATE INDEX pigeon_sex ON pigeon (sex);
CREATE INDEX pigeon_status ON pigeon (status);
CREATE INDEX pigeon_sire ON pigeon (sire_id);
CREATE INDEX pigeon_dam ON pigeon (dam_id);

CREATE TABLE transfer (
    id            TEXT PRIMARY KEY,
    pigeon_id     TEXT NOT NULL REFERENCES pigeon (id),
    date          TEXT NOT NULL,
    kind          TEXT NOT NULL,
    from_contact  TEXT REFERENCES contact (id),
    to_contact    TEXT REFERENCES contact (id),
    amount        REAL,
    currency      TEXT,
    document_id   TEXT REFERENCES attachment (id),
    notes         TEXT
);
CREATE INDEX transfer_pigeon ON transfer (pigeon_id, date);

CREATE TABLE season (
    id         TEXT PRIMARY KEY,
    name       TEXT NOT NULL,
    kind       TEXT NOT NULL DEFAULT 'geral',
    start_date TEXT,
    end_date   TEXT,
    notes      TEXT
);

CREATE TABLE breeding_pair (
    id         TEXT PRIMARY KEY,
    cock_id    TEXT NOT NULL REFERENCES pigeon (id),
    hen_id     TEXT NOT NULL REFERENCES pigeon (id),
    season_id  TEXT REFERENCES season (id),
    start_date TEXT,
    end_date   TEXT,
    nest       TEXT,
    status     TEXT NOT NULL DEFAULT 'planeado'
               CHECK (status IN ('planeado', 'ativo', 'terminado', 'cancelado')),
    notes      TEXT,
    CHECK (cock_id <> hen_id)
);

CREATE TABLE clutch (
    id         TEXT PRIMARY KEY,
    pair_id    TEXT NOT NULL REFERENCES breeding_pair (id) ON DELETE CASCADE,
    lay_date   TEXT,
    eggs       INTEGER NOT NULL DEFAULT 0,
    hatch_date TEXT,
    hatched    INTEGER NOT NULL DEFAULT 0,
    notes      TEXT
);

CREATE TABLE race (
    id              TEXT PRIMARY KEY,
    season_id       TEXT REFERENCES season (id),
    name            TEXT NOT NULL,
    organisation    TEXT,
    category        TEXT,
    release_place   TEXT,
    release_lat     REAL,
    release_lon     REAL,
    arrival_place   TEXT,
    arrival_lat     REAL,
    arrival_lon     REAL,
    release_at      TEXT,
    distance_m      REAL,
    kind            TEXT NOT NULL DEFAULT 'concurso',
    status          TEXT NOT NULL DEFAULT 'planeado',
    source          TEXT,
    notes           TEXT
);

CREATE TABLE race_entry (
    id          TEXT PRIMARY KEY,
    race_id     TEXT NOT NULL REFERENCES race (id) ON DELETE CASCADE,
    pigeon_id   TEXT NOT NULL REFERENCES pigeon (id),
    team_id     TEXT REFERENCES team (id),
    entrant_no  TEXT,
    arrival_at  TEXT,
    distance_m  REAL NOT NULL DEFAULT 0,
    flight_s    INTEGER NOT NULL DEFAULT 0,
    speed_m_min REAL NOT NULL DEFAULT 0,
    placing     INTEGER,
    points      REAL,
    status      TEXT NOT NULL DEFAULT 'enviado',
    method      TEXT NOT NULL DEFAULT 'manual',
    notes       TEXT,
    UNIQUE (race_id, pigeon_id)
);
CREATE INDEX race_entry_pigeon ON race_entry (pigeon_id);

CREATE TABLE team (
    id        TEXT PRIMARY KEY,
    season_id TEXT REFERENCES season (id),
    name      TEXT NOT NULL,
    category  TEXT,
    notes     TEXT
);

CREATE TABLE team_member (
    team_id    TEXT NOT NULL REFERENCES team (id) ON DELETE CASCADE,
    pigeon_id  TEXT NOT NULL REFERENCES pigeon (id),
    status     TEXT NOT NULL DEFAULT 'convocado',
    from_date  TEXT,
    to_date    TEXT,
    PRIMARY KEY (team_id, pigeon_id)
);

CREATE TABLE health_record (
    id            TEXT PRIMARY KEY,
    pigeon_id     TEXT REFERENCES pigeon (id),
    group_name    TEXT,
    kind          TEXT NOT NULL,
    date          TEXT NOT NULL,
    product       TEXT,
    procedure     TEXT,
    dose          TEXT,
    unit          TEXT,
    vet           TEXT,
    booster_date  TEXT,
    attachment_id TEXT REFERENCES attachment (id),
    notes         TEXT
);
CREATE INDEX health_pigeon ON health_record (pigeon_id, date);

CREATE TABLE band (
    id          TEXT PRIMARY KEY,
    code        TEXT NOT NULL,
    country     TEXT,
    year        INTEGER,
    series      TEXT,
    number      TEXT,
    kind        TEXT,
    status      TEXT NOT NULL DEFAULT 'disponivel',
    pigeon_id   TEXT REFERENCES pigeon (id),
    assigned_at TEXT
);
CREATE INDEX band_code ON band (code);

CREATE TABLE reminder (
    id          TEXT PRIMARY KEY,
    title       TEXT NOT NULL,
    due_at      TEXT NOT NULL,
    entity_type TEXT,
    entity_id   TEXT,
    status      TEXT NOT NULL DEFAULT 'pendente',
    repeat_rule TEXT,
    notes       TEXT
);
CREATE INDEX reminder_due ON reminder (due_at);

CREATE TABLE journal_entry (
    id   TEXT PRIMARY KEY,
    at   TEXT NOT NULL,
    title TEXT,
    body TEXT,
    tags TEXT
);

CREATE TABLE setting (
    key   TEXT PRIMARY KEY,
    value TEXT NOT NULL
);

CREATE TABLE audit_event (
    id          TEXT PRIMARY KEY,
    at          TEXT NOT NULL,
    action      TEXT NOT NULL,
    entity      TEXT,
    entity_id   TEXT,
    summary     TEXT
);

CREATE TABLE document (
    id          TEXT PRIMARY KEY,
    kind        TEXT NOT NULL,
    template_id TEXT,
    entity_id   TEXT,
    path        TEXT NOT NULL,
    sha256      TEXT,
    params      TEXT,
    created_at  TEXT NOT NULL
);

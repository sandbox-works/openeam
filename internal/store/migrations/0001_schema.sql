-- Migration 1: Grundschema.
-- Nur Typen und Syntax, die auch PostgreSQL versteht.
-- IDs erzeugt das Programm (UUID), nicht die Datenbank.
-- Zeitpunkte als Text RFC 3339 mit Nanosekunden, Datumswerte als JJJJ-MM-TT.

-- Quellen. priority NULL: Quelle liefert Werte, ihre Priorität ist
-- noch nicht festgelegt (zählt bei der Konfliktregel wie 0).
CREATE TABLE sources (
    id       TEXT PRIMARY KEY,
    name     TEXT NOT NULL UNIQUE,
    priority INTEGER CHECK (priority BETWEEN 1 AND 100)
);

-- Elemente
CREATE TABLE elements (
    id           TEXT PRIMARY KEY,
    key          TEXT NOT NULL UNIQUE,
    type         TEXT NOT NULL,
    organisation TEXT NOT NULL DEFAULT 'Standard',
    created_at   TEXT NOT NULL
);
CREATE INDEX elements_type ON elements (type);

-- Werte je Element, Attribut und Quelle (der Primärschlüssel deckt
-- den Index auf element_id ab)
CREATE TABLE attribute_values (
    element_id TEXT NOT NULL REFERENCES elements (id) ON DELETE CASCADE,
    attribute  TEXT NOT NULL,
    source_id  TEXT NOT NULL REFERENCES sources (id),
    value      TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    PRIMARY KEY (element_id, attribute, source_id)
);

-- Beziehungen; seq hält die Reihenfolge des Anlegens
CREATE TABLE relations (
    id           TEXT PRIMARY KEY,
    seq          INTEGER NOT NULL UNIQUE,
    type         TEXT NOT NULL,
    from_id      TEXT NOT NULL REFERENCES elements (id) ON DELETE CASCADE,
    to_id        TEXT NOT NULL REFERENCES elements (id) ON DELETE CASCADE,
    organisation TEXT NOT NULL DEFAULT 'Standard',
    created_at   TEXT NOT NULL,
    UNIQUE (type, from_id, to_id)
);
CREATE INDEX relations_from ON relations (from_id);
CREATE INDEX relations_to ON relations (to_id);

-- Werte je Beziehung, Attribut und Quelle
CREATE TABLE relation_values (
    relation_id TEXT NOT NULL REFERENCES relations (id) ON DELETE CASCADE,
    attribute   TEXT NOT NULL,
    source_id   TEXT NOT NULL REFERENCES sources (id),
    value       TEXT NOT NULL,
    updated_at  TEXT NOT NULL,
    PRIMARY KEY (relation_id, attribute, source_id)
);

-- Importprotokoll; seq hält die Reihenfolge
CREATE TABLE import_log (
    id              TEXT PRIMARY KEY,
    seq             INTEGER NOT NULL UNIQUE,
    time            TEXT NOT NULL,
    file            TEXT NOT NULL,
    sheet           TEXT NOT NULL,
    source_id       TEXT REFERENCES sources (id),
    target          TEXT NOT NULL,
    new_count       INTEGER NOT NULL,
    changed_count   INTEGER NOT NULL,
    unchanged_count INTEGER NOT NULL,
    error_count     INTEGER NOT NULL,
    conflict_count  INTEGER NOT NULL
);

-- Spaltenzuordnungen; key = Ziel und Spaltenüberschriften (mappingKey)
CREATE TABLE column_mappings (
    key     TEXT PRIMARY KEY,
    mapping TEXT NOT NULL
);

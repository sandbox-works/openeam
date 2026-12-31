-- Migration 2: Anmeldung und Rechte.
-- Konten, Sitzungen, Fehlversuche, Protokoll; dazu "wer hat geändert" an
-- Werten und Importprotokoll. Nur Typen und Syntax, die auch
-- PostgreSQL versteht. Zeitpunkte als Text RFC 3339, NULL = keiner.

-- Konten. username klein geschrieben (macht die Anwendung).
-- Konten werden nie gelöscht, nur gesperrt (active).
CREATE TABLE users (
    id            TEXT PRIMARY KEY,
    username      TEXT NOT NULL UNIQUE,
    display_name  TEXT NOT NULL,
    role          TEXT NOT NULL CHECK (role IN ('leser', 'architekt', 'administrator', 'pfleger')),
    password_hash TEXT NOT NULL,
    active        BOOLEAN NOT NULL,
    auth_source   TEXT NOT NULL DEFAULT 'lokal',
    external_id   TEXT NOT NULL DEFAULT '',
    created_at    TEXT NOT NULL,
    last_login_at TEXT
);

-- Sitzungen; id_hash ist der SHA-256 des Sitzungsschlüssels
CREATE TABLE sessions (
    id_hash      TEXT PRIMARY KEY,
    user_id      TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    created_at   TEXT NOT NULL,
    last_seen_at TEXT NOT NULL,
    expires_at   TEXT NOT NULL
);
CREATE INDEX sessions_user ON sessions (user_id);

-- Fehlversuche je Benutzername und Absenderadresse; der Name muss
-- kein Konto sein
CREATE TABLE login_failures (
    username     TEXT NOT NULL,
    remote       TEXT NOT NULL,
    count        INTEGER NOT NULL,
    locked_until TEXT,
    last_at      TEXT NOT NULL,
    PRIMARY KEY (username, remote)
);

-- Protokoll; seq hält die Reihenfolge
CREATE TABLE audit_log (
    id      TEXT PRIMARY KEY,
    seq     INTEGER NOT NULL UNIQUE,
    time    TEXT NOT NULL,
    user_id TEXT REFERENCES users (id),
    action  TEXT NOT NULL,
    object  TEXT NOT NULL,
    detail  TEXT NOT NULL,
    remote  TEXT NOT NULL
);

-- Wer hat geändert; NULL bei Werten aus der Zeit vor der Anmeldung
ALTER TABLE attribute_values ADD COLUMN changed_by TEXT REFERENCES users (id);
ALTER TABLE relation_values ADD COLUMN changed_by TEXT REFERENCES users (id);
ALTER TABLE import_log ADD COLUMN user_id TEXT REFERENCES users (id);

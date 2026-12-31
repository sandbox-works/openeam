-- Migration 5: Dienstkonten und Zugangsschlüssel für andere Programme
-- (/api/v1). Nur Typen und Syntax, die
-- auch PostgreSQL versteht. Zeitpunkte als Text RFC 3339, NULL = keiner.

-- Kontotyp: Personen melden sich an, Dienstkonten haben kein Passwort
-- und tragen nur Zugangsschlüssel. Die Spalte role bleibt Pflicht (Prüfregel
-- aus Migration 2); bei Dienstkonten steht dort leser, sie zählt aber nicht.
ALTER TABLE users ADD COLUMN kind TEXT NOT NULL DEFAULT 'person' CHECK (kind IN ('person', 'dienst'));

-- Zugangsschlüssel. id ist das Kennzeichen (nicht geheim),
-- secret_hash der SHA-256 des ganzen Schlüssels. source ist der Name
-- der Quelle, an die ein Lieferschlüssel gebunden ist, bewusst ohne
-- Fremdschlüssel: "Alle Daten löschen" leert die Quellen, die Schlüssel
-- bleiben wie die Konten. types: erlaubte Elementtypen, durch Komma
-- getrennt, leer = alle.
CREATE TABLE api_tokens (
    id                TEXT PRIMARY KEY,
    user_id           TEXT NOT NULL REFERENCES users (id),
    label             TEXT NOT NULL,
    role              TEXT NOT NULL CHECK (role IN ('lesen', 'liefern')),
    source            TEXT NOT NULL DEFAULT '',
    types             TEXT NOT NULL DEFAULT '',
    secret_hash       TEXT NOT NULL,
    created_at        TEXT NOT NULL,
    created_by        TEXT NOT NULL REFERENCES users (id),
    expires_at        TEXT NOT NULL,
    revoked_at        TEXT,
    revoked_by        TEXT REFERENCES users (id),
    expiry_noted_at   TEXT,
    rejected_noted_at TEXT,
    last_used_at      TEXT,
    last_used_from    TEXT NOT NULL DEFAULT ''
);
CREATE INDEX api_tokens_user ON api_tokens (user_id);

-- Quelle, die eine Beziehung angelegt hat; leer bei Beziehungen aus
-- der Zeit davor. Nur diese Quelle darf sie über die Schnittstelle löschen.
ALTER TABLE relations ADD COLUMN created_by_source TEXT REFERENCES sources (id);

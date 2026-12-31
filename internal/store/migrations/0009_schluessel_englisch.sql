-- Migration 9: gespeicherte Schlüssel englisch.
-- Typen, Felder, Auswahlwerte, Beziehungstypen und -attribute, Rollen,
-- Konto-, Schlüssel- und Pflegendenarten, Wege, Art im Importprotokoll,
-- Anmeldeart, Protokollarten und die Quelle „manuell“ bekommen ihren
-- englischen Schlüssel nach einer festen Tabelle alt → neu. Freitext, Namen,
-- Kennungen und die Kurztexte im Protokoll bleiben, wie sie sind.
-- Gespeicherte Spaltenzuordnungen werden verworfen; der Assistent
-- schlägt bei der nächsten Datei neu vor. Die Spalte mandant heißt tenant.
--
-- Prüfregeln (CHECK) lassen sich in SQLite nicht ändern; die Tabellen mit
-- Prüfregeln werden neu angelegt und umkopiert (users, api_tokens,
-- attribute_values, relation_values, import_log, element_maintainers).
-- Das Programm schaltet dafür die Fremdschlüsselprüfung während der
-- Migration ab und prüft danach mit PRAGMA foreign_key_check
-- (store_sqlite.go, migrate). Werte ohne Eintrag in der Tabelle bleiben
-- unverändert (ELSE).
-- Nur Syntax, die auch PostgreSQL versteht, außer dem Umkopieren.

-- Elementtypen
UPDATE elements SET type = CASE type
    WHEN 'strategie' THEN 'strategy'
    WHEN 'faehigkeit' THEN 'capability'
    WHEN 'anwendung' THEN 'application'
    WHEN 'it' THEN 'it_system'
    WHEN 'fachbereich' THEN 'business_unit'
    WHEN 'vorhaben' THEN 'initiative'
    WHEN 'standort' THEN 'location'
    WHEN 'daten' THEN 'data_object'
    ELSE type END;

-- Beziehungstypen; die Kennung einer Beziehung beginnt mit ihrem Typ (Typ|Von|Nach)
UPDATE relation_values SET relation_id = 'supports' || substr(relation_id, 12) WHERE substr(relation_id, 1, 12) = 'unterstützt|';
UPDATE relation_values SET relation_id = 'runs_on' || substr(relation_id, 10) WHERE substr(relation_id, 1, 10) = 'läuft auf|';
UPDATE relation_values SET relation_id = 'contributes_to' || substr(relation_id, 13) WHERE substr(relation_id, 1, 13) = 'trägt bei zu|';
UPDATE relation_values SET relation_id = 'exchanges_data_with' || substr(relation_id, 22) WHERE substr(relation_id, 1, 22) = 'tauscht Daten aus mit|';
UPDATE relation_values SET relation_id = 'depends_on' || substr(relation_id, 13) WHERE substr(relation_id, 1, 13) = 'hängt ab von|';
UPDATE relation_values SET relation_id = 'replaces' || substr(relation_id, 8) WHERE substr(relation_id, 1, 8) = 'löst ab|';
UPDATE relation_values SET relation_id = 'part_of' || substr(relation_id, 13) WHERE substr(relation_id, 1, 13) = 'ist Teil von|';
UPDATE relation_values SET relation_id = 'processes' || substr(relation_id, 12) WHERE substr(relation_id, 1, 12) = 'verarbeitet|';
UPDATE relation_values SET relation_id = 'affects' || substr(relation_id, 9) WHERE substr(relation_id, 1, 9) = 'betrifft|';
UPDATE relation_values SET relation_id = 'serves' || substr(relation_id, 6) WHERE substr(relation_id, 1, 6) = 'dient|';
UPDATE relation_values SET relation_id = 'located_in' || substr(relation_id, 17) WHERE substr(relation_id, 1, 17) = 'befindet sich in|';
UPDATE relation_values SET relation_id = 'performs' || substr(relation_id, 10) WHERE substr(relation_id, 1, 10) = 'führt aus|';
UPDATE relation_values SET relation_id = 'uses' || substr(relation_id, 6) WHERE substr(relation_id, 1, 6) = 'nutzt|';
UPDATE relations SET id = 'supports' || substr(id, 12), type = 'supports' WHERE type = 'unterstützt' AND substr(id, 1, 12) = 'unterstützt|';
UPDATE relations SET id = 'runs_on' || substr(id, 10), type = 'runs_on' WHERE type = 'läuft auf' AND substr(id, 1, 10) = 'läuft auf|';
UPDATE relations SET id = 'contributes_to' || substr(id, 13), type = 'contributes_to' WHERE type = 'trägt bei zu' AND substr(id, 1, 13) = 'trägt bei zu|';
UPDATE relations SET id = 'exchanges_data_with' || substr(id, 22), type = 'exchanges_data_with' WHERE type = 'tauscht Daten aus mit' AND substr(id, 1, 22) = 'tauscht Daten aus mit|';
UPDATE relations SET id = 'depends_on' || substr(id, 13), type = 'depends_on' WHERE type = 'hängt ab von' AND substr(id, 1, 13) = 'hängt ab von|';
UPDATE relations SET id = 'replaces' || substr(id, 8), type = 'replaces' WHERE type = 'löst ab' AND substr(id, 1, 8) = 'löst ab|';
UPDATE relations SET id = 'part_of' || substr(id, 13), type = 'part_of' WHERE type = 'ist Teil von' AND substr(id, 1, 13) = 'ist Teil von|';
UPDATE relations SET id = 'processes' || substr(id, 12), type = 'processes' WHERE type = 'verarbeitet' AND substr(id, 1, 12) = 'verarbeitet|';
UPDATE relations SET id = 'affects' || substr(id, 9), type = 'affects' WHERE type = 'betrifft' AND substr(id, 1, 9) = 'betrifft|';
UPDATE relations SET id = 'serves' || substr(id, 6), type = 'serves' WHERE type = 'dient' AND substr(id, 1, 6) = 'dient|';
UPDATE relations SET id = 'located_in' || substr(id, 17), type = 'located_in' WHERE type = 'befindet sich in' AND substr(id, 1, 17) = 'befindet sich in|';
UPDATE relations SET id = 'performs' || substr(id, 10), type = 'performs' WHERE type = 'führt aus' AND substr(id, 1, 10) = 'führt aus|';
UPDATE relations SET id = 'uses' || substr(id, 6), type = 'uses' WHERE type = 'nutzt' AND substr(id, 1, 6) = 'nutzt|';
UPDATE relations SET type = CASE type
    WHEN 'unterstützt' THEN 'supports'
    WHEN 'läuft auf' THEN 'runs_on'
    WHEN 'trägt bei zu' THEN 'contributes_to'
    WHEN 'tauscht Daten aus mit' THEN 'exchanges_data_with'
    WHEN 'hängt ab von' THEN 'depends_on'
    WHEN 'löst ab' THEN 'replaces'
    WHEN 'ist Teil von' THEN 'part_of'
    WHEN 'verarbeitet' THEN 'processes'
    WHEN 'betrifft' THEN 'affects'
    WHEN 'dient' THEN 'serves'
    WHEN 'befindet sich in' THEN 'located_in'
    WHEN 'führt aus' THEN 'performs'
    WHEN 'nutzt' THEN 'uses'
    ELSE type END;

-- Werte an Elementen: Feld, Auswahlwert je Feld, Weg
CREATE TABLE attribute_values_new (
    element_id TEXT NOT NULL REFERENCES elements (id) ON DELETE CASCADE,
    attribute  TEXT NOT NULL,
    source_id  TEXT NOT NULL REFERENCES sources (id),
    value      TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    changed_by TEXT REFERENCES users (id),
    via        TEXT NOT NULL DEFAULT '' CHECK (via IN ('', 'delivery')),
    PRIMARY KEY (element_id, attribute, source_id)
);
INSERT INTO attribute_values_new (element_id, attribute, source_id, value, updated_at, changed_by, via)
SELECT element_id,
    CASE attribute
        WHEN 'ADM-Phase' THEN 'adm_phase'
        WHEN 'Kürzel' THEN 'abbreviation'
        WHEN 'Anschrift oder Region' THEN 'address_or_region'
        WHEN 'Anwendungstyp' THEN 'application_type'
        WHEN 'Fachlich Verantwortlicher' THEN 'business_owner'
        WHEN 'Fachlicher Zweck' THEN 'business_purpose'
        WHEN 'Fähigkeitsart' THEN 'capability_kind'
        WHEN 'Kritikalität' THEN 'criticality'
        WHEN 'Datenklasse' THEN 'data_class'
        WHEN 'Beschreibung' THEN 'description'
        WHEN 'Gerätetyp' THEN 'device_type'
        WHEN 'Ende' THEN 'end_date'
        WHEN 'Umgebung' THEN 'environment'
        WHEN 'Hierarchieebene' THEN 'hierarchy_level'
        WHEN 'Interner Support bis' THEN 'internal_support_until'
        WHEN 'Typ' THEN 'kind'
        WHEN 'Lebenszyklusstatus' THEN 'lifecycle_status'
        WHEN 'Standorttyp' THEN 'location_type'
        WHEN 'Reifegrad' THEN 'maturity'
        WHEN 'Name' THEN 'name'
        WHEN 'Betriebsart' THEN 'operating_mode'
        WHEN 'Betreiber' THEN 'operator'
        WHEN 'Betriebssystem und Version' THEN 'os_and_version'
        WHEN 'Priorität' THEN 'priority'
        WHEN 'Schutzbedarf' THEN 'protection_need'
        WHEN 'Anschaffungsdatum' THEN 'purchase_date'
        WHEN 'Verantwortlich' THEN 'responsible'
        WHEN 'Aufbewahrungsdauer' THEN 'retention_period'
        WHEN 'Seriennummer' THEN 'serial_number'
        WHEN 'Beginn' THEN 'start_date'
        WHEN 'Zustand' THEN 'state'
        WHEN 'Status' THEN 'status'
        WHEN 'Strategische Bedeutung' THEN 'strategic_importance'
        WHEN 'Support und Betrieb' THEN 'support_and_operations'
        WHEN 'Systemart' THEN 'system_kind'
        WHEN 'Gültig von' THEN 'valid_from'
        WHEN 'Gültig bis' THEN 'valid_until'
        WHEN 'Hersteller' THEN 'vendor'
        WHEN 'Hersteller und Modell' THEN 'vendor_and_model'
        WHEN 'Herstellersupport bis' THEN 'vendor_support_until'
        WHEN 'Version' THEN 'version'
        WHEN 'Garantie bis' THEN 'warranty_until'
        ELSE attribute END,
    source_id,
    CASE
        WHEN attribute = 'Lebenszyklusstatus' AND value = 'In Planung' THEN 'planned'
        WHEN attribute = 'Lebenszyklusstatus' AND value = 'Aktiv' THEN 'active'
        WHEN attribute = 'Lebenszyklusstatus' AND value = 'Auslaufend' THEN 'phasing_out'
        WHEN attribute = 'Lebenszyklusstatus' AND value = 'Außer Betrieb' THEN 'retired'
        WHEN attribute = 'Zustand' AND value = 'Ist' THEN 'current'
        WHEN attribute = 'Zustand' AND value = 'Soll' THEN 'target'
        WHEN attribute = 'Zustand' AND value = 'Übergang' THEN 'transition'
        WHEN attribute = 'Kritikalität' AND value = 'unkritisch' THEN 'low'
        WHEN attribute = 'Kritikalität' AND value = 'wichtig' THEN 'important'
        WHEN attribute = 'Kritikalität' AND value = 'geschäftskritisch' THEN 'business_critical'
        WHEN attribute = 'Typ' AND value = 'Ziel' THEN 'goal'
        WHEN attribute = 'Priorität' AND value = 'hoch' THEN 'high'
        WHEN attribute = 'Priorität' AND value = 'mittel' THEN 'medium'
        WHEN attribute = 'Priorität' AND value = 'niedrig' THEN 'low'
        WHEN attribute = 'Strategische Bedeutung' AND value = 'differenzierend' THEN 'differentiating'
        WHEN attribute = 'Strategische Bedeutung' AND value = 'Standard' THEN 'standard'
        WHEN attribute = 'Strategische Bedeutung' AND value = 'Pflichtaufgabe' THEN 'mandatory'
        WHEN attribute = 'Fähigkeitsart' AND value = 'operativ' THEN 'operational'
        WHEN attribute = 'Fähigkeitsart' AND value = 'steuernd' THEN 'steering'
        WHEN attribute = 'Fähigkeitsart' AND value = 'dynamisch' THEN 'dynamic'
        WHEN attribute = 'Umgebung' AND value = 'Produktion' THEN 'production'
        WHEN attribute = 'Umgebung' AND value = 'Test' THEN 'test'
        WHEN attribute = 'Umgebung' AND value = 'Entwicklung' THEN 'development'
        WHEN attribute = 'Umgebung' AND value = 'Abnahme' THEN 'acceptance'
        WHEN attribute = 'Status' AND value = 'geplant' THEN 'planned'
        WHEN attribute = 'Status' AND value = 'in Umsetzung' THEN 'in_progress'
        WHEN attribute = 'Status' AND value = 'abgeschlossen' THEN 'completed'
        WHEN attribute = 'Status' AND value = 'zurückgestellt' THEN 'on_hold'
        WHEN attribute = 'Standorttyp' AND value = 'Rechenzentrum' THEN 'data_center'
        WHEN attribute = 'Standorttyp' AND value = 'Cloud-Region' THEN 'cloud_region'
        WHEN attribute = 'Standorttyp' AND value = 'Büro' THEN 'office'
        WHEN attribute = 'Standorttyp' AND value = 'Außenstelle' THEN 'branch'
        WHEN attribute = 'Datenklasse' AND value = 'personenbezogen' THEN 'personal'
        WHEN attribute = 'Datenklasse' AND value = 'vertraulich' THEN 'confidential'
        WHEN attribute = 'Datenklasse' AND value = 'intern' THEN 'internal'
        WHEN attribute = 'Datenklasse' AND value = 'öffentlich' THEN 'public'
        WHEN attribute = 'Schutzbedarf' AND value = 'hoch' THEN 'high'
        WHEN attribute = 'Schutzbedarf' AND value = 'sehr hoch' THEN 'very_high'
        ELSE value END,
    updated_at, changed_by,
    CASE via
        WHEN 'lieferung' THEN 'delivery'
        ELSE via END
FROM attribute_values;
DROP TABLE attribute_values;
ALTER TABLE attribute_values_new RENAME TO attribute_values;

-- Werte an Beziehungen
CREATE TABLE relation_values_new (
    relation_id TEXT NOT NULL REFERENCES relations (id) ON DELETE CASCADE,
    attribute   TEXT NOT NULL,
    source_id   TEXT NOT NULL REFERENCES sources (id),
    value       TEXT NOT NULL,
    updated_at  TEXT NOT NULL,
    changed_by  TEXT REFERENCES users (id),
    via         TEXT NOT NULL DEFAULT '' CHECK (via IN ('', 'delivery')),
    PRIMARY KEY (relation_id, attribute, source_id)
);
INSERT INTO relation_values_new (relation_id, attribute, source_id, value, updated_at, changed_by, via)
SELECT relation_id,
    CASE attribute
        WHEN 'Richtung' THEN 'direction'
        WHEN 'Protokoll' THEN 'protocol'
        WHEN 'Austauschformat' THEN 'exchange_format'
        WHEN 'Art und Takt' THEN 'mode_and_frequency'
        WHEN 'Ausgetauschte Datenobjekte' THEN 'data_objects'
        WHEN 'Beschreibung' THEN 'description'
        WHEN 'Wirkung' THEN 'effect'
        ELSE attribute END,
    source_id,
    CASE
        WHEN attribute = 'Wirkung' AND value = 'neu' THEN 'new'
        WHEN attribute = 'Wirkung' AND value = 'ändert' THEN 'changes'
        WHEN attribute = 'Wirkung' AND value = 'löst ab' THEN 'replaces'
        WHEN attribute = 'Wirkung' AND value = 'außer Betrieb' THEN 'retires'
        ELSE value END,
    updated_at, changed_by,
    CASE via
        WHEN 'lieferung' THEN 'delivery'
        ELSE via END
FROM relation_values;
DROP TABLE relation_values;
ALTER TABLE relation_values_new RENAME TO relation_values;

-- Importprotokoll: Ziel (Elementtyp), Art
CREATE TABLE import_log_new (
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
    conflict_count  INTEGER NOT NULL,
    user_id         TEXT REFERENCES users (id),
    kind            TEXT NOT NULL DEFAULT 'import' CHECK (kind IN ('import', 'delivery'))
);
INSERT INTO import_log_new (id, seq, time, file, sheet, source_id, target, new_count, changed_count, unchanged_count,
    error_count, conflict_count, user_id, kind)
SELECT id, seq, time, file, sheet, source_id,
    CASE target
        WHEN 'strategie' THEN 'strategy'
        WHEN 'faehigkeit' THEN 'capability'
        WHEN 'anwendung' THEN 'application'
        WHEN 'it' THEN 'it_system'
        WHEN 'fachbereich' THEN 'business_unit'
        WHEN 'vorhaben' THEN 'initiative'
        WHEN 'standort' THEN 'location'
        WHEN 'daten' THEN 'data_object'
        ELSE target END,
    new_count, changed_count, unchanged_count, error_count, conflict_count, user_id,
    CASE kind
        WHEN 'lieferung' THEN 'delivery'
        ELSE kind END
FROM import_log;
DROP TABLE import_log;
ALTER TABLE import_log_new RENAME TO import_log;

-- Konten: Rolle, Kontoart, Anmeldeart
CREATE TABLE users_new (
    id                   TEXT PRIMARY KEY,
    username             TEXT NOT NULL UNIQUE,
    display_name         TEXT NOT NULL,
    role                 TEXT NOT NULL CHECK (role IN ('reader', 'architect', 'admin', 'maintainer')),
    password_hash        TEXT NOT NULL,
    active               BOOLEAN NOT NULL,
    auth_source          TEXT NOT NULL DEFAULT 'local',
    external_id          TEXT NOT NULL DEFAULT '',
    created_at           TEXT NOT NULL,
    last_login_at        TEXT,
    must_change_password BOOLEAN NOT NULL DEFAULT 0,
    kind                 TEXT NOT NULL DEFAULT 'person' CHECK (kind IN ('person', 'service'))
);
INSERT INTO users_new (id, username, display_name, role, password_hash, active, auth_source, external_id, created_at,
    last_login_at, must_change_password, kind)
SELECT id, username, display_name,
    CASE role
        WHEN 'leser' THEN 'reader'
        WHEN 'pfleger' THEN 'maintainer'
        WHEN 'architekt' THEN 'architect'
        WHEN 'administrator' THEN 'admin'
        ELSE role END,
    password_hash, active,
    CASE auth_source
        WHEN 'lokal' THEN 'local'
        ELSE auth_source END,
    external_id, created_at, last_login_at, must_change_password,
    CASE kind
        WHEN 'dienst' THEN 'service'
        ELSE kind END
FROM users;
DROP TABLE users;
ALTER TABLE users_new RENAME TO users;

-- Zugangsschlüssel: Rolle, erlaubte Elementtypen (durch Komma getrennt)
CREATE TABLE api_tokens_new (
    id                TEXT PRIMARY KEY,
    user_id           TEXT NOT NULL REFERENCES users (id),
    label             TEXT NOT NULL,
    role              TEXT NOT NULL CHECK (role IN ('read', 'deliver')),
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
INSERT INTO api_tokens_new (id, user_id, label, role, source, types, secret_hash, created_at, created_by, expires_at,
    revoked_at, revoked_by, expiry_noted_at, rejected_noted_at, last_used_at, last_used_from)
SELECT id, user_id, label,
    CASE role
        WHEN 'lesen' THEN 'read'
        WHEN 'liefern' THEN 'deliver'
        ELSE role END,
    source,
    CASE WHEN types = '' THEN '' ELSE substr(replace(replace(replace(replace(replace(replace(replace(replace(',' || types || ',', ',strategie,', ',strategy,'), ',faehigkeit,', ',capability,'), ',anwendung,', ',application,'), ',it,', ',it_system,'), ',fachbereich,', ',business_unit,'), ',vorhaben,', ',initiative,'), ',standort,', ',location,'), ',daten,', ',data_object,'), 2, length(replace(replace(replace(replace(replace(replace(replace(replace(',' || types || ',', ',strategie,', ',strategy,'), ',faehigkeit,', ',capability,'), ',anwendung,', ',application,'), ',it,', ',it_system,'), ',fachbereich,', ',business_unit,'), ',vorhaben,', ',initiative,'), ',standort,', ',location,'), ',daten,', ',data_object,')) - 2) END,
    secret_hash, created_at, created_by, expires_at, revoked_at, revoked_by, expiry_noted_at, rejected_noted_at,
    last_used_at, last_used_from
FROM api_tokens;
DROP TABLE api_tokens;
ALTER TABLE api_tokens_new RENAME TO api_tokens;
CREATE INDEX api_tokens_user ON api_tokens (user_id);

-- Pflegende Konten: Art
CREATE TABLE element_maintainers_new (
    element_id TEXT NOT NULL REFERENCES elements(id) ON DELETE CASCADE,
    kind       TEXT NOT NULL CHECK (kind IN ('account', 'business_unit')),
    ref        TEXT NOT NULL,
    created_at TEXT NOT NULL,
    created_by TEXT REFERENCES users(id),
    PRIMARY KEY (element_id, kind, ref)
);
INSERT INTO element_maintainers_new (element_id, kind, ref, created_at, created_by)
SELECT element_id,
    CASE kind
        WHEN 'konto' THEN 'account'
        WHEN 'fachbereich' THEN 'business_unit'
        ELSE kind END,
    ref, created_at, created_by
FROM element_maintainers;
DROP TABLE element_maintainers;
ALTER TABLE element_maintainers_new RENAME TO element_maintainers;
CREATE INDEX element_maintainers_ref ON element_maintainers (kind, ref);

-- Quelle der Handeingaben
UPDATE sources SET name = 'manual' WHERE name = 'manuell';

-- Protokollarten (die Kurztexte bleiben)
UPDATE audit_log SET action = CASE action
    WHEN 'anmelden' THEN 'login'
    WHEN 'anmelden-fehlgeschlagen' THEN 'login_failed'
    WHEN 'abmelden' THEN 'logout'
    WHEN 'passwort-ändern' THEN 'password_changed'
    WHEN 'einrichten' THEN 'setup'
    WHEN 'konto-anlegen' THEN 'account_created'
    WHEN 'konto-ändern' THEN 'account_changed'
    WHEN 'notweg-passwort' THEN 'emergency_password'
    WHEN 'notweg-sperre' THEN 'emergency_unlock'
    WHEN 'dienstkonto-anlegen' THEN 'service_account_created'
    WHEN 'dienstkonto-ändern' THEN 'service_account_changed'
    WHEN 'schlüssel-anlegen' THEN 'token_created'
    WHEN 'schlüssel-ändern' THEN 'token_changed'
    WHEN 'schlüssel-sperren' THEN 'token_revoked'
    WHEN 'schlüssel-läuft-ab' THEN 'token_expiring'
    WHEN 'schlüssel-abgelehnt' THEN 'token_rejected'
    WHEN 'schlüssel-fehlversuche' THEN 'token_failures'
    WHEN 'feld-ändern' THEN 'field_changed'
    WHEN 'feld-verwerfen' THEN 'field_discarded'
    WHEN 'element-anlegen' THEN 'element_created'
    WHEN 'element-löschen' THEN 'element_deleted'
    WHEN 'beziehung-anlegen' THEN 'relation_created'
    WHEN 'beziehung-löschen' THEN 'relation_deleted'
    WHEN 'pflegende-ändern' THEN 'maintainers_changed'
    WHEN 'priorität-ändern' THEN 'priority_changed'
    WHEN 'api-liefern' THEN 'api_delivery'
    WHEN 'api-zurückziehen' THEN 'api_withdrawal'
    WHEN 'sicherung' THEN 'backup'
    WHEN 'alles-löschen' THEN 'reset_all'
    ELSE action END;

-- Gespeicherte Spaltenzuordnungen verwerfen
DELETE FROM column_mappings;

-- Mandant (ruhend)
ALTER TABLE elements RENAME COLUMN mandant TO tenant;
ALTER TABLE relations RENAME COLUMN mandant TO tenant;

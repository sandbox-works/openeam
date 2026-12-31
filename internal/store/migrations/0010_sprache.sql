-- Migration 10: Sprache.
-- users.language: gewählte Sprache des Kontos (Name der Sprachdatei, etwa
-- 'de' oder 'en'); leer = nicht gewählt, dann gilt die Sprache des Browsers,
-- sonst Deutsch.
-- audit_log.detail_msg: Kurztext als Schlüssel und Werte (JSON), damit die
-- Protokollseite ihn in der Sprache der lesenden Person zeigt. detail
-- bleibt der Text, wie er geschrieben wurde; alte Einträge haben nur ihn.
-- Nur Syntax, die auch PostgreSQL versteht.

ALTER TABLE users ADD COLUMN language TEXT NOT NULL DEFAULT '';
ALTER TABLE audit_log ADD COLUMN detail_msg TEXT NOT NULL DEFAULT '';

-- Migration 6: Weg eines Werts und Art eines Eintrags im Importprotokoll.
-- Lieferungen über die Schnittstelle (/api/v1, Lieferschlüssel) heißen in
-- Seitenfenster und Importprotokoll „Lieferung“, Dateiimporte „Import“.
-- Nur Typen und Syntax, die auch PostgreSQL versteht.

-- via: '' = Dateiimport oder Eingabe in der Oberfläche, 'lieferung' = über
-- die Schnittstelle geliefert
ALTER TABLE attribute_values ADD COLUMN via TEXT NOT NULL DEFAULT '' CHECK (via IN ('', 'lieferung'));
ALTER TABLE relation_values ADD COLUMN via TEXT NOT NULL DEFAULT '' CHECK (via IN ('', 'lieferung'));

-- kind: 'import' = Dateiimport (Oberfläche oder Schnittstelle),
-- 'lieferung' = Sammellieferung über die Schnittstelle
ALTER TABLE import_log ADD COLUMN kind TEXT NOT NULL DEFAULT 'import' CHECK (kind IN ('import', 'lieferung'));

-- Bisher konnten Dienstkonten nur liefern (Dateiimport über die
-- Schnittstelle kommt erst mit dieser Fassung). Was sie geschrieben haben,
-- ist also geliefert.
UPDATE attribute_values SET via = 'lieferung' WHERE changed_by IN (SELECT id FROM users WHERE kind = 'dienst');
UPDATE relation_values SET via = 'lieferung' WHERE changed_by IN (SELECT id FROM users WHERE kind = 'dienst');
UPDATE import_log SET kind = 'lieferung' WHERE user_id IN (SELECT id FROM users WHERE kind = 'dienst');

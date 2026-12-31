-- Migration 7: Das Feld „Organisation“ heißt „Mandant“ (Festlegung vom
-- 07.11.2026), damit es nicht mit dem Elementtyp Fachbereich
-- verwechselt wird. Es bleibt ruhend und wird vom Programm weder
-- gelesen noch geschrieben; Werte bleiben unverändert.
-- Nur Syntax, die auch PostgreSQL versteht.

ALTER TABLE elements RENAME COLUMN organisation TO mandant;
ALTER TABLE relations RENAME COLUMN organisation TO mandant;

-- Migration 8: „Pflegende Konten“ je Element.
-- Eigene Tabelle statt Attributwert: Rechte haben keine Quelle und keine
-- Priorität und lassen sich weder importieren noch liefern.
-- kind 'konto': ref ist die Konto-ID; kind 'fachbereich' ist für eine
-- spätere Kombination vorbereitet, ref ist dann die
-- Kennung eines Fachbereichs. Mit dem Element verschwinden seine Einträge.
-- Nur Syntax, die auch PostgreSQL versteht.

CREATE TABLE element_maintainers (
    element_id TEXT NOT NULL REFERENCES elements(id) ON DELETE CASCADE,
    kind       TEXT NOT NULL CHECK (kind IN ('konto', 'fachbereich')),
    ref        TEXT NOT NULL,
    created_at TEXT NOT NULL,
    created_by TEXT REFERENCES users(id),
    PRIMARY KEY (element_id, kind, ref)
);
CREATE INDEX element_maintainers_ref ON element_maintainers (kind, ref);

-- Migration 11: plan states.
-- A plan state is a named transition: name, reference date, description.
-- It stores only the date, never a copy of the landscape; its content is
-- the target state at ref_date. No source and no priority,
-- so it is neither imported nor delivered; no tenant.
-- name_key is the folded name (model.PlanNameKey: lower case, also umlauts,
-- white space collapsed), because lower() in SQLite knows only ASCII.
-- No reference to elements: deleting an element leaves plan states alone.
-- Only additions, existing data stay unchanged. Syntax that PostgreSQL
-- understands as well.

CREATE TABLE plan_states (
    id          TEXT PRIMARY KEY,
    name        TEXT NOT NULL,
    name_key    TEXT NOT NULL UNIQUE,
    ref_date    TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    created_at  TEXT NOT NULL,
    created_by  TEXT REFERENCES users(id),
    changed_at  TEXT NOT NULL,
    changed_by  TEXT REFERENCES users(id)
);
CREATE INDEX plan_states_date ON plan_states (ref_date);

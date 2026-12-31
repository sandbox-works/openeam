-- Migration 13: note after a start password set by the administration of
-- the program (multi-tenant mode). Empty = no
-- note; otherwise the time the start password was set. The person sees the
-- note after signing in until they confirm it. Used only in the central
-- file; in a data file (mirror) and in single mode it stays empty.
ALTER TABLE users ADD COLUMN password_reset_at TEXT NOT NULL DEFAULT '';

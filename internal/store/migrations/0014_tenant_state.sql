-- Migration 14: state of a tenant (multi-tenant mode). Used only
-- in the central file; in a data file and in single mode the table tenants
-- stays empty. Only additions, existing tenants become active with
-- generation 0.
--
-- status: active, archived (not usable, memberships rest) or deleted (file
-- gone, number never given again); generation: counts the times the data
-- file was replaced (restore, reset), so that a window of the tenant with
-- an older generation is told to reload; archived_at, deleted_at: time of
-- the step, empty if not.
ALTER TABLE tenants ADD COLUMN status TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'archived', 'deleted'));
ALTER TABLE tenants ADD COLUMN generation INTEGER NOT NULL DEFAULT 0;
ALTER TABLE tenants ADD COLUMN archived_at TEXT NOT NULL DEFAULT '';
ALTER TABLE tenants ADD COLUMN deleted_at TEXT NOT NULL DEFAULT '';

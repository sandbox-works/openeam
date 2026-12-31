-- Migration 12: multi-tenant mode. One series for every file:
-- the central file uses the account tables and the new tenant tables, a
-- tenant data file the landscape tables and users as a mirror of the
-- members; the tables of the other side stay empty (checked by tests).
-- In single mode the one file is both and nothing here is used.
-- Only additions, existing data stay unchanged.

-- Tenants: running number, never reused (AUTOINCREMENT); the file name
-- comes only from the number (tenants/000001.db), never from the name.
CREATE TABLE tenants (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    name       TEXT NOT NULL UNIQUE,
    created_at TEXT NOT NULL
);

-- Membership of an account in a tenant with the role in that tenant.
CREATE TABLE tenant_members (
    tenant_id INTEGER NOT NULL REFERENCES tenants (id),
    user_id   TEXT NOT NULL REFERENCES users (id),
    role      TEXT NOT NULL CHECK (role IN ('reader', 'architect', 'admin', 'maintainer')),
    since     TEXT NOT NULL,
    PRIMARY KEY (tenant_id, user_id)
);
CREATE INDEX tenant_members_user ON tenant_members (user_id);

-- Active tenant of a session (0 = none chosen, or single mode), last
-- tenant of an account (preselected on the choice page), tenant of an
-- access key.
ALTER TABLE sessions ADD COLUMN tenant_id INTEGER NOT NULL DEFAULT 0;
ALTER TABLE users ADD COLUMN last_tenant INTEGER NOT NULL DEFAULT 0;
ALTER TABLE api_tokens ADD COLUMN tenant_id INTEGER NOT NULL DEFAULT 0;

-- What the file is: no row = single mode (every file before migration 12);
-- 'central' = central file, 'tenant' = data file of tenant tenant_id. A
-- file is never opened in the other role.
CREATE TABLE file_role (
    id        INTEGER PRIMARY KEY CHECK (id = 1),
    kind      TEXT NOT NULL CHECK (kind IN ('central', 'tenant')),
    tenant_id INTEGER NOT NULL DEFAULT 0
);

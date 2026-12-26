-- SPDX-License-Identifier: AGPL-3.0-or-later
-- 0001_init: meta key/value table for schema-adjacent state
-- (sync cursor, last scan timestamp, etc.).

CREATE TABLE meta (
    key   TEXT PRIMARY KEY,
    value TEXT NOT NULL
);

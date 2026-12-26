-- SPDX-License-Identifier: AGPL-3.0-or-later
-- 0007_track_locked: manual-edit lock flag.
-- When locked=1, the scanner skips overwriting metadata fields (title,
-- artist, album, ...) from disk tags. Filesystem fields (size/mtime/format)
-- still refresh. Unlock re-extracts from the file.

ALTER TABLE tracks ADD COLUMN locked INTEGER NOT NULL DEFAULT 0;

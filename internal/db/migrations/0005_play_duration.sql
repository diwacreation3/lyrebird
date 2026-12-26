-- SPDX-License-Identifier: AGPL-3.0-or-later
-- 0005_play_duration: store the track duration reported at play time so
-- the top-artists query can apply the play-count threshold without
-- needing tracks.duration_ms (which the scanner does not populate).

ALTER TABLE play_history ADD COLUMN duration_ms INTEGER NOT NULL DEFAULT 0;

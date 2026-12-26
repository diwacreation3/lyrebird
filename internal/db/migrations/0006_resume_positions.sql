-- SPDX-License-Identifier: AGPL-3.0-or-later
-- 0006_resume_positions: per-user, per-track last playback position.
-- Powers "resume where you left off" and cross-device continue-listening.
-- Current state (upsert), not an event log — play_history covers that.

CREATE TABLE resume_positions (
    user_id     TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    track_id    TEXT NOT NULL REFERENCES tracks(id) ON DELETE CASCADE,
    position_ms INTEGER NOT NULL,
    updated_at  INTEGER NOT NULL,
    PRIMARY KEY (user_id, track_id)
);

CREATE INDEX idx_resume_positions_user_time ON resume_positions(user_id, updated_at DESC);

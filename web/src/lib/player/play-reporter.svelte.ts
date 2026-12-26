// SPDX-License-Identifier: AGPL-3.0-or-later
// Watches player/queue state and reports plays (POST /api/v1/play).
// Accumulates ms_played while playing; flushes on track change, track end,
// and page unload. Micro-plays under MIN_REPORT_MS are dropped.

import { api } from '../api.js';
import { player } from './player.svelte.js';
import { queue } from './queue.svelte.js';
import { getDuration } from './duration.js';

const MIN_REPORT_MS = 3000;

class PlayReporter {
	#initialized = false;
	#lastTrackId: string | null = null;
	#playStartAt = 0;
	#accumulatedMs = 0;
	#durationMs = 0;

	init(): void {
		if (this.#initialized || typeof window === 'undefined') return;
		this.#initialized = true;

		// Track change — flush previous, prime new duration.
		$effect.root(() => {
			$effect(() => {
				const cur = queue.current;
				const id = cur?.id ?? null;
				if (id === this.#lastTrackId) return;
				this.#flush();
				this.#lastTrackId = id;
				this.#accumulatedMs = 0;
				this.#playStartAt = 0;
				this.#durationMs = 0;
				if (cur) {
					void getDuration(cur.streamUrl).then((d) => {
						if (queue.current?.id === id && d) {
							this.#durationMs = Math.round(d * 1000);
						}
					});
				}
			});

			// Playing state — accumulate time while playing.
			$effect(() => {
				if (player.playing) {
					if (this.#playStartAt === 0) this.#playStartAt = Date.now();
				} else if (this.#playStartAt > 0) {
					this.#accumulatedMs += Date.now() - this.#playStartAt;
					this.#playStartAt = 0;
				}
			});
		});

		// Natural end — flush. Also handles repeat-one loops (same track replays).
		player.onEnded(() => {
			this.#flush();
			if (queue.current) {
				this.#accumulatedMs = 0;
				this.#playStartAt = 0;
			}
		});

		// Tab close / navigate away — beacon so the report survives unload.
		window.addEventListener('pagehide', () => {
			this.#flush({ beacon: true });
		});
	}

	#flush(opts: { beacon?: boolean } = {}): void {
		const trackId = this.#lastTrackId;
		if (!trackId) return;

		let ms = this.#accumulatedMs;
		if (this.#playStartAt > 0) ms += Date.now() - this.#playStartAt;

		this.#accumulatedMs = 0;
		this.#playStartAt = 0;

		if (ms < MIN_REPORT_MS) return;

		const payload = {
			track_id: trackId,
			ms_played: Math.round(ms),
			duration_ms: Math.round(this.#durationMs)
		};

		if (
			opts.beacon &&
			typeof navigator !== 'undefined' &&
			typeof navigator.sendBeacon === 'function'
		) {
			try {
				const blob = new Blob([JSON.stringify(payload)], { type: 'application/json' });
				navigator.sendBeacon('/api/v1/play', blob);
				return;
			} catch {
				/* fall through */
			}
		}

		void api.reportPlay(payload.track_id, payload.ms_played, payload.duration_ms).catch(() => {});
	}
}

export const playReporter = new PlayReporter();

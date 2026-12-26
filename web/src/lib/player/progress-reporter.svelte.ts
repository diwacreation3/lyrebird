// SPDX-License-Identifier: AGPL-3.0-or-later
// Saves playback position periodically + on pause/track-change/pagehide,
// clears on natural end. Pairs with queue.playIndex's resume logic.

import { api } from '../api.js';
import { player } from './player.svelte.js';
import { queue } from './queue.svelte.js';

const INTERVAL_MS = 10000;
const MIN_SAVE_MS = 3000; // ignore trivial positions
const END_MARGIN_S = 5; // don't save within 5s of end (about to be cleared)

class ProgressReporter {
	#initialized = false;
	#intervalId: number | null = null;
	#currentTrackId: string | null = null;
	#lastSavedMs = -1;
	#justEndedTrackId: string | null = null;

	init(): void {
		if (this.#initialized || typeof window === 'undefined') return;
		this.#initialized = true;

		// Before player.load resets state, flush outgoing track + update ID.
		player.onBeforeLoad(() => {
			if (this.#justEndedTrackId && this.#justEndedTrackId === this.#currentTrackId) {
				// The previous track just finished — progress was deleted in onEnded.
				// Don't re-save its end-of-track position.
				this.#justEndedTrackId = null;
			} else {
				this.#flush(true, false);
			}
			const cur = queue.current;
			this.#currentTrackId = cur?.id ?? null;
			this.#lastSavedMs = -1;
		});

		// Natural end → delete saved progress (track is finished).
		player.onEnded(() => {
			const id = this.#currentTrackId;
			if (id) {
				void api.deleteProgress(id).catch(() => {});
				this.#lastSavedMs = -1;
				this.#justEndedTrackId = id;
			}
		});

		// Start/stop interval with playback, flush on pause.
		$effect.root(() => {
			$effect(() => {
				if (player.playing) {
					this.#startInterval();
				} else {
					this.#stopInterval();
					this.#flush(false, false);
				}
			});
		});

		// Tab close — beacon style flush (keepalive fetch).
		window.addEventListener('pagehide', () => {
			this.#flush(true, true);
		});
	}

	#startInterval(): void {
		if (this.#intervalId !== null) return;
		this.#intervalId = window.setInterval(() => {
			this.#flush(false, false);
		}, INTERVAL_MS);
	}

	#stopInterval(): void {
		if (this.#intervalId !== null) {
			window.clearInterval(this.#intervalId);
			this.#intervalId = null;
		}
	}

	#flush(force: boolean, keepalive: boolean): void {
		const id = this.#currentTrackId;
		if (!id) return;
		const posSec = player.position;
		const durSec = player.duration;

		if (posSec < MIN_SAVE_MS / 1000) return;
		if (durSec > 0 && posSec > durSec - END_MARGIN_S) return;

		const posMs = Math.round(posSec * 1000);
		if (!force && Math.abs(posMs - this.#lastSavedMs) < 1000) return;
		this.#lastSavedMs = posMs;

		try {
			void fetch(`/api/v1/progress/${encodeURIComponent(id)}`, {
				method: 'PUT',
				credentials: 'same-origin',
				headers: { 'Content-Type': 'application/json' },
				body: JSON.stringify({ position_ms: posMs }),
				keepalive
			});
		} catch {
			/* ignore */
		}
	}
}

export const progressReporter = new ProgressReporter();

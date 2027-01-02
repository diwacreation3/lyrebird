// SPDX-License-Identifier: AGPL-3.0-or-later
// Lyrics store: fetches track detail (carries the LRC) and parses it.

import { api } from '../api.js';
import { parseLrc, type LyricLine } from '../lyrics.js';

interface Cached {
	lines: LyricLine[];
	source: string | null;
}

class LyricsController {
	trackId = $state<string | null>(null);
	lines = $state<LyricLine[]>([]);
	source = $state<string | null>(null);
	loading = $state(false);
	error = $state<string | null>(null);

	#cache = new Map<string, Cached>();
	#reqId = 0;

	clear(): void {
		this.trackId = null;
		this.lines = [];
		this.source = null;
		this.loading = false;
		this.error = null;
	}

	async load(id: string, force = false): Promise<void> {
		// Guard on trackId only - do NOT read `error` here. The page-level
		// $effect that calls load() would otherwise track `error` as a
		// dependency, and each failed fetch would re-run the effect, re-enter
		// load(), clear error, fail again -> infinite loop of 404s.
		if (!force && this.trackId === id) return;
		if (force) this.#cache.delete(id);

		this.trackId = id;

		const cached = this.#cache.get(id);
		if (cached && !force) {
			this.lines = cached.lines;
			this.source = cached.source;
			this.loading = false;
			this.error = null;
			return;
		}

		const req = ++this.#reqId;
		this.loading = true;
		this.error = null;
		if (!cached) {
			this.lines = [];
			this.source = null;
		}

		try {
			const detail = await api.getTrack(id);
			if (req !== this.#reqId) return;
			const lines = detail.lyrics ? parseLrc(detail.lyrics) : [];
			const source = detail.lyrics_source ?? null;
			this.#cache.set(id, { lines, source });
			this.lines = lines;
			this.source = source;
		} catch (err) {
			if (req !== this.#reqId) return;
			this.error = err instanceof Error ? err.message : 'failed to load lyrics';
		} finally {
			if (req === this.#reqId) this.loading = false;
		}
	}
}

export const lyrics = new LyricsController();

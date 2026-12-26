// SPDX-License-Identifier: AGPL-3.0-or-later
// Favorites store: one Set of favorited track IDs per user, loaded once.

import { api } from './api.js';

class FavoritesController {
	ids = $state<Set<string>>(new Set());
	loaded = $state(false);
	#loading: Promise<void> | null = null;

	async ensureLoaded(): Promise<void> {
		if (this.loaded) return;
		if (this.#loading) return this.#loading;
		this.#loading = (async () => {
			try {
				const res = await api.listFavorites();
				this.ids = new Set(res.tracks.map((t) => t.id));
				this.loaded = true;
			} catch {
				/* leave loaded=false so a later call retries */
			} finally {
				this.#loading = null;
			}
		})();
		return this.#loading;
	}

	has(trackId: string): boolean {
		return this.ids.has(trackId);
	}

	async toggle(trackId: string): Promise<void> {
		await this.ensureLoaded();
		const had = this.ids.has(trackId);

		const optimistic = new Set(this.ids);
		if (had) optimistic.delete(trackId);
		else optimistic.add(trackId);
		this.ids = optimistic;

		try {
			const res = had ? await api.removeFavorite(trackId) : await api.addFavorite(trackId);
			if (res.favorited !== !had) {
				const fixed = new Set(this.ids);
				if (res.favorited) fixed.add(trackId);
				else fixed.delete(trackId);
				this.ids = fixed;
			}
		} catch {
			const reverted = new Set(this.ids);
			if (had) reverted.add(trackId);
			else reverted.delete(trackId);
			this.ids = reverted;
		}
	}
}

export const favorites = new FavoritesController();

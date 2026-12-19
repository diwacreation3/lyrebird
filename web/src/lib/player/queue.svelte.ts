import type { Track } from '../types.ts';
import { player } from './player.svelte.ts';
import { palette } from './palette.svelte.ts';
import { setPlaybackState, updateMetadata, wireMediaSessionActions } from './media-session.ts';

const STORAGE_KEY = 'lyrebird.queue.v1';

export interface QueueSource {
	label: string;
	href?: string;
}

interface PersistedQueue {
	tracks: Track[];
	index: number;
	shuffle: boolean;
	repeat: 'off' | 'one' | 'all';
	source: QueueSource | null;
}


class QueueController {
	tracks = $state<Track[]>([]);
	index = $state(-1);
	shuffle = $state(false);
	repeat = $state<'off' | 'one' | 'all'>('off');
	source = $state<QueueSource | null>(null);

	#initialized = false;

	get current(): Track | null {
		if (this.index < 0 || this.index >= this.tracks.length) return null;
		return this.tracks[this.index];
	}

	constructor() {
		player.onEnded(() => {
			void this.#handleEnded();
		});
		wireMediaSessionActions({
			play: () => void player.play(),
			pause: () => player.pause(),
			next: () => void this.next(),
			prev: () => void this.prev(),
			seekTo: (seconds) => player.seek(seconds),
			seekBy: (delta) => player.seekBy(delta)
		});
	}

	init(): void {
		if (this.#initialized || typeof window === 'undefined') return;
		this.#initialized = true;

		this.#restore();

		$effect.root(() => {
			$effect(() => {
				const cur = this.current;
				updateMetadata(cur);
				void palette.applyFromUrl(cur?.coverUrl);
			});
			$effect(() => {
				setPlaybackState(player.playing ? 'playing' : 'paused');
			});
			$effect(() => {
				this.#persist();
			});
		});
	}

	async setQueue(
		tracks: Track[],
		startIndex = 0,
		autoplay = true,
		source: QueueSource | null = null
	): Promise<void> {
		this.tracks = [...tracks];
		this.source = source;
		if (this.tracks.length === 0) {
			this.index = -1;
			return;
		}
		const i = Math.max(0, Math.min(startIndex, this.tracks.length - 1));
		await this.playIndex(i, autoplay);
	}

	async playIndex(i: number, autoplay = true): Promise<void> {
		if (i < 0 || i >= this.tracks.length) return;
		this.index = i;
		const t = this.tracks[i];
		await player.load(t.streamUrl, autoplay);
	}

	async next(): Promise<void> {
		if (this.tracks.length === 0) return;
		if (this.shuffle && this.tracks.length > 1) {
			let j = this.index;
			while (j === this.index) j = Math.floor(Math.random() * this.tracks.length);
			await this.playIndex(j, true);
			return;
		}
		if (this.index + 1 < this.tracks.length) {
			await this.playIndex(this.index + 1, true);
			return;
		}
		if (this.repeat === 'all') {
			await this.playIndex(0, true);
			return;
		}
		player.pause();
	}

	async prev(): Promise<void> {
		if (this.tracks.length === 0) return;
		if (player.position > 3) {
			player.seek(0);
			return;
		}
		if (this.index - 1 >= 0) {
			await this.playIndex(this.index - 1, true);
			return;
		}
		if (this.repeat === 'all') {
			await this.playIndex(this.tracks.length - 1, true);
			return;
		}
		player.seek(0);
	}

	add(track: Track, playNext = false): void {
		if (playNext && this.index >= 0) {
			this.tracks.splice(this.index + 1, 0, track);
		} else {
			this.tracks.push(track);
		}
		if (this.index < 0) this.index = 0;
	}

	addMany(tracks: Track[]): void {
		this.tracks.push(...tracks);
		if (this.index < 0 && this.tracks.length > 0) this.index = 0;
	}

	removeAt(i: number): void {
		if (i < 0 || i >= this.tracks.length) return;
		this.tracks.splice(i, 1);
		if (this.tracks.length === 0) {
			this.index = -1;
			player.pause();
			return;
		}
		if (i < this.index) {
			this.index -= 1;
		} else if (i === this.index) {
			this.index = Math.min(this.index, this.tracks.length - 1);
			void this.playIndex(this.index, player.playing);
		}
	}

	clear(): void {
		this.tracks = [];
		this.index = -1;
		this.source = null;
		player.pause();
	}

	toggleShuffle(): void {
		this.shuffle = !this.shuffle;
	}

	cycleRepeat(): void {
		this.repeat = this.repeat === 'off' ? 'all' : this.repeat === 'all' ? 'one' : 'off';
	}

	async #handleEnded(): Promise<void> {
		if (this.repeat === 'one') {
			player.seek(0);
			await player.play();
			return;
		}
		await this.next();
	}

	#persist(): void {
		if (typeof window === 'undefined') return;
		try {
			if (this.tracks.some((t) => t.streamUrl.startsWith('blob:'))) return;
			const data: PersistedQueue = {
				tracks: this.tracks,
				index: this.index,
				shuffle: this.shuffle,
				repeat: this.repeat,
				source: this.source
			};
			localStorage.setItem(STORAGE_KEY, JSON.stringify(data));
		} catch {
			/* ignore */
		}
	}

	#restore(): void {
		try {
			const raw = localStorage.getItem(STORAGE_KEY);
			if (!raw) return;
			const data = JSON.parse(raw) as Partial<PersistedQueue>;
			if (!Array.isArray(data.tracks) || data.tracks.length === 0) return;
			this.tracks = data.tracks;
			this.shuffle = !!data.shuffle;
			this.repeat = data.repeat === 'one' || data.repeat === 'all' ? data.repeat : 'off';
			this.source = data.source ?? null;
			const i = typeof data.index === 'number' ? data.index : 0;
			this.index = Math.min(Math.max(0, i), this.tracks.length - 1);
			const cur = this.current;
			if (cur) void player.load(cur.streamUrl, false);
		} catch {
			/* ignore */
		}
	}
}

export const queue = new QueueController();
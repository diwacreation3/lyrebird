import type { Track } from '../types.ts';

function absUrl(url: string): string {
	try {
		return new URL(url, location.href).href;
	} catch {
		return url;
	}
}

function guessMime(url: string): string {
	if (url.startsWith('data:image/png') || url.toLowerCase().endsWith('.png')) return 'image/png';
	if (url.startsWith('data:image/webp')) return 'image/webp';
	return 'image/jpeg';
}

export function updateMetadata(track: Track | null): void {
	if (typeof navigator === 'undefined' || !('mediaSession' in navigator)) return;
	try {
		if (!track) {
			navigator.mediaSession.metadata = null;
			return;
		}
		const artwork: MediaImage[] = [];
		if (track.coverUrl) {
			const src = absUrl(track.coverUrl);
			artwork.push({ src, sizes: '512x512', type: guessMime(src) });
		}
		navigator.mediaSession.metadata = new MediaMetadata({
			title: track.title,
			artist: track.artist,
			album: track.album ?? '',
			artwork
		});
	} catch {
		/* ignore */
	}
}

export function setPlaybackState(state: 'playing' | 'paused' | 'none'): void {
	if (typeof navigator === 'undefined' || !('mediaSession' in navigator)) return;
	try {
		navigator.mediaSession.playbackState = state;
	} catch {
		/* ignore */
	}
}

export interface MediaSessionActions {
	play: () => void;
	pause: () => void;
	next: () => void;
	prev: () => void;
	seekTo: (seconds: number) => void;
	seekBy: (delta: number) => void;
}

let wired = false;

export function wireMediaSessionActions(actions: MediaSessionActions): void {
	if (typeof navigator === 'undefined' || !('mediaSession' in navigator)) return;
	if (wired) return;
	wired = true;
	const ms = navigator.mediaSession;
	const set = (name: MediaSessionAction, handler: MediaSessionActionHandler) => {
		try {
			ms.setActionHandler(name, handler);
		} catch {
			/* unsupported action */
		}
	};
	set('play', () => actions.play());
	set('pause', () => actions.pause());
	set('nexttrack', () => actions.next());
	set('previoustrack', () => actions.prev());
	set('seekto', (d) => {
		if (typeof d.seekTime === 'number') actions.seekTo(d.seekTime);
	});
	set('seekbackward', (d) => {
		actions.seekBy(-(d.seekOffset ?? 10));
	});
	set('seekforward', (d) => {
		actions.seekBy(d.seekOffset ?? 10);
	});
}

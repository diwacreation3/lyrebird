// SPDX-License-Identifier: GPL-2.0-or-later
// Typed client for the Lyrebird HTTP API.

import type { Track } from './types.js';

export class ApiError extends Error {
	status: number;
	constructor(status: number, message: string) {
		super(message);
		this.status = status;
	}
}

async function request<T>(path: string, init?: RequestInit): Promise<T> {
	const res = await fetch(path, {
		...init,
		credentials: 'same-origin',
		headers: {
			Accept: 'application/json',
			...(init?.body ? { 'Content-Type': 'application/json' } : {}),
			...(init?.headers ?? {})
		}
	});
	if (!res.ok) {
		let message = res.statusText || `HTTP ${res.status}`;
		try {
			const body = (await res.json()) as { error?: string };
			if (body?.error) message = body.error;
		} catch {
			/* not json */
		}
		throw new ApiError(res.status, message);
	}
	if (res.status === 204) return undefined as T;
	return (await res.json()) as T;
}

export interface ServerTrack {
	id: string;
	path: string;
	format: string;
	title?: string;
	artist?: string;
	album?: string;
	album_artist?: string;
	track_no?: number;
	disc_no?: number;
	year?: number;
	genre?: string;
	size: number;
	mtime: number;
	added_at: number;
	updated_at: number;
	cover_hash?: string;
	cover_source?: string;
	has_lyrics: boolean;
}

export interface TrackDetail extends ServerTrack {
	lyrics?: string;
	lyrics_source?: string;
}

export interface UserInfo {
	id: string;
	username: string;
	role: string;
}

export interface UserResponse {
	user: UserInfo;
}

export interface TracksResponse {
	tracks: ServerTrack[];
	next_cursor?: string;
}

export interface SearchResponse {
	tracks: ServerTrack[];
	query: string;
}
export interface FetchLyricsResponse {
	fetched: boolean;
	lyrics?: string;
	lyrics_source?: string;
	reason?: string;
}

export const api = {
	me: () => request<UserResponse>('/api/v1/auth/me'),

	login: (username: string, password: string) =>
		request<UserResponse>('/api/v1/auth/login', {
			method: 'POST',
			body: JSON.stringify({ username, password })
		}),

	logout: () => request<{ ok: boolean }>('/api/v1/auth/logout', { method: 'POST' }),

	listTracks: (cursor?: string, limit = 50) => {
		const qs = new URLSearchParams({ limit: String(limit) });
		if (cursor) qs.set('cursor', cursor);
		return request<TracksResponse>(`/api/v1/tracks?${qs}`);
	},

	getTrack: (id: string) => request<TrackDetail>(`/api/v1/tracks/${encodeURIComponent(id)}`),

	search: (q: string, limit = 50) => {
		const qs = new URLSearchParams({ q, limit: String(limit) });
		return request<SearchResponse>(`/api/v1/search?${qs}`);
	},
	fetchLyrics: (id: string) =>
		request<FetchLyricsResponse>(`/api/v1/tracks/${encodeURIComponent(id)}/lyrics/fetch`, {
			method: 'POST'
		}),
};

export function coverUrl(hash: string | undefined): string | undefined {
	return hash ? `/api/v1/covers/${hash}` : undefined;
}

export function streamUrl(id: string): string {
	return `/stream/${encodeURIComponent(id)}`;
}

function basenameTitle(path: string): string {
	const file = path.split('/').pop() ?? path;
	return file.replace(/\.[^.]+$/, '');
}

export function toClientTrack(t: ServerTrack): Track {
	return {
		id: t.id,
		title: t.title?.trim() || basenameTitle(t.path),
		artist: t.artist?.trim() || 'Unknown Artist',
		album: t.album,
		coverUrl: coverUrl(t.cover_hash),
		streamUrl: streamUrl(t.id)
	};
}
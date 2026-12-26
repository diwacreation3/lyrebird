// SPDX-License-Identifier: AGPL-3.0-or-later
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

async function requestMultipart<T>(path: string, formData: FormData): Promise<T> {
	const res = await fetch(path, {
		method: 'POST',
		credentials: 'same-origin',
		headers: { Accept: 'application/json' },
		body: formData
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
	locked?: boolean;
	content_hash?: string;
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

export interface ServerPlaylist {
	id: string;
	name: string;
	track_count: number;
	created_at: number;
	updated_at: number;
	contains_track?: boolean;
}

export interface ServerPlaylistDetail extends ServerPlaylist {
	tracks: ServerTrack[];
}

export interface ListPlaylistsResponse {
	playlists: ServerPlaylist[];
}

export interface AddTrackResponse {
	added: boolean;
	playlist: ServerPlaylistDetail;
}

export interface FavoritesResponse {
	tracks: ServerTrack[];
}

export interface FavoriteToggleResponse {
	favorited: boolean;
}

export interface HistoryPlay {
	id: number;
	played_at: number;
	ms_played: number;
	duration_ms: number;
	track: ServerTrack;
}

export interface HistoryResponse {
	plays: HistoryPlay[];
	next_cursor?: number;
}

export interface ArtistCount {
	artist: string;
	play_count: number;
	total_ms_played: number;
}

export interface TopArtistsResponse {
	artists: ArtistCount[];
}

export interface ProgressResponse {
	track_id: string;
	position_ms: number;
	updated_at: number;
}

export interface ServerInfo {
	name: string;
	version: string;
	sync_contract_version: number;
	default_port: number;
	base_url: string;
	capabilities: string[];
}

export interface AdminUser {
	id: string;
	username: string;
	role: 'admin' | 'user';
	created_at: number;
}

export interface AdminListUsersResponse {
	users: AdminUser[];
	max_users: number;
}

export interface UploadTrackResponse {
	path: string;
	filename: string;
	size: number;
	scan_triggered: boolean;
}

export interface ScanTriggerResponse {
	triggered: boolean;
}

export interface DuplicateGroup {
	content_hash: string;
	size: number;
	tracks: ServerTrack[];
}

export interface DuplicatesResponse {
	groups: DuplicateGroup[];
}

export interface PatchTrackFields {
	title?: string;
	artist?: string;
	album?: string;
	album_artist?: string;
	track_no?: number;
	disc_no?: number;
	year?: number;
	genre?: string;
}

export const api = {
	me: () => request<UserResponse>('/api/v1/auth/me'),

	info: () => request<ServerInfo>('/api/v1/info'),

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

	listPlaylists: (trackId?: string) => {
		const qs = trackId ? `?track_id=${encodeURIComponent(trackId)}` : '';
		return request<ListPlaylistsResponse>(`/api/v1/playlists${qs}`);
	},

	createPlaylist: (name: string) =>
		request<ServerPlaylist>('/api/v1/playlists', {
			method: 'POST',
			body: JSON.stringify({ name })
		}),

	getPlaylist: (id: string) =>
		request<ServerPlaylistDetail>(`/api/v1/playlists/${encodeURIComponent(id)}`),

	renamePlaylist: (id: string, name: string) =>
		request<ServerPlaylistDetail>(`/api/v1/playlists/${encodeURIComponent(id)}`, {
			method: 'PATCH',
			body: JSON.stringify({ name })
		}),

	deletePlaylist: (id: string) =>
		request<{ ok: boolean }>(`/api/v1/playlists/${encodeURIComponent(id)}`, { method: 'DELETE' }),

	addPlaylistTrack: (id: string, trackId: string) =>
		request<AddTrackResponse>(`/api/v1/playlists/${encodeURIComponent(id)}/tracks`, {
			method: 'POST',
			body: JSON.stringify({ track_id: trackId })
		}),

	removePlaylistTrack: (id: string, trackId: string) =>
		request<ServerPlaylistDetail>(
			`/api/v1/playlists/${encodeURIComponent(id)}/tracks/${encodeURIComponent(trackId)}`,
			{ method: 'DELETE' }
		),

	reorderPlaylist: (id: string, trackIds: string[]) =>
		request<ServerPlaylistDetail>(`/api/v1/playlists/${encodeURIComponent(id)}/order`, {
			method: 'PUT',
			body: JSON.stringify({ track_ids: trackIds })
		}),

	listFavorites: () => request<FavoritesResponse>('/api/v1/favorites'),

	addFavorite: (trackId: string) =>
		request<FavoriteToggleResponse>(`/api/v1/favorites/${encodeURIComponent(trackId)}`, {
			method: 'POST'
		}),

	removeFavorite: (trackId: string) =>
		request<FavoriteToggleResponse>(`/api/v1/favorites/${encodeURIComponent(trackId)}`, {
			method: 'DELETE'
		}),

	listHistory: (cursor?: number, limit = 50) => {
		const qs = new URLSearchParams({ limit: String(limit) });
		if (cursor) qs.set('cursor', String(cursor));
		return request<HistoryResponse>(`/api/v1/history?${qs}`);
	},

	topArtists: (limit = 20) => {
		const qs = new URLSearchParams({ limit: String(limit) });
		return request<TopArtistsResponse>(`/api/v1/artists/top?${qs}`);
	},

	reportPlay: (trackId: string, msPlayed: number, durationMs: number) =>
		request<{ ok: boolean; id: number }>('/api/v1/play', {
			method: 'POST',
			body: JSON.stringify({
				track_id: trackId,
				ms_played: Math.round(msPlayed),
				duration_ms: Math.round(durationMs)
			})
		}),

	getProgress: (trackId: string) =>
		request<ProgressResponse>(`/api/v1/progress/${encodeURIComponent(trackId)}`),

	putProgress: (trackId: string, positionMs: number) =>
		request<{ ok: boolean }>(`/api/v1/progress/${encodeURIComponent(trackId)}`, {
			method: 'PUT',
			body: JSON.stringify({ position_ms: Math.round(positionMs) })
		}),

	deleteProgress: (trackId: string) =>
		request<{ ok: boolean }>(`/api/v1/progress/${encodeURIComponent(trackId)}`, {
			method: 'DELETE'
		}),

	adminListUsers: () => request<AdminListUsersResponse>('/api/v1/admin/users'),

	adminCreateUser: (username: string, password: string, role: 'admin' | 'user') =>
		request<AdminUser>('/api/v1/admin/users', {
			method: 'POST',
			body: JSON.stringify({ username, password, role })
		}),

	adminResetPassword: (id: string, password: string) =>
		request<{ ok: boolean }>(`/api/v1/admin/users/${encodeURIComponent(id)}/password`, {
			method: 'POST',
			body: JSON.stringify({ password })
		}),

	adminDeleteUser: (id: string) =>
		request<{ ok: boolean }>(`/api/v1/admin/users/${encodeURIComponent(id)}`, {
			method: 'DELETE'
		}),

	patchTrack: (id: string, fields: PatchTrackFields) =>
		request<ServerTrack>(`/api/v1/tracks/${encodeURIComponent(id)}`, {
			method: 'PATCH',
			body: JSON.stringify(fields)
		}),

	unlockTrack: (id: string) =>
		request<ServerTrack>(`/api/v1/tracks/${encodeURIComponent(id)}/unlock`, { method: 'POST' }),

	uploadTrackCover: (id: string, file: File) => {
		const fd = new FormData();
		fd.append('file', file);
		return requestMultipart<ServerTrack>(
			`/api/v1/tracks/${encodeURIComponent(id)}/cover`,
			fd
		);
	},

	revertTrackCover: (id: string) =>
		request<ServerTrack>(`/api/v1/tracks/${encodeURIComponent(id)}/cover`, { method: 'DELETE' }),

	uploadLibraryTrack: (file: File) => {
		const fd = new FormData();
		fd.append('file', file);
		return requestMultipart<UploadTrackResponse>('/api/v1/library/upload', fd);
	},

	triggerScan: () => request<ScanTriggerResponse>('/api/v1/library/scan', { method: 'POST' }),

	adminListDuplicates: () => request<DuplicatesResponse>('/api/v1/admin/duplicates'),

	adminDeleteDuplicate: (trackId: string) =>
		request<{ ok: boolean; trashed_path?: string }>(
			`/api/v1/admin/duplicates/${encodeURIComponent(trackId)}`,
			{ method: 'DELETE' }
		)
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

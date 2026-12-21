<script lang="ts">
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import {
		api,
		ApiError,
		coverUrl,
		toClientTrack,
		type ServerPlaylistDetail
	} from '#lib/api.js';
	import { queue } from '#lib/player/queue.svelte.js';
	import Cover from '#lib/ui/parts/Cover.svelte';

	const playlistId = $derived(page.params.id ?? '');

	let playlist = $state<ServerPlaylistDetail | null>(null);
	let loading = $state(true);
	let notFound = $state(false);
	let error = $state<string | null>(null);

	let editingName = $state(false);
	let nameDraft = $state('');
	let savingName = $state(false);

	let busyTrackId = $state<string | null>(null);
	let reordering = $state(false);
	let deleting = $state(false);

	async function load(id: string): Promise<void> {
		loading = true;
		error = null;
		notFound = false;
		try {
			playlist = await api.getPlaylist(id);
		} catch (err) {
			if (err instanceof ApiError && err.status === 404) {
				notFound = true;
				playlist = null;
			} else {
				error = err instanceof Error ? err.message : 'Failed to load playlist';
			}
		} finally {
			loading = false;
		}
	}

	$effect(() => {
		const id = playlistId;
		if (id) void load(id);
	});

	function startRename(): void {
		if (!playlist) return;
		nameDraft = playlist.name;
		editingName = true;
	}

	async function saveName(): Promise<void> {
		if (!playlist || savingName) return;
		const name = nameDraft.trim();
		if (!name || name === playlist.name) {
			editingName = false;
			return;
		}
		savingName = true;
		error = null;
		try {
			playlist = await api.renamePlaylist(playlist.id, name);
			editingName = false;
		} catch (err) {
			error = err instanceof ApiError ? err.message : 'Rename failed';
		} finally {
			savingName = false;
		}
	}

		async function playAll(): Promise<void> {
		if (!playlist || playlist.tracks.length === 0) return;
		await queue.setQueue(playlist.tracks.map(toClientTrack), 0, true, {
			label: playlist.name,
			href: `/playlists/${playlist.id}`
		});
	}

	async function playFrom(idx: number): Promise<void> {
		if (!playlist) return;
		await queue.setQueue(playlist.tracks.map(toClientTrack), idx, true, {
			label: playlist.name,
			href: `/playlists/${playlist.id}`
		});
	}

	async function removeTrack(trackId: string): Promise<void> {
		if (!playlist || busyTrackId) return;
		busyTrackId = trackId;
		error = null;
		try {
			playlist = await api.removePlaylistTrack(playlist.id, trackId);
		} catch (err) {
			error = err instanceof ApiError ? err.message : 'Remove failed';
		} finally {
			busyTrackId = null;
		}
	}

	async function move(idx: number, dir: -1 | 1): Promise<void> {
		if (!playlist || reordering) return;
		const j = idx + dir;
		if (j < 0 || j >= playlist.tracks.length) return;
		const ids = playlist.tracks.map((t) => t.id);
		[ids[idx], ids[j]] = [ids[j], ids[idx]];
		reordering = true;
		error = null;
		try {
			playlist = await api.reorderPlaylist(playlist.id, ids);
		} catch (err) {
			error = err instanceof ApiError ? err.message : 'Reorder failed';
		} finally {
			reordering = false;
		}
	}

	async function deletePlaylist(): Promise<void> {
		if (!playlist || deleting) return;
		if (!confirm(`Delete playlist "${playlist.name}"?`)) return;
		deleting = true;
		error = null;
		try {
			await api.deletePlaylist(playlist.id);
			await goto('/playlists');
		} catch (err) {
			error = err instanceof ApiError ? err.message : 'Delete failed';
			deleting = false;
		}
	}
</script>

<svelte:head>
	<title>{playlist ? `${playlist.name} · Playlists` : 'Playlist'} · Lyrebird</title>
</svelte:head>

<main class="mx-auto max-w-3xl px-4 py-10">
	{#if loading}
		<p class="text-sm text-ink-muted">Loading…</p>
	{:else if notFound}
		<div class="flex flex-col items-start gap-3">
			<h1 class="font-display text-heading text-ink">Playlist not found</h1>
			<p class="text-sm text-ink-muted">It may have been deleted.</p>
			<a
				href="/playlists"
				class="rounded-full border border-line bg-surface px-4 py-2 text-sm text-ink hover:bg-surface-2"
				>Back to playlists</a
			>
		</div>
	{:else if playlist}
		<header class="mb-6 flex flex-col gap-3 sm:flex-row sm:items-start sm:gap-4">
			<div class="min-w-0 flex-1">
				{#if editingName}
					<form
						onsubmit={(e) => {
							e.preventDefault();
							void saveName();
						}}
						class="flex items-center gap-2"
					>
						<input
							type="text"
							bind:value={nameDraft}
							maxlength="120"
							class="min-w-0 flex-1 rounded-lg border border-line bg-surface px-3 py-1.5 font-display text-2xl text-ink focus:border-accent focus:outline-none"
							onkeydown={(e) => {
								if (e.key === 'Escape') editingName = false;
							}}
						/>
						<button
							type="submit"
							disabled={savingName}
							class="rounded-lg bg-accent px-3 py-1.5 text-sm font-medium text-accent-fg disabled:opacity-50"
						>
							{savingName ? 'Saving…' : 'Save'}
						</button>
						<button
							type="button"
							class="rounded-lg border border-line px-3 py-1.5 text-sm text-ink-muted hover:text-ink"
							onclick={() => (editingName = false)}>Cancel</button
						>
					</form>
				{:else}
					<h1 class="font-display text-heading text-ink">{playlist.name}</h1>
				{/if}
				<p class="mt-1 text-sm text-ink-muted">
					{playlist.tracks.length}
					{playlist.tracks.length === 1 ? 'track' : 'tracks'}
				</p>
			</div>
			<div class="flex shrink-0 items-center gap-2">
				{#if !editingName}
					<button
						type="button"
						onclick={startRename}
						class="rounded-full border border-line px-3 py-1 text-xs text-ink-muted hover:text-ink"
						>Rename</button
					>
				{/if}
				<button
					type="button"
					onclick={deletePlaylist}
					disabled={deleting}
					class="rounded-full border border-line px-3 py-1 text-xs text-ink-muted hover:text-ink disabled:opacity-50"
					>{deleting ? 'Deleting…' : 'Delete'}</button
				>
			</div>
		</header>

		{#if error}
			<p class="mb-4 rounded-lg border border-line bg-surface-2 px-3 py-2 text-sm text-ink" role="alert">
				{error}
			</p>
		{/if}

		<div class="mb-5">
			<button
				type="button"
				onclick={playAll}
				disabled={playlist.tracks.length === 0}
				class="rounded-full bg-accent px-5 py-2 text-sm font-medium text-accent-fg disabled:opacity-50"
			>
				Play playlist
			</button>
		</div>

		{#if playlist.tracks.length === 0}
			<p class="text-sm text-ink-muted">
				This playlist is empty. Add tracks from the
				<a href="/" class="underline hover:text-ink">library</a>.
			</p>
		{:else}
			<ul class="divide-y divide-line rounded-2xl border border-line bg-surface">
				{#each playlist.tracks as t, i (t.id)}
					{@const current = queue.current?.id === t.id}
					<li class="flex items-center gap-3 px-3 py-2.5 {current ? 'bg-accent-subtle' : ''}">
						<span class="hidden w-6 shrink-0 text-right font-mono text-[11px] text-ink-muted sm:inline-block">{i + 1}</span>
						<button
							type="button"
							class="flex min-w-0 flex-1 items-center gap-3 text-left"
							onclick={() => void playFrom(i)}
						>
							<div class="size-10 shrink-0 overflow-hidden rounded-md">
								<Cover src={coverUrl(t.cover_hash)} alt="" />
							</div>
							<div class="min-w-0 flex-1">
								<p class="truncate text-sm font-medium text-ink">
									{t.title?.trim() || t.path.split('/').pop()}
								</p>
								<p class="truncate text-xs text-ink-muted">{t.artist || 'Unknown Artist'}</p>
							</div>
						</button>
						<div class="flex shrink-0 items-center gap-0.5">
							<button
								type="button"
								aria-label="Move up"
								disabled={i === 0 || reordering}
								onclick={() => void move(i, -1)}
								class="rounded-full p-1.5 text-ink-muted hover:text-ink disabled:opacity-30"
							>
								<svg
									class="size-3.5"
									viewBox="0 0 24 24"
									fill="none"
									stroke="currentColor"
									stroke-width="2.5"
									stroke-linecap="round"
									stroke-linejoin="round"
									aria-hidden="true"><path d="m18 15-6-6-6 6" /></svg
								>
							</button>
							<button
								type="button"
								aria-label="Move down"
								disabled={i === playlist.tracks.length - 1 || reordering}
								onclick={() => void move(i, 1)}
								class="rounded-full p-1.5 text-ink-muted hover:text-ink disabled:opacity-30"
							>
								<svg
									class="size-3.5"
									viewBox="0 0 24 24"
									fill="none"
									stroke="currentColor"
									stroke-width="2.5"
									stroke-linecap="round"
									stroke-linejoin="round"
									aria-hidden="true"><path d="m6 9 6 6 6-6" /></svg
								>
							</button>
							<button
								type="button"
								aria-label="Remove from playlist"
								disabled={busyTrackId === t.id}
								onclick={() => void removeTrack(t.id)}
								class="rounded-full p-1.5 text-ink-muted hover:text-ink disabled:opacity-30"
							>
								<svg
									class="size-4"
									viewBox="0 0 24 24"
									fill="none"
									stroke="currentColor"
									stroke-width="2"
									stroke-linecap="round"
									aria-hidden="true"><path d="M5 12h14" /></svg
								>
							</button>
						</div>
					</li>
				{/each}
			</ul>
		{/if}
	{/if}
</main>
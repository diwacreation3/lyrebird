<script lang="ts">
	import { onMount } from 'svelte';
	import { api, coverUrl, toClientTrack, type ServerTrack, type ArtistCount } from '#lib/api.js';
	import { queue } from '#lib/player/queue.svelte.js';
	import { favorites } from '#lib/favorites.svelte.js';
	import Cover from '#lib/ui/parts/Cover.svelte';
	import Equalizer from '#lib/ui/parts/Equalizer.svelte';
	import FavoriteButton from '#lib/ui/parts/FavoriteButton.svelte';
	import AddToPlaylistButton from '#lib/ui/parts/AddToPlaylistButton.svelte';
	import Icon from '#lib/ui/Icon.svelte';

	type ViewMode = 'list' | 'grid';

	let tracks = $state<ServerTrack[]>([]);
	let cursor = $state<string | undefined>(undefined);
	let loading = $state(true);
	let loadingMore = $state(false);
	let done = $state(false);
	let error = $state<string | null>(null);

	let topArtists = $state<ArtistCount[]>([]);

	let viewMode = $state<ViewMode>('list');

	const PAGE = 100;
	const VIEW_KEY = 'lyrebird.library.view';

	onMount(() => {
		try {
			const v = localStorage.getItem(VIEW_KEY);
			if (v === 'grid' || v === 'list') viewMode = v;
		} catch {
			/* ignore */
		}
	});

	function setViewMode(mode: ViewMode) {
		viewMode = mode;
		try {
			localStorage.setItem(VIEW_KEY, mode);
		} catch {
			/* ignore */
		}
	}

	async function loadFirst() {
		loading = true;
		error = null;
		try {
			const res = await api.listTracks(undefined, PAGE);
			tracks = res.tracks;
			cursor = res.next_cursor;
			done = !res.next_cursor;
		} catch (err) {
			error = err instanceof Error ? err.message : 'Failed to load library';
		} finally {
			loading = false;
		}
	}

	async function loadMore() {
		if (loadingMore || done || !cursor) return;
		loadingMore = true;
		try {
			const res = await api.listTracks(cursor, PAGE);
			tracks = [...tracks, ...res.tracks];
			cursor = res.next_cursor;
			done = !res.next_cursor;
		} catch (err) {
			error = err instanceof Error ? err.message : 'Failed to load more';
		} finally {
			loadingMore = false;
		}
	}

	async function loadTopArtists() {
		try {
			const res = await api.topArtists(10);
			topArtists = res.artists;
		} catch {
			/* non-critical */
		}
	}

	async function play(idx: number) {
		await queue.setQueue(tracks.map(toClientTrack), idx, true, {
			label: 'Library',
			href: '/'
		});
	}

	onMount(() => {
		void loadFirst();
		void favorites.ensureLoaded();
		void loadTopArtists();
	});

	function trackTitle(t: ServerTrack): string {
		return t.title?.trim() || t.path.split('/').pop() || 'Unknown';
	}

	function trackArtist(t: ServerTrack): string {
		return t.artist || 'Unknown Artist';
	}
</script>

<svelte:head>
	<title>Library - Lyrebird</title>
</svelte:head>

<main class="mx-auto max-w-5xl px-4 py-10">
	<header class="mb-6 flex flex-wrap items-end justify-between gap-3">
		<div>
			<h1 class="font-display text-heading text-ink">Library</h1>
			<p class="mt-1 text-sm text-ink-muted">{tracks.length} tracks loaded</p>
		</div>
		<div class="flex items-center gap-0.5 rounded-lg border border-line bg-surface p-1">
			<button
				type="button"
				onclick={() => setViewMode('list')}
				aria-pressed={viewMode === 'list'}
				aria-label="List view"
				title="List view"
				class="rounded-md p-1.5 transition-colors {viewMode === 'list'
					? 'bg-surface-2 text-ink'
					: 'text-ink-muted hover:text-ink'}"
			>
				<Icon name="list" class="size-4" />
			</button>
			<button
				type="button"
				onclick={() => setViewMode('grid')}
				aria-pressed={viewMode === 'grid'}
				aria-label="Grid view"
				title="Grid view"
				class="rounded-md p-1.5 transition-colors {viewMode === 'grid'
					? 'bg-surface-2 text-ink'
					: 'text-ink-muted hover:text-ink'}"
			>
				<Icon name="grid" class="size-4" />
			</button>
		</div>
	</header>

	{#if topArtists.length > 0}
		<section class="mb-6 rounded-2xl border border-line bg-surface p-4">
			<p class="font-mono text-[10px] uppercase tracking-[0.2em] text-ink-muted">Top artists</p>
			<ul class="mt-3 flex flex-wrap gap-2">
				{#each topArtists as a (a.artist)}
					<li
						class="rounded-full border border-line bg-surface-2 px-3 py-1 text-sm text-ink"
					>
						{a.artist}
						<span class="ml-1 font-mono text-[10px] text-ink-muted">- {a.play_count}</span>
					</li>
				{/each}
			</ul>
		</section>
	{/if}

	{#if error}
		<p class="rounded-lg border border-line bg-surface-2 px-3 py-2 text-sm text-ink" role="alert">
			{error}
		</p>
	{:else if loading}
		<p class="text-sm text-ink-muted">Loading the shelf...</p>
	{:else if tracks.length === 0}
		<p class="text-sm text-ink-muted">Nothing on the shelf. Import a record.</p>
	{:else if viewMode === 'grid'}
		<!-- Grid view -->
		<div class="grid grid-cols-2 gap-x-3 gap-y-5 sm:grid-cols-3 md:grid-cols-4 lg:grid-cols-5">
			{#each tracks as t, i (t.id)}
				{@const current = queue.current?.id === t.id}
				{@const title = trackTitle(t)}
				{@const artist = trackArtist(t)}
				<div class="group min-w-0">
					<button
						type="button"
						class="relative block aspect-square w-full overflow-hidden rounded-lg bg-surface-2"
						onclick={() => play(i)}
						aria-label={`Play ${title}`}
					>
						<Cover src={coverUrl(t.cover_hash)} alt="" />
						<span
							class="pointer-events-none absolute inset-0 flex items-center justify-center bg-black/40 opacity-0 transition-opacity group-hover:opacity-100"
						>
							<span
								class="flex size-11 items-center justify-center rounded-full bg-accent text-accent-fg shadow-lg"
							>
								<svg class="size-5" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true">
									<path d="M8 5v14l11-7z" />
								</svg>
							</span>
						</span>
						{#if current}
							<span
								class="pointer-events-none absolute inset-0 rounded-lg ring-2 ring-accent ring-inset"
								aria-hidden="true"
							></span>
						{/if}
					</button>
					<div class="mt-2 flex items-start gap-1">
						<button
							type="button"
							class="min-w-0 flex-1 text-left"
							onclick={() => play(i)}
						>
							<p class="truncate text-sm font-medium {current ? 'text-accent' : 'text-ink'}">
								{title}
							</p>
							<p class="truncate text-xs text-ink-muted">{artist}</p>
						</button>
						<div class="flex shrink-0 items-center -mr-1">
							<FavoriteButton trackId={t.id} size="sm" />
							<AddToPlaylistButton trackId={t.id} />
						</div>
					</div>
				</div>
			{/each}
		</div>

		{#if !done}
			<div class="mt-4 flex justify-center">
				<button
					type="button"
					class="rounded-full border border-line bg-surface px-4 py-2 text-sm text-ink hover:bg-surface-2 disabled:opacity-50"
					disabled={loadingMore}
					onclick={() => void loadMore()}
				>
					{loadingMore ? 'Loading...' : 'Load more'}
				</button>
			</div>
		{/if}
	{:else}
		<!-- List view -->
		<ul class="divide-y divide-line rounded-2xl border border-line bg-surface">
			{#each tracks as t, i (t.id)}
				{@const current = queue.current?.id === t.id}
				<li
					class="flex items-center gap-1 pl-3 pr-2 transition-colors {current
						? 'bg-accent-subtle'
						: 'hover:bg-surface-2'}"
				>
					<button
						type="button"
						class="flex min-w-0 flex-1 items-center gap-3 py-2.5 text-left"
						onclick={() => play(i)}
					>
						<span class="w-6 shrink-0 text-right font-mono text-[11px] text-ink-muted">{i + 1}</span>
						<div class="size-10 shrink-0 overflow-hidden rounded-md">
							<Cover src={coverUrl(t.cover_hash)} alt="" />
						</div>
						<div class="min-w-0 flex-1">
							<p class="truncate text-sm font-medium text-ink">{trackTitle(t)}</p>
							<p class="truncate text-xs text-ink-muted">
								{trackArtist(t)}{#if t.album} - {t.album}{/if}
							</p>
						</div>
					</button>
					{#if current}
						<Equalizer bars={3} class="mr-1 shrink-0" />
					{/if}
					<FavoriteButton trackId={t.id} />
					<AddToPlaylistButton trackId={t.id} />
					<span
						class="hidden w-9 shrink-0 text-right font-mono text-[10px] uppercase tracking-wider text-ink-muted sm:inline"
						>{t.format}</span
					>
				</li>
			{/each}
		</ul>

		{#if !done}
			<div class="mt-4 flex justify-center">
				<button
					type="button"
					class="rounded-full border border-line bg-surface px-4 py-2 text-sm text-ink hover:bg-surface-2 disabled:opacity-50"
					disabled={loadingMore}
					onclick={() => void loadMore()}
				>
					{loadingMore ? 'Loading...' : 'Load more'}
				</button>
			</div>
		{/if}
	{/if}
</main>
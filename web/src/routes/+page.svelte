<script lang="ts">
	import { onMount } from 'svelte';
	import { api, coverUrl, toClientTrack, type ServerTrack } from '#lib/api.js';
	import { queue } from '#lib/player/queue.svelte.js';
	import { favorites } from '#lib/favorites.svelte.js';
	import Cover from '#lib/ui/parts/Cover.svelte';
	import Equalizer from '#lib/ui/parts/Equalizer.svelte';
	import FavoriteButton from '#lib/ui/parts/FavoriteButton.svelte';
	import AddToPlaylistButton from '#lib/ui/parts/AddToPlaylistButton.svelte';

	let tracks = $state<ServerTrack[]>([]);
	let cursor = $state<string | undefined>(undefined);
	let loading = $state(true);
	let loadingMore = $state(false);
	let done = $state(false);
	let error = $state<string | null>(null);

	const PAGE = 100;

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

	async function play(idx: number) {
		await queue.setQueue(tracks.map(toClientTrack), idx, true, {
			label: 'Library',
			href: '/'
		});
	}

	onMount(() => {
		void loadFirst();
		void favorites.ensureLoaded();
	});
</script>

<svelte:head>
	<title>Library · Lyrebird</title>
</svelte:head>

<main class="mx-auto max-w-5xl px-4 py-10">
	<header class="mb-6 flex items-end justify-between">
		<div>
			<h1 class="font-display text-heading text-ink">Library</h1>
			<p class="mt-1 text-sm text-ink-muted">{tracks.length} tracks loaded</p>
		</div>
	</header>

	{#if error}
		<p class="rounded-lg border border-line bg-surface-2 px-3 py-2 text-sm text-ink" role="alert">
			{error}
		</p>
	{:else if loading}
		<p class="text-sm text-ink-muted">Loading the shelf…</p>
	{:else if tracks.length === 0}
		<p class="text-sm text-ink-muted">Nothing on the shelf. Import a record.</p>
	{:else}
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
							<p class="truncate text-sm font-medium text-ink">
								{t.title?.trim() || t.path.split('/').pop()}
							</p>
							<p class="truncate text-xs text-ink-muted">
								{t.artist || 'Unknown Artist'}{#if t.album} · {t.album}{/if}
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
					{loadingMore ? 'Loading…' : 'Load more'}
				</button>
			</div>
		{/if}
	{/if}
</main>

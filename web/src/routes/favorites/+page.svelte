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
	let loading = $state(true);
	let error = $state<string | null>(null);

	async function load() {
		loading = true;
		error = null;
		try {
			const res = await api.listFavorites();
			tracks = res.tracks;
		} catch (err) {
			error = err instanceof Error ? err.message : 'Failed to load favorites';
		} finally {
			loading = false;
		}
	}

	async function play(idx: number) {
		await queue.setQueue(tracks.map(toClientTrack), idx, true, {
			label: 'Favorites',
			href: '/favorites'
		});
	}

	onMount(() => {
		void load();
		void favorites.ensureLoaded();
	});
</script>

<svelte:head>
	<title>Favorites · Lyrebird</title>
</svelte:head>

<main class="mx-auto max-w-5xl px-4 py-10">
	<header class="mb-6">
		<h1 class="font-display text-heading text-ink">Favorites</h1>
		<p class="mt-1 text-sm text-ink-muted">{tracks.length} tracks</p>
	</header>

	{#if error}
		<p class="rounded-lg border border-line bg-surface-2 px-3 py-2 text-sm text-ink" role="alert">
			{error}
		</p>
	{:else if loading}
		<p class="text-sm text-ink-muted">Loading…</p>
	{:else if tracks.length === 0}
		<p class="text-sm text-ink-muted">
			No favorites yet. Tap the heart on any track to save it here.
		</p>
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
						<span class="hidden w-6 shrink-0 text-right font-mono text-[11px] text-ink-muted sm:inline-block">{i + 1}</span>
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
	{/if}
</main>

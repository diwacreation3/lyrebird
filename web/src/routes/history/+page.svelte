<script lang="ts">
	import { onMount } from 'svelte';
	import { api, coverUrl, toClientTrack, type HistoryPlay } from '#lib/api.js';
	import { queue } from '#lib/player/queue.svelte.js';
	import Cover from '#lib/ui/parts/Cover.svelte';

	let plays = $state<HistoryPlay[]>([]);
	let cursor = $state<number | undefined>(undefined);
	let loading = $state(true);
	let loadingMore = $state(false);
	let done = $state(false);
	let error = $state<string | null>(null);

	const PAGE = 50;

	async function loadFirst() {
		loading = true;
		error = null;
		try {
			const res = await api.listHistory(undefined, PAGE);
			plays = res.plays;
			cursor = res.next_cursor;
			done = !res.next_cursor;
		} catch (err) {
			error = err instanceof Error ? err.message : 'Failed to load history';
		} finally {
			loading = false;
		}
	}

	async function loadMore() {
		if (loadingMore || done || !cursor) return;
		loadingMore = true;
		try {
			const res = await api.listHistory(cursor, PAGE);
			plays = [...plays, ...res.plays];
			cursor = res.next_cursor;
			done = !res.next_cursor;
		} catch (err) {
			error = err instanceof Error ? err.message : 'Failed to load more';
		} finally {
			loadingMore = false;
		}
	}

	async function playOne(p: HistoryPlay) {
		await queue.setQueue([toClientTrack(p.track)], 0, true, {
			label: 'History',
			href: '/history'
		});
	}

	function timeAgo(unix: number): string {
		const diff = Math.floor(Date.now() / 1000) - unix;
		if (diff < 60) return 'just now';
		if (diff < 3600) return `${Math.floor(diff / 60)}m ago`;
		if (diff < 86400) return `${Math.floor(diff / 3600)}h ago`;
		if (diff < 604800) return `${Math.floor(diff / 86400)}d ago`;
		return new Date(unix * 1000).toLocaleDateString();
	}

	onMount(() => {
		void loadFirst();
	});
</script>

<svelte:head>
	<title>History · Lyrebird</title>
</svelte:head>

<main class="mx-auto max-w-5xl px-4 py-10">
	<header class="mb-6">
		<h1 class="font-display text-heading text-ink">Recently played</h1>
		<p class="mt-1 text-sm text-ink-muted">Your own listening trail.</p>
	</header>

	{#if error}
		<p class="rounded-lg border border-line bg-surface-2 px-3 py-2 text-sm text-ink" role="alert">
			{error}
		</p>
	{:else if loading}
		<p class="text-sm text-ink-muted">Loading…</p>
	{:else if plays.length === 0}
		<p class="text-sm text-ink-muted">Nothing yet. Play a track and it will show up here.</p>
	{:else}
		<ul class="divide-y divide-line rounded-2xl border border-line bg-surface">
			{#each plays as p (p.id)}
				{@const t = p.track}
				{@const current = queue.current?.id === t.id}
				<li
					class="flex items-center gap-1 pl-3 pr-2 transition-colors {current
						? 'bg-accent-subtle'
						: 'hover:bg-surface-2'}"
				>
					<button
						type="button"
						class="flex min-w-0 flex-1 items-center gap-3 py-2.5 text-left"
						onclick={() => void playOne(p)}
					>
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
					<span
						class="shrink-0 font-mono text-[11px] tabular-nums text-ink-muted"
						>{timeAgo(p.played_at)}</span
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

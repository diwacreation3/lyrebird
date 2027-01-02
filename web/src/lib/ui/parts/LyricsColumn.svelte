<script lang="ts">
	import { player } from '#lib/player/player.svelte.js';
	import { lyrics } from '#lib/player/lyrics.svelte.js';
	import { api, ApiError } from '#lib/api.js';

	let container = $state<HTMLDivElement | null>(null);
	let lastScrolled = $state(-1);
	let fetching = $state(false);
	let fetchError = $state<string | null>(null);

	// Derived active index for scroll only — the highlight itself is
	// computed inline in the template (see isLineActive below) because that
	// is where player.position tracking is proven to work.
	const activeIndex = $derived.by(() => {
		const lines = lyrics.lines;
		const t = player.lyricPosition;
		for (let i = lines.length - 1; i >= 0; i--) {
			if (lines[i].time <= t) return i;
		}
		return -1;
	});

	// Scroll active line to vertical center.
	$effect(() => {
		const idx = activeIndex;
		if (idx < 0 || idx === lastScrolled || !container) return;
		lastScrolled = idx;
		const el = container.querySelector<HTMLElement>(`[data-line="${idx}"]`);
		if (!el) return;
		const reduce = window.matchMedia('(prefers-reduced-motion: reduce)').matches;
		const top = el.offsetTop - container.clientHeight / 2 + el.clientHeight / 2;
		container.scrollTo({ top, behavior: reduce ? 'auto' : 'smooth' });
	});

	$effect(() => {
		void lyrics.trackId;
		fetchError = null;
		fetching = false;
		lastScrolled = -1;
	});

	// Called from template — reads player.position and lyrics.lines so that
	// Svelte re-evaluates the expression on every position change. This is
	// the critical difference from a derived/effect: template reactivity
	// is what we know works (ProgressBar uses it successfully).
	function isLineActive(i: number): boolean {
		const lines = lyrics.lines;
		const t = player.lyricPosition;
		if (i < 0 || i >= lines.length) return false;
		if (lines[i].time > t) return false;
		if (i === lines.length - 1) return true;
		return lines[i + 1].time > t;
	}

	async function fetchLyrics() {
		const id = lyrics.trackId;
		if (!id || fetching) return;
		fetching = true;
		fetchError = null;
		try {
			await api.fetchLyrics(id);
			await lyrics.load(id, true);
		} catch (err) {
			fetchError = err instanceof ApiError ? err.message : 'Lyrics fetch failed';
		} finally {
			fetching = false;
		}
	}

	function retry() {
		if (lyrics.trackId) void lyrics.load(lyrics.trackId, true);
	}
</script>

<div
	class="flex h-full min-h-0 flex-col rounded-2xl border border-line bg-surface/50 p-4 backdrop-blur-sm"
>
	<div class="flex shrink-0 items-center justify-between">
		<p class="font-mono text-[10px] uppercase tracking-[0.2em] text-ink-muted">Lyrics</p>
		{#if lyrics.source}
			<span class="font-mono text-[9px] uppercase tracking-wider text-ink-muted/70"
				>{lyrics.source}</span
			>
		{/if}
	</div>

	<div class="relative mt-3 min-h-0 flex-1">
		{#if lyrics.loading}
			<p class="text-sm text-ink-muted">Loading lyrics...</p>
		{:else if lyrics.error}
			<p class="text-sm text-ink-muted">
				Couldn't load lyrics.
				<button type="button" class="underline hover:text-ink" onclick={retry}>Retry</button>
			</p>
		{:else if lyrics.lines.length === 0}
			<div class="space-y-3">
				<p class="text-sm text-ink-muted">No lyrics yet.</p>
				<button
					type="button"
					onclick={fetchLyrics}
					disabled={fetching}
					class="rounded-full border border-line bg-surface px-3 py-1.5 text-xs text-ink transition-colors hover:bg-surface-2 disabled:opacity-50"
				>
					{fetching ? 'Fetching...' : 'Fetch lyrics'}
				</button>
				{#if fetchError}
					<p class="text-xs text-ink-muted" role="alert">{fetchError}</p>
				{/if}
				<p class="text-xs text-ink-muted/70">
					Or drop a .lrc file next to the track and rescan.
				</p>
			</div>
		{:else}
			<div
				bind:this={container}
				class="relative h-full overflow-y-auto pr-1 [scrollbar-width:none] [&::-webkit-scrollbar]:hidden"
			>
				<ul class="flex flex-col gap-1 py-[35%]">
					{#each lyrics.lines as line, i (i)}
						<li data-line={i}>
							<button
								type="button"
								class="block w-full rounded-md px-2 py-1.5 text-left font-display text-xl xl:text-[1.35rem] leading-snug transition-[color,opacity] duration-200 {isLineActive(
									i
								)
									? 'text-accent opacity-100'
									: 'text-ink-muted opacity-45 hover:opacity-75'}"
								onclick={() => player.seek(line.time)}
							>
								{line.text}
							</button>
						</li>
					{/each}
				</ul>
			</div>
		{/if}
	</div>
</div>

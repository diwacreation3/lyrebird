<script lang="ts">
	import { queue } from '#lib/player/queue.svelte.js';
	import { getDuration } from '#lib/player/duration.js';
	import Cover from './Cover.svelte';

	const next = $derived.by(() => {
		if (queue.tracks.length === 0) return null;
		if (queue.index + 1 < queue.tracks.length) return queue.tracks[queue.index + 1];
		if (queue.repeat === 'all') return queue.tracks[0];
		return null;
	});

	let dur = $state<number | null>(null);

	$effect(() => {
		const t = next;
		dur = null;
		if (!t) return;
		let cancelled = false;
		void getDuration(t.streamUrl).then((d) => {
			if (!cancelled) dur = d;
		});
		return () => {
			cancelled = true;
		};
	});

	function fmt(t: number): string {
		const m = Math.floor(t / 60);
		const s = Math.floor(t % 60)
			.toString()
			.padStart(2, '0');
		return `${m}:${s}`;
	}
</script>

{#if next}
	<button
		type="button"
		class="flex w-full items-center gap-3 rounded-xl border border-line bg-surface/60 p-3 text-left transition-colors hover:bg-surface"
		onclick={() => void queue.next()}
	>
		<div class="size-12 shrink-0 overflow-hidden rounded-md">
			<Cover src={next.coverUrl} alt="" />
		</div>
		<div class="min-w-0 flex-1">
			<p class="font-mono text-[10px] uppercase tracking-[0.2em] text-ink-muted">Up next</p>
			<p class="truncate text-sm font-medium text-ink">{next.title}</p>
			<p class="truncate text-xs text-ink-muted">{next.artist}</p>
		</div>
		<span class="font-mono text-xs tabular-nums text-ink-muted">
			{dur !== null ? fmt(dur) : '--:--'}
		</span>
	</button>
{/if}

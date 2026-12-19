<script lang="ts">
	import { player } from '#lib/player/player.svelte.js';

	interface Props {
		showTimes?: boolean;
		class?: string;
	}
	let { showTimes = true, class: className = '' }: Props = $props();

	const max = $derived(player.duration > 0 ? player.duration : 1);

	function fmt(t: number): string {
		if (!Number.isFinite(t) || t < 0) return '0:00';
		const m = Math.floor(t / 60);
		const s = Math.floor(t % 60)
			.toString()
			.padStart(2, '0');
		return `${m}:${s}`;
	}
</script>

<div class="flex items-center gap-3 {className}">
	{#if showTimes}
		<span class="w-10 text-right font-mono text-[11px] tabular-nums text-ink-muted">
			{fmt(player.position)}
		</span>
	{/if}
	<input
		type="range"
		min="0"
		max={max}
		step="0.01"
		value={player.position}
		oninput={(e) => player.seek(Number(e.currentTarget.value))}
		class="min-w-0 flex-1 cursor-pointer"
		style="accent-color: var(--color-accent)"
		aria-label="Seek"
	/>
	{#if showTimes}
		<span class="w-10 font-mono text-[11px] tabular-nums text-ink-muted">
			{fmt(player.duration)}
		</span>
	{/if}
</div>

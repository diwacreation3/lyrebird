<script lang="ts">
	import { player } from '#lib/player/player.svelte.js';

	interface Props {
		bars?: number;
		class?: string;
	}
	let { bars = 4, class: className = '' }: Props = $props();

	// Deterministic phase offsets per bar so they don't move in lockstep.
	const PHASES = [0.0, 1.9, 3.5, 5.1, 0.8, 2.6, 4.2, 5.8];

	// Recomputed whenever energy changes (every RAF frame while playing).
	// Heights oscillate with time + energy so it feels like real audio.
	const heights = $derived.by(() => {
		const out: number[] = [];
		const e = player.energy;
		const t = performance.now() / 1000;
		for (let i = 0; i < bars; i++) {
			if (!player.playing) {
				out.push(22);
			} else {
				const phase = PHASES[i % PHASES.length];
				const wave = 0.5 + 0.5 * Math.sin(t * 7 + phase);
				out.push(22 + wave * (22 + e * 60));
			}
		}
		return out;
	});
</script>

<div class="flex items-end gap-[3px] h-4 {className}" aria-hidden="true">
	{#each heights as h, i (i)}
		<span
			class="w-[3px] rounded-full bg-accent transition-[height,opacity] duration-100 ease-out"
			style="height: {Math.min(100, h)}%; opacity: {player.playing ? 1 : 0.35}"
		></span>
	{/each}
</div>
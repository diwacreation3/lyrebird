<script lang="ts">
	import { onMount } from 'svelte';
	import { player } from '#lib/player/player.svelte.js';

	interface Props {
		bars?: number;
		class?: string;
	}
	let { bars = 4, class: className = '' }: Props = $props();

	const PHASES = [0.0, 1.9, 3.5, 5.1, 0.8, 2.6, 4.2, 5.8];

	let reduced = $state(false);
	onMount(() => {
		const mq = window.matchMedia('(prefers-reduced-motion: reduce)');
		reduced = mq.matches;
		const onChange = () => (reduced = mq.matches);
		mq.addEventListener('change', onChange);
		return () => mq.removeEventListener('change', onChange);
	});

	const heights = $derived.by(() => {
		const out: number[] = [];
		const e = player.energy;
		const t = performance.now() / 1000;
		for (let i = 0; i < bars; i++) {
			if (!player.playing) {
				out.push(30);
			} else if (reduced) {
				// No motion: static bar pattern, opacity still signals playback.
				out.push(35 + ((i * 37) % 40));
			} else {
				const phase = PHASES[i % PHASES.length];
				const wave = 0.5 + 0.5 * Math.sin(t * 7 + phase);
				out.push(Math.min(100, 30 + wave * (22 + e * 55)));
			}
		}
		return out;
	});
</script>

<div class="flex items-end gap-[3px] h-4 {className}" aria-hidden="true">
	{#each heights as h, i (i)}
		<span
			class="w-[3px] rounded-full bg-accent transition-[height,opacity] duration-100 ease-out"
			style="height: {h}%; opacity: {player.playing ? 1 : 0.35}"
		></span>
	{/each}
</div>
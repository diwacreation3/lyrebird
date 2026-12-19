<script lang="ts">
	import { onMount } from 'svelte';
	import { palette } from '#lib/player/palette.svelte.js';
	import { player } from '#lib/player/player.svelte.js';

	interface Props {
		intensity?: number;
		class?: string;
	}
	let { intensity = 1, class: className = '' }: Props = $props();

	let layer0 = $state<string | null>(null);
	let layer1 = $state<string | null>(null);
	let active = $state<0 | 1>(0);
	let lastUrl: string | null = null;

	let reduced = $state(false);
	onMount(() => {
		const mq = window.matchMedia('(prefers-reduced-motion: reduce)');
		reduced = mq.matches;
		const onChange = () => (reduced = mq.matches);
		mq.addEventListener('change', onChange);
		return () => mq.removeEventListener('change', onChange);
	});

	$effect(() => {
		const url = palette.ambient;
		if (url === lastUrl) return;
		lastUrl = url;
		if (!url) return;
		if (active === 0) {
			layer1 = url;
			active = 1;
		} else {
			layer0 = url;
			active = 0;
		}
	});
</script>

<div
	class="pointer-events-none absolute inset-0 overflow-hidden {className}"
	aria-hidden="true"
	style="opacity:{intensity}; --energy:{reduced ? 0 : player.energy}"
>
	<div
		class="absolute inset-0 origin-center bg-cover bg-center blur-3xl saturate-150 transition-opacity duration-[900ms] ease-out will-change-[opacity,transform]"
		style:background-image={layer0 ? `url(${layer0})` : 'none'}
		style:opacity={active === 0 && layer0 ? 0.75 : 0}
		style:transform="scale(calc(1.22 + var(--energy) * 0.10))"
	></div>
	<div
		class="absolute inset-0 origin-center bg-cover bg-center blur-3xl saturate-150 transition-opacity duration-[900ms] ease-out will-change-[opacity,transform]"
		style:background-image={layer1 ? `url(${layer1})` : 'none'}
		style:opacity={active === 1 && layer1 ? 0.75 : 0}
		style:transform="scale(calc(1.22 + var(--energy) * 0.10))"
	></div>

	<div
		class="absolute inset-0 origin-center will-change-[opacity,transform]"
		style="background: radial-gradient(60% 55% at 25% 20%, color-mix(in oklch, var(--color-accent) 45%, transparent), transparent 70%); opacity: calc(0.45 + var(--energy) * 0.45); transform: scale(calc(1 + var(--energy) * 0.08));"
	></div>

	<div class="absolute inset-0 bg-canvas/60"></div>
</div>
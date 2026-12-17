<script lang="ts">
	import '@fontsource-variable/fraunces';
	import '@fontsource-variable/instrument-sans';
	import '@fontsource-variable/jetbrains-mono';
	import { onMount } from 'svelte';
	import favicon from '#lib/assets/favicon.svg';
	import { queue } from '#lib/player/queue.svelte.js';
	import type { LayoutProps } from './$types';

	let { children }: LayoutProps = $props();

	onMount(() => {
		queue.init();
	});
</script>

<svelte:head>
	<link rel="icon" href={favicon} />
</svelte:head>

{@render children()}

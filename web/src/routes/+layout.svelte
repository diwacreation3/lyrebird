<script lang="ts">
	import '@fontsource-variable/fraunces';
	import '@fontsource-variable/instrument-sans';
	import '@fontsource-variable/jetbrains-mono';
	import { onMount } from 'svelte';
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import favicon from '#lib/assets/favicon.svg';
	import { auth } from '#lib/auth.svelte.js';
	import { queue } from '#lib/player/queue.svelte.js';
	import { playReporter } from '#lib/player/play-reporter.svelte.js';
	import { progressReporter } from '#lib/player/progress-reporter.svelte.js';
	import MiniPlayer from '#lib/ui/MiniPlayer.svelte';
	import AppSidebar from '#lib/ui/AppSidebar.svelte';
	import type { LayoutProps } from './$types';

	let { children }: LayoutProps = $props();
	let mobileOpen = $state(false);

	onMount(() => {
		queue.init();
		playReporter.init();
		progressReporter.init();
	});

	const showShell = $derived(
		auth.current !== null &&
			page.url.pathname !== '/login' &&
			!page.url.pathname.startsWith('/dev')
	);
	const inRoom = $derived(page.url.pathname.startsWith('/listen'));

	// Close the mobile drawer on any navigation.
	$effect(() => {
		void page.url.pathname;
		mobileOpen = false;
	});

	// Redirect to /login if session is lost while on a protected route.
	$effect(() => {
		if (
			auth.current === null &&
			page.url.pathname !== '/login' &&
			!page.url.pathname.startsWith('/dev')
		) {
			void goto('/login', { replaceState: true });
		}
	});
</script>

<svelte:head>
	<link rel="icon" href={favicon} />
</svelte:head>

{#if showShell}
	<div class="flex h-dvh overflow-hidden bg-canvas text-ink">
		{#if !mobileOpen}
			<button
				type="button"
				onclick={() => (mobileOpen = true)}
				aria-label="Open sidebar"
				class="fixed left-0 top-16 z-20 h-12 w-6 rounded-r-lg border border-l-0 border-line bg-surface text-ink-muted transition-colors hover:text-ink lg:hidden"
			>
				<svg
					class="mx-auto size-3"
					viewBox="0 0 24 24"
					fill="none"
					stroke="currentColor"
					stroke-width="2.5"
					stroke-linecap="round"
					stroke-linejoin="round"
					aria-hidden="true"
				>
					<path d="m9 18 6-6-6-6" />
				</svg>
			</button>
		{/if}

		<AppSidebar {mobileOpen} onMobileClose={() => (mobileOpen = false)} />

		<div class="flex min-w-0 flex-1 flex-col">
			<header class="flex h-12 shrink-0 items-center border-b border-line px-3 lg:hidden">
				<a href="/" class="font-display text-lg leading-none text-ink">Lyrebird</a>
			</header>

			<main class="min-h-0 flex-1 {inRoom ? 'overflow-hidden' : 'overflow-y-auto'}">
				{@render children()}
			</main>

			{#if !inRoom}
				<MiniPlayer />
			{/if}
		</div>
	</div>
{:else}
	{@render children()}
{/if}

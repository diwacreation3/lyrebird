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
	import type { LayoutProps } from './$types';

	let { children }: LayoutProps = $props();

	onMount(() => {
		queue.init();
		playReporter.init();
		progressReporter.init();
	});

	const showShell = $derived(auth.current !== null && page.url.pathname !== '/login');
	const inRoom = $derived(page.url.pathname.startsWith('/listen'));

	async function signOut() {
		await auth.logout();
		await goto('/login', { replaceState: true });
	}
</script>

<svelte:head>
	<link rel="icon" href={favicon} />
</svelte:head>

{#if showShell}
	<div class="flex h-dvh flex-col overflow-hidden bg-canvas text-ink">
		<header class="shrink-0 border-b border-line bg-surface/60">
			<div class="mx-auto flex max-w-6xl items-center gap-6 px-4 py-3">
				<a href="/" class="font-display text-xl leading-none text-ink">Lyrebird</a>
				<nav class="flex items-center gap-4 text-sm">
					<a href="/" class="text-ink-muted hover:text-ink">Library</a>
					<a href="/playlists" class="text-ink-muted hover:text-ink">Playlists</a>
					<a href="/favorites" class="text-ink-muted hover:text-ink">Favorites</a>
					<a href="/history" class="text-ink-muted hover:text-ink">History</a>
					<a href="/settings" class="text-ink-muted hover:text-ink">Settings</a>
				</nav>
				<div class="ml-auto flex items-center gap-3 font-mono text-xs text-ink-muted">
					{#if auth.current}
						<span class="hidden sm:inline">{auth.current.username}</span>
					{/if}
					<button type="button" onclick={signOut} class="underline hover:text-ink">sign out</button>
				</div>
			</div>
		</header>

		<main class="min-h-0 flex-1 {inRoom ? 'overflow-hidden' : 'overflow-y-auto pb-24'}">
			{@render children()}
		</main>

		{#if !inRoom}
			<MiniPlayer />
		{/if}
	</div>
{:else}
	{@render children()}
{/if}
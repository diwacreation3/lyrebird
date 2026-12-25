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
	let menuOpen = $state(false);

	onMount(() => {
		queue.init();
		playReporter.init();
		progressReporter.init();
	});

	const showShell = $derived(auth.current !== null && page.url.pathname !== '/login');
	const inRoom = $derived(page.url.pathname.startsWith('/listen'));

	// Close the mobile menu on navigation.
	$effect(() => {
		void page.url.pathname;
		menuOpen = false;
	});

	async function signOut() {
		menuOpen = false;
		await auth.logout();
		await goto('/login', { replaceState: true });
	}

		const navItems = $derived.by(() => {
		const items: { href: string; label: string }[] = [
			{ href: '/', label: 'Library' },
			{ href: '/playlists', label: 'Playlists' },
			{ href: '/favorites', label: 'Favorites' },
			{ href: '/history', label: 'History' },
			{ href: '/settings', label: 'Settings' }
		];
		if (auth.current?.role === 'admin') {
			items.push({ href: '/admin', label: 'Admin' });
		}
		return items;
	});
</script>

<svelte:head>
	<link rel="icon" href={favicon} />
</svelte:head>

{#if showShell}
	<div class="flex h-dvh flex-col overflow-hidden bg-canvas text-ink">
		<header class="relative z-30 shrink-0 border-b border-line bg-surface/60">
			<div class="mx-auto flex max-w-6xl items-center gap-4 px-4 py-3 sm:gap-6">
				<a href="/" class="font-display text-xl leading-none text-ink">Lyrebird</a>

				<!-- desktop / tablet: inline nav -->
				<nav class="hidden items-center gap-4 text-sm sm:flex">
					{#each navItems as n (n.href)}
						<a
							href={n.href}
							class={page.url.pathname === n.href
								? 'text-ink'
								: 'text-ink-muted hover:text-ink'}>{n.label}</a
						>
					{/each}
				</nav>

				<div class="ml-auto hidden items-center gap-3 font-mono text-xs text-ink-muted sm:flex">
					{#if auth.current}
						<span>{auth.current.username}</span>
					{/if}
					<button type="button" onclick={signOut} class="underline hover:text-ink">sign out</button>
				</div>

				<!-- mobile: menu toggle -->
				<button
					type="button"
					class="ml-auto rounded-md p-2 text-ink-muted hover:text-ink sm:hidden"
					aria-label="Menu"
					aria-expanded={menuOpen}
					onclick={() => (menuOpen = !menuOpen)}
				>
					{#if menuOpen}
						<svg
							class="size-5"
							viewBox="0 0 24 24"
							fill="none"
							stroke="currentColor"
							stroke-width="2"
							stroke-linecap="round"
							aria-hidden="true"
						>
							<path d="M18 6 6 18M6 6l12 12" />
						</svg>
					{:else}
						<svg
							class="size-5"
							viewBox="0 0 24 24"
							fill="none"
							stroke="currentColor"
							stroke-width="2"
							stroke-linecap="round"
							aria-hidden="true"
						>
							<path d="M4 7h16M4 12h16M4 17h16" />
						</svg>
					{/if}
				</button>
			</div>

			{#if menuOpen}
				<div
					class="absolute inset-x-0 top-full border-b border-line bg-surface shadow-lg sm:hidden"
				>
					<nav class="mx-auto flex max-w-6xl flex-col px-4 py-2">
						{#each navItems as n (n.href)}
							<a
								href={n.href}
								class="rounded-md px-2 py-2.5 text-sm {page.url.pathname === n.href
									? 'text-ink'
									: 'text-ink-muted hover:text-ink'}"
								onclick={() => (menuOpen = false)}>{n.label}</a
							>
						{/each}
						<div class="my-1 h-px bg-line"></div>
						<div
							class="flex items-center justify-between px-2 py-2 font-mono text-xs text-ink-muted"
						>
							{#if auth.current}
								<span>{auth.current.username}</span>
							{/if}
							<button type="button" onclick={signOut} class="underline hover:text-ink">
								sign out
							</button>
						</div>
					</nav>
				</div>
			{/if}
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

<script lang="ts">
	import { onMount } from 'svelte';
	import { page } from '$app/state';
	import { auth } from '#lib/auth.svelte.js';
	import { queue } from '#lib/player/queue.svelte.js';
	import Cover from '#lib/ui/parts/Cover.svelte';
	import favicon from '#lib/assets/favicon.svg';

	interface Props {
		mobileOpen: boolean;
		onMobileClose: () => void;
	}
	let { mobileOpen, onMobileClose }: Props = $props();

	let collapsed = $state(false);

	onMount(() => {
		try {
			collapsed = localStorage.getItem('lyrebird.sidebar.collapsed') === '1';
		} catch {
			/* ignore */
		}
	});

	function toggleCollapse() {
		collapsed = !collapsed;
		try {
			localStorage.setItem('lyrebird.sidebar.collapsed', collapsed ? '1' : '0');
		} catch {
			/* ignore */
		}
	}

	const navItems = $derived.by(() => {
		const items = [
			{ href: '/', label: 'Library', icon: 'library' as const },
			{ href: '/playlists', label: 'Playlists', icon: 'playlists' as const },
			{ href: '/favorites', label: 'Favorites', icon: 'heart' as const },
			{ href: '/history', label: 'History', icon: 'history' as const }
		];
		if (auth.current?.role === 'admin') {
			items.push({ href: '/admin', label: 'Admin', icon: 'admin' as const });
		}
		items.push({ href: '/settings', label: 'Settings', icon: 'settings' as const });
		return items;
	});

	const cur = $derived(queue.current);

	function signOut() {
		onMobileClose();
		void auth.logout();
	}
</script>

{#if mobileOpen}
	<button
		type="button"
		aria-label="Close sidebar"
		class="fixed inset-0 z-30 bg-black/50 lg:hidden"
		onclick={onMobileClose}
	></button>
{/if}

<aside
	class="z-40 flex h-dvh shrink-0 flex-col border-r border-line bg-surface transition-[width,transform] duration-200 ease-out
		fixed inset-y-0 left-0 lg:static
		{mobileOpen ? 'translate-x-0' : '-translate-x-full lg:translate-x-0'}
		{collapsed ? 'w-16' : 'w-60'}"
>
	<!-- Header: logo + collapse arrow -->
	<div class="flex h-14 shrink-0 items-center justify-between gap-2 border-b border-line px-3">
		<a
			href="/"
			onclick={onMobileClose}
			class="flex min-w-0 items-center gap-2"
			title="Lyrebird"
		>
			<img src={favicon} alt="" class="size-7 shrink-0 rounded-md" />
			{#if !collapsed}
				<span class="truncate font-display text-lg leading-none text-ink">Lyrebird</span>
			{/if}
		</a>
		{#if !collapsed}
			<button
				type="button"
				onclick={toggleCollapse}
				aria-label="Collapse sidebar"
				class="hidden shrink-0 rounded-md p-1.5 text-ink-muted transition-colors hover:text-ink lg:flex"
			>
				<svg
					class="size-4"
					viewBox="0 0 24 24"
					fill="none"
					stroke="currentColor"
					stroke-width="2"
					stroke-linecap="round"
					stroke-linejoin="round"
					aria-hidden="true"
				>
					<path d="m15 18-6-6 6-6" />
				</svg>
			</button>
		{/if}
	</div>

	{#if collapsed}
		<button
			type="button"
			onclick={toggleCollapse}
			aria-label="Expand sidebar"
			class="mx-auto mt-2 hidden rounded-md p-1.5 text-ink-muted transition-colors hover:text-ink lg:flex"
		>
			<svg
				class="size-4"
				viewBox="0 0 24 24"
				fill="none"
				stroke="currentColor"
				stroke-width="2"
				stroke-linecap="round"
				stroke-linejoin="round"
				aria-hidden="true"
			>
				<path d="m9 18 6-6-6-6" />
			</svg>
		</button>
	{/if}

	<!-- Nav -->
	<nav class="min-h-0 flex-1 space-y-0.5 overflow-y-auto p-2">
		{#each navItems as item (item.href)}
			{@const active =
				page.url.pathname === item.href ||
				(item.href !== '/' && page.url.pathname.startsWith(item.href + '/'))}
			<a
				href={item.href}
				onclick={onMobileClose}
				title={collapsed ? item.label : undefined}
				class="flex items-center gap-3 rounded-md px-2.5 py-2 text-sm transition-colors
					{active
						? 'bg-accent-subtle text-ink'
						: 'text-ink-muted hover:bg-surface-2 hover:text-ink'}
					{collapsed ? 'justify-center' : ''}"
			>
				<svg
					class="size-4 shrink-0"
					viewBox="0 0 24 24"
					fill="none"
					stroke="currentColor"
					stroke-width="1.75"
					stroke-linecap="round"
					stroke-linejoin="round"
					aria-hidden="true"
				>
					{#if item.icon === 'library'}
						<path d="M8 6h13M8 12h13M8 18h13M3 6h.01M3 12h.01M3 18h.01" />
					{:else if item.icon === 'playlists'}
						<path d="M3 6h13M3 12h9M3 18h5" />
						<circle cx="17" cy="17" r="3" />
						<path d="M20 17V8l-3-1" />
					{:else if item.icon === 'heart'}
						<path
							d="M20.84 4.61a5.5 5.5 0 0 0-7.78 0L12 5.67l-1.06-1.06a5.5 5.5 0 0 0-7.78 7.78l1.06 1.06L12 21.23l7.78-7.78 1.06-1.06a5.5 5.5 0 0 0 0-7.78z"
						/>
					{:else if item.icon === 'history'}
						<circle cx="12" cy="12" r="9" />
						<path d="M12 7v5l3 2" />
					{:else if item.icon === 'admin'}
						<path d="M12 22s8-4 8-10V5l-8-3-8 3v7c0 6 8 10 8 10z" />
					{:else if item.icon === 'settings'}
						<circle cx="12" cy="12" r="3" />
						<path
							d="M12 1v2M12 21v2M4.22 4.22l1.42 1.42M18.36 18.36l1.42 1.42M1 12h2M21 12h2M4.22 19.78l1.42-1.42M18.36 5.64l1.42-1.42"
						/>
					{/if}
				</svg>
				{#if !collapsed}
					<span class="truncate">{item.label}</span>
				{/if}
			</a>
		{/each}
	</nav>

	<!-- Now Playing widget -->
	{#if cur}
		<a
			href="/listen"
			onclick={onMobileClose}
			title={collapsed ? `${cur.title} — ${cur.artist}` : undefined}
			class="mx-2 mb-2 flex items-center gap-2 rounded-md border border-line bg-surface-2 p-2 transition-colors hover:border-accent/50
				{collapsed ? 'justify-center' : ''}"
		>
			<div class="size-9 shrink-0 overflow-hidden rounded-md">
				<Cover src={cur.coverUrl} alt="" />
			</div>
			{#if !collapsed}
				<div class="min-w-0 flex-1">
					<p class="truncate text-xs font-medium text-ink">{cur.title}</p>
					<p class="truncate text-[11px] text-ink-muted">{cur.artist}</p>
				</div>
			{/if}
		</a>
	{/if}

	<!-- Profile -->
	<div class="shrink-0 border-t border-line p-2 {collapsed ? 'flex justify-center' : ''}">
		{#if collapsed}
			<button
				type="button"
				onclick={signOut}
				aria-label="Sign out"
				title="Sign out — {auth.current?.username}"
				class="flex size-8 items-center justify-center rounded-full bg-surface-2 text-[11px] font-medium text-ink-muted transition-colors hover:text-ink"
			>
				{(auth.current?.username ?? '?').slice(0, 2).toUpperCase()}
			</button>
		{:else}
			<div class="flex items-center gap-2 px-1 py-1">
				<span
					class="flex size-8 shrink-0 items-center justify-center rounded-full bg-surface-2 text-[11px] font-medium text-ink-muted"
				>
					{(auth.current?.username ?? '?').slice(0, 2).toUpperCase()}
				</span>
				<div class="min-w-0 flex-1">
					<p class="truncate text-xs font-medium text-ink">{auth.current?.username}</p>
					<button
						type="button"
						onclick={signOut}
						class="text-[11px] text-ink-muted underline hover:text-ink">sign out</button
					>
				</div>
			</div>
		{/if}
	</div>
</aside>
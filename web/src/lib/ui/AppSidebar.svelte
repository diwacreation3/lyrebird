<script lang="ts">
	import { onMount } from 'svelte';
	import { page } from '$app/state';
	import { auth } from '#lib/auth.svelte.js';
	import { queue } from '#lib/player/queue.svelte.js';
	import Cover from '#lib/ui/parts/Cover.svelte';
	import Icon from '#lib/ui/Icon.svelte';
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
		type NavItem = {
			href: string;
			label: string;
			icon: 'library' | 'playlists' | 'favorites' | 'history' | 'admin' | 'settings';
		};
		const items: NavItem[] = [
			{ href: '/', label: 'Library', icon: 'library' },
			{ href: '/playlists', label: 'Playlists', icon: 'playlists' },
			{ href: '/favorites', label: 'Favorites', icon: 'favorites' },
			{ href: '/history', label: 'History', icon: 'history' }
		];
		if (auth.current?.role === 'admin') {
			items.push({ href: '/admin', label: 'Admin', icon: 'admin' });
		}
		items.push({ href: '/settings', label: 'Settings', icon: 'settings' });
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
				<Icon name={item.icon} class="size-4 shrink-0" />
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

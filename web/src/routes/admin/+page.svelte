<script lang="ts">
	import { goto } from '$app/navigation';
	import { auth } from '#lib/auth.svelte.js';
	import UsersTab from '#lib/components/admin/UsersTab.svelte';
	import TracksTab from '#lib/components/admin/TracksTab.svelte';
	import UploadTab from '#lib/components/admin/UploadTab.svelte';
	import DuplicatesTab from '#lib/components/admin/DuplicatesTab.svelte';

	type Tab = 'users' | 'tracks' | 'upload' | 'duplicates';

	let tab = $state<Tab>('users');

	$effect(() => {
		if (auth.current && auth.current.role !== 'admin') {
			void goto('/');
		}
	});
</script>

<svelte:head>
	<title>Admin · Lyrebird</title>
</svelte:head>

<main class="mx-auto max-w-4xl px-4 py-10">
	<header class="mb-6">
		<h1 class="font-display text-heading text-ink">Admin</h1>
		<p class="mt-1 text-sm text-ink-muted">Library, users, and system controls.</p>
	</header>

	<div class="mb-6 flex flex-wrap gap-1 border-b border-line" role="tablist">
		{#each [['users', 'Users'], ['tracks', 'Tracks'], ['upload', 'Upload'], ['duplicates', 'Duplicates']] as [id, label] (id)}
			{@const active = tab === id}
			<button
				type="button"
				role="tab"
				aria-selected={active}
				class="rounded-t-md px-4 py-2 text-sm transition-colors {active
					? 'border-b-2 border-accent font-medium text-ink'
					: 'text-ink-muted hover:text-ink'}"
				onclick={() => (tab = id as Tab)}
			>
				{label}
			</button>
		{/each}
	</div>

	{#if tab === 'users'}
		<UsersTab />
	{:else if tab === 'tracks'}
		<TracksTab />
	{:else if tab === 'upload'}
		<UploadTab />
	{:else if tab === 'duplicates'}
		<DuplicatesTab />
	{/if}
</main>

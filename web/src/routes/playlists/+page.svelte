<script lang="ts">
	import { onMount } from 'svelte';
	import { api, ApiError, type ServerPlaylist } from '#lib/api.js';

	let playlists = $state<ServerPlaylist[]>([]);
	let loading = $state(true);
	let error = $state<string | null>(null);
	let creating = $state(false);
	let newName = $state('');

	async function load() {
		loading = true;
		error = null;
		try {
			const res = await api.listPlaylists();
			playlists = res.playlists;
		} catch (err) {
			error = err instanceof Error ? err.message : 'Failed to load';
		} finally {
			loading = false;
		}
	}

	async function create(e: SubmitEvent) {
		e.preventDefault();
		const name = newName.trim();
		if (!name || creating) return;
		creating = true;
		error = null;
		try {
			const p = await api.createPlaylist(name);
			playlists = [p, ...playlists];
			newName = '';
		} catch (err) {
			error = err instanceof ApiError ? err.message : 'Create failed';
		} finally {
			creating = false;
		}
	}

	async function remove(p: ServerPlaylist) {
		if (!confirm(`Delete playlist "${p.name}"?`)) return;
		try {
			await api.deletePlaylist(p.id);
			playlists = playlists.filter((x) => x.id !== p.id);
		} catch (err) {
			error = err instanceof Error ? err.message : 'Delete failed';
		}
	}

	onMount(() => {
		void load();
	});
</script>

<svelte:head>
	<title>Playlists · Lyrebird</title>
</svelte:head>

<main class="mx-auto max-w-3xl px-4 py-10">
	<header class="mb-6">
		<h1 class="font-display text-heading text-ink">Playlists</h1>
		<p class="mt-1 text-sm text-ink-muted">Your own mixes.</p>
	</header>

	<form onsubmit={create} class="mb-6 flex gap-2">
		<input
			type="text"
			bind:value={newName}
			placeholder="New playlist name"
			maxlength="120"
			class="flex-1 rounded-lg border border-line bg-surface px-3 py-2 text-ink placeholder:text-ink-muted/60 focus:border-accent focus:outline-none"
		/>
		<button
			type="submit"
			disabled={creating || !newName.trim()}
			class="rounded-lg bg-accent px-4 py-2 text-sm font-medium text-accent-fg disabled:opacity-50"
		>
			{creating ? 'Creating…' : 'Create'}
		</button>
	</form>

	{#if error}
		<p class="mb-4 rounded-lg border border-line bg-surface-2 px-3 py-2 text-sm text-ink" role="alert">
			{error}
		</p>
	{/if}

	{#if loading}
		<p class="text-sm text-ink-muted">Loading…</p>
	{:else if playlists.length === 0}
		<p class="text-sm text-ink-muted">No playlists yet. Create one above.</p>
	{:else}
		<ul class="divide-y divide-line rounded-2xl border border-line bg-surface">
			{#each playlists as p (p.id)}
				<li class="flex items-center gap-3 px-4 py-3">
					<a href="/playlists/{p.id}" class="min-w-0 flex-1 hover:opacity-80">
						<p class="truncate font-medium text-ink">{p.name}</p>
						<p class="text-xs text-ink-muted">
							{p.track_count}
							{p.track_count === 1 ? 'track' : 'tracks'}
						</p>
					</a>
					<button
						type="button"
						onclick={() => remove(p)}
						class="rounded-full border border-line px-3 py-1 text-xs text-ink-muted hover:text-ink"
					>
						Delete
					</button>
				</li>
			{/each}
		</ul>
	{/if}
</main>

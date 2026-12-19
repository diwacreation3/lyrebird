<script lang="ts">
	import { onMount } from 'svelte';
	import { api, ApiError, type ServerPlaylist } from '#lib/api.js';

	interface Props {
		trackId: string;
		variant?: 'icon' | 'text';
		direction?: 'up' | 'down';
		class?: string;
	}
	let { trackId, variant = 'icon', direction = 'down', class: className = '' }: Props = $props();

	let open = $state(false);
	let loading = $state(false);
	let error = $state<string | null>(null);
	let playlists = $state<ServerPlaylist[]>([]);
	let busyId = $state<string | null>(null);

	let creating = $state(false);
	let newName = $state('');
	let creatingBusy = $state(false);

	let root = $state<HTMLDivElement | null>(null);
	let buttonEl = $state<HTMLButtonElement | null>(null);

	function focusOnMount(node: HTMLInputElement): void {
		queueMicrotask(() => node.focus());
	}

	async function loadPlaylists(): Promise<void> {
		loading = true;
		error = null;
		try {
			const res = await api.listPlaylists(trackId);
			playlists = res.playlists;
		} catch (err) {
			error = err instanceof Error ? err.message : 'Failed to load playlists';
		} finally {
			loading = false;
		}
	}

	async function toggleOpen(e: MouseEvent): Promise<void> {
		e.stopPropagation();
		if (open) {
			open = false;
			return;
		}
		open = true;
		creating = false;
		newName = '';
		await loadPlaylists();
	}

	async function togglePlaylist(p: ServerPlaylist, e: MouseEvent): Promise<void> {
		e.stopPropagation();
		if (busyId) return;
		busyId = p.id;
		error = null;
		try {
			if (p.contains_track) {
				await api.removePlaylistTrack(p.id, trackId);
				playlists = playlists.map((x) =>
					x.id === p.id
						? { ...x, contains_track: false, track_count: Math.max(0, x.track_count - 1) }
						: x
				);
			} else {
				const res = await api.addPlaylistTrack(p.id, trackId);
				playlists = playlists.map((x) =>
					x.id === p.id
						? { ...x, contains_track: true, track_count: res.playlist.track_count }
						: x
				);
			}
		} catch (err) {
			error = err instanceof ApiError ? err.message : 'Update failed';
		} finally {
			busyId = null;
		}
	}

	async function createAndAdd(e: SubmitEvent): Promise<void> {
		e.preventDefault();
		const name = newName.trim();
		if (!name || creatingBusy) return;
		creatingBusy = true;
		error = null;
		try {
			const p = await api.createPlaylist(name);
			const res = await api.addPlaylistTrack(p.id, trackId);
			playlists = [
				{ ...p, contains_track: true, track_count: res.playlist.track_count },
				...playlists
			];
			newName = '';
			creating = false;
		} catch (err) {
			error = err instanceof ApiError ? err.message : 'Create failed';
		} finally {
			creatingBusy = false;
		}
	}

	function onDocClick(e: MouseEvent): void {
		if (!open) return;
		if (root && e.target instanceof Node && root.contains(e.target)) return;
		open = false;
	}

	function onKey(e: KeyboardEvent): void {
		if (e.key === 'Escape' && open) {
			open = false;
			buttonEl?.focus();
		}
	}

	onMount(() => {
		document.addEventListener('mousedown', onDocClick);
		document.addEventListener('keydown', onKey);
		return () => {
			document.removeEventListener('mousedown', onDocClick);
			document.removeEventListener('keydown', onKey);
		};
	});
</script>

<div bind:this={root} class="relative inline-flex {className}">
	{#if variant === 'text'}
		<button
			bind:this={buttonEl}
			type="button"
			onclick={toggleOpen}
			aria-haspopup="menu"
			aria-expanded={open}
			class="flex items-center gap-1.5 rounded-full border border-line px-3 py-1.5 text-xs text-ink-muted transition-colors hover:text-ink"
		>
			<svg
				class="size-3.5"
				viewBox="0 0 24 24"
				fill="none"
				stroke="currentColor"
				stroke-width="2"
				stroke-linecap="round"
				aria-hidden="true"
			>
				<path d="M12 5v14M5 12h14" />
			</svg>
			Add to playlist
		</button>
	{:else}
		<button
			bind:this={buttonEl}
			type="button"
			onclick={toggleOpen}
			aria-label="Add to playlist"
			aria-haspopup="menu"
			aria-expanded={open}
			class="rounded-full p-1.5 text-ink-muted transition-colors hover:text-ink"
		>
			<svg
				class="size-4"
				viewBox="0 0 24 24"
				fill="none"
				stroke="currentColor"
				stroke-width="2"
				stroke-linecap="round"
				aria-hidden="true"
			>
				<circle cx="12" cy="12" r="9" />
				<path d="M12 8v8M8 12h8" />
			</svg>
		</button>
	{/if}

	{#if open}
		<div
			role="menu"
			class="absolute z-30 w-60 rounded-xl border border-line bg-surface p-1.5 shadow-xl {direction ===
			'up'
				? 'bottom-full right-0 mb-1.5'
				: 'top-full right-0 mt-1.5'}"
		>
			{#if loading}
				<p class="px-2 py-2 text-xs text-ink-muted">Loading playlists…</p>
			{:else}
				{#if error}
					<p class="px-2 py-1.5 text-xs text-ink-muted" role="alert">{error}</p>
				{/if}

				{#if creating}
					<form onsubmit={createAndAdd} class="flex items-center gap-1 px-1 py-1">
						<input
							type="text"
							bind:value={newName}
							placeholder="Playlist name"
							maxlength="120"
							use:focusOnMount
							class="min-w-0 flex-1 rounded-md border border-line bg-surface-2 px-2 py-1 text-xs text-ink focus:border-accent focus:outline-none"
						/>
						<button
							type="submit"
							disabled={creatingBusy || !newName.trim()}
							class="rounded-md bg-accent px-2 py-1 text-xs font-medium text-accent-fg disabled:opacity-50"
						>
							{creatingBusy ? '…' : 'Add'}
						</button>
					</form>
				{:else}
					<button
						type="button"
						role="menuitem"
						class="flex w-full items-center gap-2 rounded-md px-2 py-1.5 text-left text-xs text-ink transition-colors hover:bg-surface-2"
						onclick={(e) => {
							e.stopPropagation();
							creating = true;
						}}
					>
						<svg
							class="size-3.5"
							viewBox="0 0 24 24"
							fill="none"
							stroke="currentColor"
							stroke-width="2"
							stroke-linecap="round"
							aria-hidden="true"
						>
							<path d="M12 5v14M5 12h14" />
						</svg>
						New playlist…
					</button>
					<div class="my-1 h-px bg-line"></div>
				{/if}

				{#if playlists.length === 0 && !creating}
					<p class="px-2 py-2 text-xs text-ink-muted">No playlists yet.</p>
				{/if}

				<div class="max-h-56 overflow-y-auto">
					{#each playlists as p (p.id)}
						<button
							type="button"
							role="menuitemcheckbox"
							aria-checked={!!p.contains_track}
							disabled={busyId === p.id}
							onclick={(e) => togglePlaylist(p, e)}
							class="flex w-full items-center gap-2 rounded-md px-2 py-1.5 text-left text-xs transition-colors hover:bg-surface-2 disabled:opacity-50"
						>
							<span
								class="flex size-4 shrink-0 items-center justify-center rounded border {p.contains_track
									? 'border-accent bg-accent text-accent-fg'
									: 'border-line'}"
							>
								{#if p.contains_track}
									<svg
										class="size-2.5"
										viewBox="0 0 24 24"
										fill="none"
										stroke="currentColor"
										stroke-width="3"
										stroke-linecap="round"
										stroke-linejoin="round"
										aria-hidden="true"
									>
										<path d="M20 6 9 17l-5-5" />
									</svg>
								{/if}
							</span>
							<span class="truncate text-ink">{p.name}</span>
							<span class="ml-auto shrink-0 font-mono text-[10px] text-ink-muted"
								>{p.track_count}</span
							>
						</button>
					{/each}
				</div>
			{/if}
		</div>
	{/if}
</div>

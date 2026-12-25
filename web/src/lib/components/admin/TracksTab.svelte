<script lang="ts">
	import { onMount } from 'svelte';
	import { api, ApiError, coverUrl, type ServerTrack } from '#lib/api.js';
	import Cover from '#lib/ui/parts/Cover.svelte';

	let query = $state('');
	let results = $state<ServerTrack[]>([]);
	let loading = $state(false);
	let error = $state<string | null>(null);

	let selected = $state<ServerTrack | null>(null);
	let editTitle = $state('');
	let editArtist = $state('');
	let editAlbum = $state('');
	let editAlbumArtist = $state('');
	let editTrackNo = $state('');
	let editDiscNo = $state('');
	let editYear = $state('');
	let editGenre = $state('');
	let saving = $state(false);
	let unlocking = $state(false);
	let coverBusy = $state(false);
	let feedback = $state<string | null>(null);

	function populateForm(t: ServerTrack): void {
		editTitle = t.title ?? '';
		editArtist = t.artist ?? '';
		editAlbum = t.album ?? '';
		editAlbumArtist = t.album_artist ?? '';
		editTrackNo = t.track_no ? String(t.track_no) : '';
		editDiscNo = t.disc_no ? String(t.disc_no) : '';
		editYear = t.year ? String(t.year) : '';
		editGenre = t.genre ?? '';
	}

	async function doSearch(): Promise<void> {
		loading = true;
		error = null;
		feedback = null;
		try {
			const q = query.trim();
			if (q) {
				const res = await api.search(q, 50);
				results = res.tracks;
			} else {
				const res = await api.listTracks(undefined, 50);
				results = res.tracks;
			}
		} catch (err) {
			error = err instanceof ApiError ? err.message : 'Search failed';
		} finally {
			loading = false;
		}
	}

	function selectTrack(t: ServerTrack): void {
		selected = t;
		populateForm(t);
		error = null;
		feedback = null;
	}

	function deselect(): void {
		selected = null;
		error = null;
		feedback = null;
	}

	async function save(): Promise<void> {
		if (!selected || saving) return;
		saving = true;
		error = null;
		feedback = null;
		try {
			const updated = await api.patchTrack(selected.id, {
				title: editTitle,
				artist: editArtist,
				album: editAlbum,
				album_artist: editAlbumArtist,
				track_no: Number(editTrackNo) || 0,
				disc_no: Number(editDiscNo) || 0,
				year: Number(editYear) || 0,
				genre: editGenre
			});
			selected = updated;
			results = results.map((r) => (r.id === updated.id ? updated : r));
			feedback = 'Saved. Metadata is locked against future scans.';
		} catch (err) {
			error = err instanceof ApiError ? err.message : 'Save failed';
		} finally {
			saving = false;
		}
	}

	async function unlock(): Promise<void> {
		if (!selected || unlocking) return;
		unlocking = true;
		error = null;
		feedback = null;
		try {
			const updated = await api.unlockTrack(selected.id);
			selected = updated;
			populateForm(updated);
			results = results.map((r) => (r.id === updated.id ? updated : r));
			feedback = 'Unlocked. Metadata re-extracted from the file on disk.';
		} catch (err) {
			error = err instanceof ApiError ? err.message : 'Unlock failed';
		} finally {
			unlocking = false;
		}
	}

	async function onCoverFile(e: Event): Promise<void> {
		if (!selected || coverBusy) return;
		const input = e.currentTarget as HTMLInputElement;
		const file = input.files?.[0];
		input.value = '';
		if (!file) return;
		coverBusy = true;
		error = null;
		feedback = null;
		try {
			const updated = await api.uploadTrackCover(selected.id, file);
			selected = updated;
			results = results.map((r) => (r.id === updated.id ? updated : r));
			feedback = 'Cover uploaded.';
		} catch (err) {
			error = err instanceof ApiError ? err.message : 'Cover upload failed';
		} finally {
			coverBusy = false;
		}
	}

	async function revertCover(): Promise<void> {
		if (!selected || coverBusy) return;
		coverBusy = true;
		error = null;
		feedback = null;
		try {
			const updated = await api.revertTrackCover(selected.id);
			selected = updated;
			results = results.map((r) => (r.id === updated.id ? updated : r));
			feedback = 'Cover reverted to the file on disk.';
		} catch (err) {
			error = err instanceof ApiError ? err.message : 'Cover revert failed';
		} finally {
			coverBusy = false;
		}
	}

	function coverSourceLabel(t: ServerTrack): string {
		switch (t.cover_source) {
			case 'embedded':
				return 'from file';
			case 'folder':
				return 'from folder';
			case 'manual':
				return 'manual upload';
			default:
				return 'no cover';
		}
	}

	onMount(() => {
		void doSearch();
	});
</script>

{#if error}
	<p class="mb-4 rounded-lg border border-line bg-surface-2 px-3 py-2 text-sm text-ink" role="alert">
		{error}
	</p>
{/if}
{#if feedback}
	<p class="mb-4 rounded-lg border border-line bg-accent-subtle px-3 py-2 text-sm text-ink">
		{feedback}
	</p>
{/if}

{#if selected}
	<!-- Edit form -->
	<div class="mb-4 flex items-center justify-between gap-2">
		<button
			type="button"
			onclick={deselect}
			class="rounded-full border border-line px-3 py-1 text-xs text-ink-muted hover:text-ink"
		>
			← Back to search
		</button>
		{#if selected.locked}
			<span
				class="rounded-full bg-accent-subtle px-2 py-0.5 font-mono text-[10px] uppercase tracking-wider text-accent"
			>
				locked
			</span>
		{/if}
	</div>

	<form
		onsubmit={(e) => {
			e.preventDefault();
			void save();
		}}
		class="rounded-2xl border border-line bg-surface p-4"
	>
		<p class="truncate font-mono text-[11px] text-ink-muted">{selected.path}</p>

		<!-- Cover -->
		<div class="mt-4 flex items-start gap-4">
			<div class="size-28 shrink-0 overflow-hidden rounded-lg border border-line">
				<Cover src={coverUrl(selected.cover_hash)} alt="" />
			</div>
			<div class="min-w-0 flex-1">
				<p class="font-mono text-[10px] uppercase tracking-[0.2em] text-ink-muted">Cover</p>
				<p class="mt-1 text-xs text-ink-muted">Source: {coverSourceLabel(selected)}</p>
				<div class="mt-2 flex flex-wrap items-center gap-2">
					<label
						class="cursor-pointer rounded-full border border-line px-3 py-1 text-xs text-ink-muted hover:text-ink"
					>
						{coverBusy ? 'Working…' : 'Upload image'}
						<input
							type="file"
							accept="image/*"
							class="hidden"
							disabled={coverBusy}
							onchange={onCoverFile}
						/>
					</label>
					{#if selected.cover_source === 'manual'}
						<button
							type="button"
							disabled={coverBusy}
							onclick={revertCover}
							class="rounded-full border border-line px-3 py-1 text-xs text-ink-muted hover:text-ink disabled:opacity-30"
						>
							Revert to disk
						</button>
					{/if}
				</div>
			</div>
		</div>

		<!-- Fields -->
		<div class="mt-5 grid grid-cols-1 gap-3 sm:grid-cols-2">
			<label class="flex flex-col gap-1">
				<span class="font-mono text-[10px] uppercase tracking-[0.2em] text-ink-muted">Title</span>
				<input
					type="text"
					bind:value={editTitle}
					class="rounded-lg border border-line bg-surface-2 px-3 py-2 text-sm text-ink focus:border-accent focus:outline-none"
				/>
			</label>
			<label class="flex flex-col gap-1">
				<span class="font-mono text-[10px] uppercase tracking-[0.2em] text-ink-muted">Artist</span>
				<input
					type="text"
					bind:value={editArtist}
					class="rounded-lg border border-line bg-surface-2 px-3 py-2 text-sm text-ink focus:border-accent focus:outline-none"
				/>
			</label>
			<label class="flex flex-col gap-1">
				<span class="font-mono text-[10px] uppercase tracking-[0.2em] text-ink-muted">Album</span>
				<input
					type="text"
					bind:value={editAlbum}
					class="rounded-lg border border-line bg-surface-2 px-3 py-2 text-sm text-ink focus:border-accent focus:outline-none"
				/>
			</label>
			<label class="flex flex-col gap-1">
				<span class="font-mono text-[10px] uppercase tracking-[0.2em] text-ink-muted"
					>Album artist</span
				>
				<input
					type="text"
					bind:value={editAlbumArtist}
					class="rounded-lg border border-line bg-surface-2 px-3 py-2 text-sm text-ink focus:border-accent focus:outline-none"
				/>
			</label>
			<label class="flex flex-col gap-1">
				<span class="font-mono text-[10px] uppercase tracking-[0.2em] text-ink-muted">Track #</span>
				<input
					type="number"
					min="0"
					bind:value={editTrackNo}
					class="rounded-lg border border-line bg-surface-2 px-3 py-2 text-sm text-ink focus:border-accent focus:outline-none"
				/>
			</label>
			<label class="flex flex-col gap-1">
				<span class="font-mono text-[10px] uppercase tracking-[0.2em] text-ink-muted">Disc #</span>
				<input
					type="number"
					min="0"
					bind:value={editDiscNo}
					class="rounded-lg border border-line bg-surface-2 px-3 py-2 text-sm text-ink focus:border-accent focus:outline-none"
				/>
			</label>
			<label class="flex flex-col gap-1">
				<span class="font-mono text-[10px] uppercase tracking-[0.2em] text-ink-muted">Year</span>
				<input
					type="number"
					min="0"
					max="9999"
					bind:value={editYear}
					class="rounded-lg border border-line bg-surface-2 px-3 py-2 text-sm text-ink focus:border-accent focus:outline-none"
				/>
			</label>
			<label class="flex flex-col gap-1">
				<span class="font-mono text-[10px] uppercase tracking-[0.2em] text-ink-muted">Genre</span>
				<input
					type="text"
					bind:value={editGenre}
					class="rounded-lg border border-line bg-surface-2 px-3 py-2 text-sm text-ink focus:border-accent focus:outline-none"
				/>
			</label>
		</div>

		<div class="mt-5 flex flex-wrap items-center gap-2">
			<button
				type="submit"
				disabled={saving}
				class="rounded-lg bg-accent px-4 py-2 text-sm font-medium text-accent-fg disabled:opacity-50"
			>
				{saving ? 'Saving…' : 'Save'}
			</button>
			{#if selected.locked}
				<button
					type="button"
					disabled={unlocking}
					onclick={unlock}
					class="rounded-full border border-line px-3 py-1.5 text-xs text-ink-muted hover:text-ink disabled:opacity-30"
				>
					{unlocking ? 'Unlocking…' : 'Unlock (restore from file)'}
				</button>
			{/if}
		</div>
	</form>
{:else}
	<!-- Search + results -->
	<form
		onsubmit={(e) => {
			e.preventDefault();
			void doSearch();
		}}
		class="mb-4 flex gap-2"
	>
		<input
			type="text"
			bind:value={query}
			placeholder="Search title, artist, album…"
			class="min-w-0 flex-1 rounded-lg border border-line bg-surface px-3 py-2 text-sm text-ink placeholder:text-ink-muted/60 focus:border-accent focus:outline-none"
		/>
		<button
			type="submit"
			disabled={loading}
			class="rounded-lg bg-accent px-4 py-2 text-sm font-medium text-accent-fg disabled:opacity-50"
		>
			{loading ? 'Searching…' : 'Search'}
		</button>
	</form>

	{#if loading}
		<p class="text-sm text-ink-muted">Searching…</p>
	{:else if results.length === 0}
		<p class="text-sm text-ink-muted">No tracks match.</p>
	{:else}
		<ul class="divide-y divide-line rounded-2xl border border-line bg-surface">
			{#each results as t (t.id)}
				<li>
					<button
						type="button"
						class="flex w-full items-center gap-3 px-3 py-2.5 text-left transition-colors hover:bg-surface-2"
						onclick={() => selectTrack(t)}
					>
						<div class="size-10 shrink-0 overflow-hidden rounded-md">
							<Cover src={coverUrl(t.cover_hash)} alt="" />
						</div>
						<div class="min-w-0 flex-1">
							<p class="truncate text-sm font-medium text-ink">
								{t.title?.trim() || t.path.split('/').pop()}
							</p>
							<p class="truncate text-xs text-ink-muted">
								{t.artist || 'Unknown Artist'}{#if t.album} · {t.album}{/if}
							</p>
						</div>
						{#if t.locked}
							<span
								class="rounded-full bg-accent-subtle px-2 py-0.5 font-mono text-[10px] uppercase tracking-wider text-accent"
							>
								locked
							</span>
						{/if}
						<span
							class="hidden w-9 shrink-0 text-right font-mono text-[10px] uppercase tracking-wider text-ink-muted sm:inline"
							>{t.format}</span
						>
					</button>
				</li>
			{/each}
		</ul>
	{/if}
{/if}

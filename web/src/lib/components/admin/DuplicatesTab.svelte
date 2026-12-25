<script lang="ts">
	import { onMount } from 'svelte';
	import { api, ApiError, coverUrl, type DuplicateGroup, type ServerTrack } from '#lib/api.js';
	import Cover from '#lib/ui/parts/Cover.svelte';

	let groups = $state<DuplicateGroup[]>([]);
	let loading = $state(true);
	let error = $state<string | null>(null);
	let feedback = $state<string | null>(null);
	let busyId = $state<string | null>(null);

	async function load(): Promise<void> {
		loading = true;
		error = null;
		try {
			const res = await api.adminListDuplicates();
			groups = res.groups;
		} catch (err) {
			error = err instanceof ApiError ? err.message : 'Failed to load duplicates';
		} finally {
			loading = false;
		}
	}

	async function remove(t: ServerTrack): Promise<void> {
		if (busyId) return;
		const msg = `Move this file to trash?\n\n${t.path}\n\nIt will be recoverable from your data_dir/trash folder but will disappear from the library.`;
		if (!confirm(msg)) return;
		busyId = t.id;
		error = null;
		feedback = null;
		try {
			await api.adminDeleteDuplicate(t.id);
			feedback = `Moved to trash: ${t.path}`;
			await load();
		} catch (err) {
			error = err instanceof ApiError ? err.message : 'Delete failed';
		} finally {
			busyId = null;
		}
	}

	function fmtBytes(n: number): string {
		if (n < 1024) return `${n} B`;
		if (n < 1024 * 1024) return `${(n / 1024).toFixed(1)} KB`;
		return `${(n / (1024 * 1024)).toFixed(1)} MB`;
	}

	function shortHash(h: string): string {
		return h.slice(0, 12) + '…';
	}

	onMount(() => {
		void load();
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

{#if loading}
	<p class="text-sm text-ink-muted">Loading duplicates…</p>
{:else if groups.length === 0}
	<p class="text-sm text-ink-muted">
		No exact duplicates found. The scanner compares files by SHA-256 content hash.
	</p>
{:else}
	<p class="mb-3 text-sm text-ink-muted">
		{groups.length}
		{groups.length === 1 ? 'group' : 'groups'} of byte-identical files. Move the extras to trash to
		free up space.
	</p>

	<div class="space-y-4">
		{#each groups as g (g.content_hash)}
			<section class="rounded-2xl border border-line bg-surface p-4">
				<header class="mb-3 flex items-center justify-between gap-2">
					<p class="font-mono text-[10px] uppercase tracking-[0.2em] text-ink-muted">
						{shortHash(g.content_hash)} · {fmtBytes(g.size)} · {g.tracks.length} copies
					</p>
				</header>
				<ul class="divide-y divide-line rounded-xl border border-line">
					{#each g.tracks as t (t.id)}
						<li class="flex items-center gap-3 px-3 py-2.5">
							<div class="size-10 shrink-0 overflow-hidden rounded-md">
								<Cover src={coverUrl(t.cover_hash)} alt="" />
							</div>
							<div class="min-w-0 flex-1">
								<p class="truncate text-sm font-medium text-ink">
									{t.title?.trim() || t.path.split('/').pop()}
								</p>
								<p class="truncate font-mono text-[11px] text-ink-muted">{t.path}</p>
							</div>
							<button
								type="button"
								disabled={busyId === t.id}
								onclick={() => remove(t)}
								class="shrink-0 rounded-full border border-line px-3 py-1 text-xs text-ink-muted hover:text-ink disabled:opacity-30"
							>
								{busyId === t.id ? 'Working…' : 'Move to trash'}
							</button>
						</li>
					{/each}
				</ul>
			</section>
		{/each}
	</div>
{/if}
<script lang="ts">
	import { api, ApiError, type UploadTrackResponse } from '#lib/api.js';

	let uploading = $state(false);
	let error = $state<string | null>(null);
	let result = $state<UploadTrackResponse | null>(null);
	let scanning = $state(false);
	let scanMsg = $state<string | null>(null);

	async function onFileChange(e: Event): Promise<void> {
		const input = e.currentTarget as HTMLInputElement;
		const file = input.files?.[0];
		input.value = '';
		if (!file) return;
		uploading = true;
		error = null;
		result = null;
		scanMsg = null;
		try {
			result = await api.uploadLibraryTrack(file);
		} catch (err) {
			error = err instanceof ApiError ? err.message : 'Upload failed';
		} finally {
			uploading = false;
		}
	}

	async function doScan(): Promise<void> {
		if (scanning) return;
		scanning = true;
		scanMsg = null;
		try {
			const res = await api.triggerScan();
			scanMsg = res.triggered
				? 'Scan started in the background. Give it a moment for the library to refresh.'
				: 'A scan is already in progress.';
		} catch (err) {
			scanMsg = err instanceof ApiError ? err.message : 'Scan trigger failed';
		} finally {
			scanning = false;
		}
	}

	function fmtBytes(n: number): string {
		if (n < 1024) return `${n} B`;
		if (n < 1024 * 1024) return `${(n / 1024).toFixed(1)} KB`;
		return `${(n / (1024 * 1024)).toFixed(1)} MB`;
	}
</script>

<section class="mb-6 rounded-2xl border border-line bg-surface p-4">
	<p class="font-mono text-[10px] uppercase tracking-[0.2em] text-ink-muted">Upload music</p>
	<p class="mt-1 text-xs text-ink-muted">
		Files land in <code class="font-mono text-ink">{'_uploads/'}</code> under your music root.
		Allowed: mp3, opus, m4a, flac (up to 300 MB). A scan is triggered automatically.
	</p>
	<div class="mt-4 flex flex-wrap items-center gap-3">
		<label
			class="cursor-pointer rounded-lg bg-accent px-4 py-2 text-sm font-medium text-accent-fg {uploading
				? 'opacity-50'
				: ''}"
		>
			{uploading ? 'Uploading…' : 'Choose audio file'}
			<input
				type="file"
				accept=".mp3,.opus,.m4a,.flac,audio/*"
				class="hidden"
				disabled={uploading}
				onchange={onFileChange}
			/>
		</label>
		<button
			type="button"
			onclick={doScan}
			disabled={scanning}
			class="rounded-full border border-line px-3 py-1.5 text-xs text-ink-muted hover:text-ink disabled:opacity-30"
		>
			{scanning ? 'Starting…' : 'Scan library now'}
		</button>
	</div>
</section>

{#if error}
	<p class="mb-4 rounded-lg border border-line bg-surface-2 px-3 py-2 text-sm text-ink" role="alert">
		{error}
	</p>
{/if}

{#if scanMsg}
	<p class="mb-4 rounded-lg border border-line bg-surface-2 px-3 py-2 text-sm text-ink">
		{scanMsg}
	</p>
{/if}

{#if result}
	<section class="rounded-2xl border border-line bg-surface p-4">
		<p class="font-mono text-[10px] uppercase tracking-[0.2em] text-accent">Uploaded</p>
		<p class="mt-2 truncate font-medium text-ink">{result.filename}</p>
		<p class="mt-1 font-mono text-[11px] text-ink-muted">{result.path}</p>
		<p class="mt-1 text-xs text-ink-muted">{fmtBytes(result.size)}</p>
		<p class="mt-2 text-xs text-ink-muted">
			{#if result.scan_triggered}
				Scan triggered — the new track will appear in the library shortly.
			{:else}
				A scan was already running. Run "Scan library now" again in a moment.
			{/if}
		</p>
	</section>
{/if}

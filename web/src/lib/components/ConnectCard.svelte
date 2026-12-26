<script lang="ts">
	import { onMount } from 'svelte';
	import { api } from '#lib/api.js';

	let baseUrl = $state('');

	onMount(async () => {
		try {
			const info = await api.info();
			baseUrl = info.base_url;
		} catch {
			/* silent — QR is still useful even if URL text fails */
		}
	});
</script>

<section class="rounded-2xl border border-line bg-surface p-5">
	<p class="font-mono text-[10px] uppercase tracking-[0.2em] text-ink-muted">Connect a device</p>
	<h2 class="mt-1 font-display text-xl text-ink">Lyrebird mobile app</h2>
	<p class="mt-1 text-sm text-ink-muted">
		Point the app at this server. Scan the code, or type the address.
	</p>

	<div class="mt-4 flex flex-col items-center gap-4 sm:flex-row">
		<img
			src="/api/v1/connect/qr.png"
			alt="QR code for connecting the mobile app"
			class="size-40 shrink-0 rounded-lg bg-white p-1"
			loading="lazy"
		/>
		<div class="min-w-0 flex-1">
			{#if baseUrl}
				<p class="font-mono text-[10px] uppercase tracking-[0.2em] text-ink-muted">Server URL</p>
				<p class="mt-1 break-all font-mono text-sm text-ink">{baseUrl}</p>
			{/if}
			<ol class="mt-3 space-y-1 text-xs text-ink-muted">
				<li>1. Install the Lyrebird app on your phone</li>
				<li>2. Open the app → "Add server" → scan this code</li>
				<li>3. Sign in with your username and password</li>
			</ol>
		</div>
	</div>
</section>

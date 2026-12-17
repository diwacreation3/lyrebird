<script lang="ts">
	import { goto } from '$app/navigation';
	import { auth } from '#lib/auth.svelte.js';
	import ThemeSwitcher from '../lib/components/ThemeSwitcher.svelte';

	async function signOut() {
		await auth.logout();
		await goto('/login', { replaceState: true });
	}
</script>

<main class="min-h-screen bg-canvas text-ink transition-colors duration-500">
	<div class="mx-auto flex min-h-screen max-w-2xl flex-col items-center justify-center gap-8 px-6 py-16">
			<header
		class="fixed top-4 right-4 z-10 flex items-center gap-3 text-xs font-mono text-ink-muted"
	>
		{#if auth.current}
			<span>signed in as <span class="text-ink">{auth.current.username}</span></span>
			<button type="button" onclick={signOut} class="underline hover:text-ink">sign out</button>
		{/if}
	</header>

		<ThemeSwitcher />

		<section class="w-full rounded-2xl border border-line bg-surface p-5 transition-colors duration-500">
			<div class="flex items-center gap-4">
				<div
					class="size-20 shrink-0 rounded-lg bg-linear-to-br from-accent to-accent-muted shadow-inner"
					aria-hidden="true"
				></div>
				<div class="min-w-0 flex-1">
					<p class="font-mono text-[10px] uppercase tracking-[0.2em] text-accent">On the turntable</p>
					<h2 class="mt-1 truncate font-display text-2xl text-ink">Sleepless in the Orchard</h2>
					<p class="truncate text-sm text-ink-muted">The Nightingales</p>
				</div>
			</div>

			<div class="mt-5 h-1 w-full overflow-hidden rounded-full bg-surface-2">
				<div class="h-full w-2/5 rounded-full bg-accent"></div>
			</div>
			<div class="mt-1.5 flex justify-between font-mono text-[11px] text-ink-muted">
				<span>1:42</span>
				<span>4:08</span>
			</div>
		</section>

		<section class="w-full rounded-2xl border border-line bg-surface p-5 transition-colors duration-500">
			<p class="font-mono text-[10px] uppercase tracking-[0.2em] text-ink-muted">Lyrics</p>
			<div class="mt-3 space-y-2 font-display text-lyric">
				<p class="text-ink-muted opacity-50">The orchard sleeps beneath the moon</p>
				<p class="text-accent">and every leaf remembers June</p>
				<p class="text-ink-muted opacity-50">I keep the record spinning low</p>
			</div>
		</section>

		<div class="flex flex-wrap items-center justify-center gap-3">
			<button class="rounded-full bg-accent px-4 py-2 text-sm font-medium text-accent-fg transition-colors duration-200">Play</button>
			<button class="rounded-full border border-line bg-surface px-4 py-2 text-sm text-ink transition-colors duration-200">Queue</button>
			<button class="rounded-full bg-accent-subtle px-4 py-2 text-sm text-accent-muted transition-colors duration-200">Shuffle</button>
		</div>
	</div>
</main>

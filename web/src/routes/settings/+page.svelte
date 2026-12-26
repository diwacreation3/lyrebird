<script lang="ts">
	import ThemeSwitcher from '#lib/components/ThemeSwitcher.svelte';
	import ConnectCard from '#lib/components/ConnectCard.svelte';
</script>

<svelte:head>
	<title>Settings · Lyrebird</title>
</svelte:head>

<main class="mx-auto flex max-w-2xl flex-col gap-8 px-4 py-10">
	<div>
		<h1 class="font-display text-heading text-ink">Settings</h1>
		<p class="mt-1 text-sm text-ink-muted">Preferences for this browser.</p>
	</div>

	<section class="rounded-2xl border border-line bg-surface p-5">
		<p class="font-mono text-[10px] uppercase tracking-[0.2em] text-ink-muted">Appearance</p>
		<h2 class="mt-1 font-display text-xl text-ink">Room theme</h2>
		<p class="mt-1 text-sm text-ink-muted">Color palette for the whole app.</p>
		<div class="mt-4">
			<ThemeSwitcher />
		</div>
	</section>

	<ConnectCard />
</main>

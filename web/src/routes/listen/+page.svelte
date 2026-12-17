<script lang="ts">
	import { goto } from '$app/navigation';
	import { queue } from '#lib/player/queue.svelte.js';
	import AmbientBackdrop from '#lib/ui/parts/AmbientBackdrop.svelte';
	import Cover from '#lib/ui/parts/Cover.svelte';
	import Equalizer from '#lib/ui/parts/Equalizer.svelte';
	import ProgressBar from '#lib/ui/parts/ProgressBar.svelte';
	import TrackMeta from '#lib/ui/parts/TrackMeta.svelte';
	import Transport from '#lib/ui/parts/Transport.svelte';
	import UpNext from '#lib/ui/parts/UpNext.svelte';

	const cur = $derived(queue.current);
</script>

<svelte:head>
	<title>{cur ? `${cur.title} · Listen` : 'Listen'} · Lyrebird</title>
</svelte:head>

<div class="relative flex flex-1 flex-col overflow-hidden">
	{#if cur}
		<AmbientBackdrop />

		<div class="relative mx-auto w-full max-w-5xl flex-1 px-4 py-8 lg:py-12">
			<div class="grid items-center gap-10 lg:grid-cols-[minmax(0,1fr)_340px]">
				<!-- Turntable: cover, meta, progress, transport -->
				<div class="flex flex-col items-center gap-6">
					<div
						class="relative aspect-square w-full max-w-[440px] overflow-hidden rounded-3xl shadow-2xl shadow-black/25"
					>
						<Cover src={cur.coverUrl} alt="" />
					</div>

					<div class="w-full max-w-[440px]">
						<div class="flex items-center justify-center gap-2">
							<Equalizer bars={5} class="shrink-0" />
							<p class="font-mono text-[10px] uppercase tracking-[0.2em] text-ink-muted">
								On the turntable
							</p>
						</div>
						<div class="mt-2 text-center">
							<TrackMeta track={cur} size="lg" />
						</div>
						<div class="mt-5">
							<ProgressBar />
						</div>
						<div class="mt-4 flex justify-center">
							<Transport size="lg" showShuffle showRepeat />
						</div>
					</div>
				</div>

				<!-- Right column: up next + queue -->
				<aside class="flex flex-col gap-4">
					<UpNext />

					<div class="rounded-xl border border-line bg-surface/60 p-3 backdrop-blur-sm">
						<p class="font-mono text-[10px] uppercase tracking-[0.2em] text-ink-muted">
							Queue · {queue.tracks.length}
						</p>
						<ul class="mt-2 max-h-72 divide-y divide-line overflow-y-auto pr-1">
							{#each queue.tracks as t, i (t.id)}
								{@const isCurrent = i === queue.index}
								<li>
									<button
										type="button"
										class="flex w-full items-center gap-2 rounded-md px-2 py-1.5 text-left text-sm transition-colors {isCurrent
											? 'text-accent'
											: 'text-ink-muted hover:text-ink'}"
										onclick={() => void queue.playIndex(i, true)}
									>
										<span class="w-5 shrink-0 text-right font-mono text-[10px] tabular-nums">
											{i + 1}
										</span>
										<span class="truncate">{t.title}</span>
									</button>
								</li>
							{/each}
						</ul>
					</div>
				</aside>
			</div>
		</div>
	{:else}
		<div class="relative mx-auto flex max-w-md flex-col items-center gap-4 px-4 py-24 text-center">
			<h1 class="font-display text-heading text-ink">The sleeve is empty.</h1>
			<p class="text-sm text-ink-muted">Pick a record from the library to start the room.</p>
			<button
				type="button"
				class="rounded-full bg-accent px-5 py-2 text-sm font-medium text-accent-fg"
				onclick={() => goto('/')}
			>
				Open library
			</button>
		</div>
	{/if}
</div>
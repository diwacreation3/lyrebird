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

<div class="relative flex h-full min-h-0 flex-1 flex-col overflow-y-auto lg:overflow-hidden">
	{#if cur}
		<AmbientBackdrop />

		<div
			class="relative z-10 mx-auto flex h-full min-h-0 w-full max-w-6xl flex-col px-4 py-4 lg:py-6"
		>
			<div
				class="grid min-h-0 flex-1 grid-cols-1 items-center gap-6 lg:grid-cols-[minmax(0,1fr)_360px]"
			>
				<!-- Turntable: cover, meta, progress, transport -->
				<div class="flex min-h-0 flex-col items-center justify-center gap-4">
					<div
						class="relative aspect-square w-full max-w-[min(440px,54vh)] overflow-hidden rounded-3xl shadow-2xl shadow-black/25"
					>
						<Cover src={cur.coverUrl} alt="" />
					</div>

					<div class="w-full max-w-[min(440px,54vh)]">
						<div class="flex items-center justify-center gap-2">
							<Equalizer bars={5} class="shrink-0" />
							<p class="font-mono text-[10px] uppercase tracking-[0.2em] text-ink-muted">
								On the turntable
							</p>
						</div>
						<div class="mt-1 text-center">
							<TrackMeta track={cur} size="lg" />
						</div>
						<div class="mt-3">
							<ProgressBar />
						</div>
						<div class="mt-2 flex justify-center">
							<Transport size="lg" showShuffle showRepeat />
						</div>
					</div>
				</div>

				<!-- Right column: up next + queue -->
				<aside class="flex min-h-0 flex-col gap-3 lg:h-full lg:justify-center">
					<div class="shrink-0">
						<UpNext />
					</div>

					<div
						class="flex min-h-0 flex-1 flex-col rounded-xl border border-line bg-surface/60 p-3 backdrop-blur-sm lg:max-h-[52vh]"
					>
						<p class="shrink-0 font-mono text-[10px] uppercase tracking-[0.2em] text-ink-muted">
							Queue · {queue.tracks.length}
						</p>
						<ul class="mt-2 min-h-0 flex-1 divide-y divide-line overflow-y-auto pr-1">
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
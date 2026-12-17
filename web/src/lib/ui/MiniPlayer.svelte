<script lang="ts">
	import { goto } from '$app/navigation';
	import { player } from '#lib/player/player.svelte.js';
	import { queue } from '#lib/player/queue.svelte.js';

	function fmt(t: number): string {
		if (!Number.isFinite(t)) return '0:00';
		const m = Math.floor(t / 60);
		const s = Math.floor(t % 60)
			.toString()
			.padStart(2, '0');
		return `${m}:${s}`;
	}
</script>

{#if queue.current}
	<div
		class="fixed bottom-0 inset-x-0 z-20 border-t border-line bg-surface/90 backdrop-blur supports-[backdrop-filter]:bg-surface/70"
	>
		<div class="mx-auto flex max-w-5xl items-center gap-3 px-4 py-2.5">
			<button
				type="button"
				class="flex min-w-0 flex-1 items-center gap-3 text-left"
				onclick={() => goto('/listen')}
			>
				{#if queue.current.coverUrl}
					<img src={queue.current.coverUrl} alt="" class="size-10 shrink-0 rounded-md object-cover" />
				{:else}
					<div class="size-10 shrink-0 rounded-md bg-surface-2"></div>
				{/if}
				<div class="min-w-0">
					<p class="truncate text-sm font-medium text-ink">{queue.current.title}</p>
					<p class="truncate text-xs text-ink-muted">{queue.current.artist}</p>
				</div>
			</button>

			<div class="flex items-center gap-1">
				<button
					type="button"
					class="rounded-full p-2 text-ink-muted hover:text-ink"
					aria-label="Previous"
					onclick={() => void queue.prev()}
				>
					⏮
				</button>
				<button
					type="button"
					class="rounded-full bg-accent p-2.5 text-accent-fg"
					aria-label={player.playing ? 'Pause' : 'Play'}
					onclick={() => player.toggle()}
				>
					{player.playing ? '⏸' : '▶'}
				</button>
				<button
					type="button"
					class="rounded-full p-2 text-ink-muted hover:text-ink"
					aria-label="Next"
					onclick={() => void queue.next()}
				>
					⏭
				</button>
			</div>

			<span class="hidden sm:inline font-mono text-[11px] tabular-nums text-ink-muted">
				{fmt(player.position)} / {fmt(player.duration)}
			</span>
		</div>
	</div>
{/if}
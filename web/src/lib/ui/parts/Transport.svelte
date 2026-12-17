<script lang="ts">
	import { player } from '#lib/player/player.svelte.js';
	import { queue } from '#lib/player/queue.svelte.js';

	interface Props {
		size?: 'sm' | 'md' | 'lg';
		showShuffle?: boolean;
		showRepeat?: boolean;
	}
	let { size = 'md', showShuffle = false, showRepeat = false }: Props = $props();

	const cfg = {
		sm: { btn: 'p-1.5', play: 'p-2', icon: 'size-4' },
		md: { btn: 'p-2', play: 'p-3', icon: 'size-5' },
		lg: { btn: 'p-2.5', play: 'p-4', icon: 'size-6' }
	} as const;
	const c = $derived(cfg[size]);
</script>

<div class="flex items-center gap-1">
	{#if showShuffle}
		<button
			type="button"
			class="rounded-full {c.btn} transition-colors {queue.shuffle
				? 'text-accent'
				: 'text-ink-muted hover:text-ink'}"
			aria-label="Shuffle"
			aria-pressed={queue.shuffle}
			onclick={() => queue.toggleShuffle()}
		>
			<svg
				class={c.icon}
				viewBox="0 0 24 24"
				fill="none"
				stroke="currentColor"
				stroke-width="2"
				stroke-linecap="round"
				stroke-linejoin="round"
				aria-hidden="true"
			>
				<path d="M16 3h5v5" /><path d="M4 20 21 3" /><path d="M21 16v5h-5" /><path d="m15 15 6 6" />
			</svg>
		</button>
	{/if}

	<button
		type="button"
		class="rounded-full {c.btn} text-ink-muted hover:text-ink"
		aria-label="Previous"
		onclick={() => void queue.prev()}
	>
		<svg class={c.icon} viewBox="0 0 24 24" fill="currentColor" aria-hidden="true">
			<path d="M6 5h2v14H6zM20 5v14l-11-7z" />
		</svg>
	</button>

	<button
		type="button"
		class="rounded-full {c.play} bg-accent text-accent-fg transition-transform active:scale-95"
		aria-label={player.playing ? 'Pause' : 'Play'}
		onclick={() => player.toggle()}
	>
		{#if player.playing}
			<svg class={c.icon} viewBox="0 0 24 24" fill="currentColor" aria-hidden="true">
				<path d="M7 5h4v14H7zM13 5h4v14h-4z" />
			</svg>
		{:else}
			<svg class={c.icon} viewBox="0 0 24 24" fill="currentColor" aria-hidden="true">
				<path d="M7 4v16l13-8z" />
			</svg>
		{/if}
	</button>

	<button
		type="button"
		class="rounded-full {c.btn} text-ink-muted hover:text-ink"
		aria-label="Next"
		onclick={() => void queue.next()}
	>
		<svg class={c.icon} viewBox="0 0 24 24" fill="currentColor" aria-hidden="true">
			<path d="M16 5h2v14h-2zM4 5v14l11-7z" />
		</svg>
	</button>

	{#if showRepeat}
		<button
			type="button"
			class="relative rounded-full {c.btn} transition-colors {queue.repeat !== 'off'
				? 'text-accent'
				: 'text-ink-muted hover:text-ink'}"
			aria-label="Repeat"
			aria-pressed={queue.repeat !== 'off'}
			onclick={() => queue.cycleRepeat()}
		>
			<svg
				class={c.icon}
				viewBox="0 0 24 24"
				fill="none"
				stroke="currentColor"
				stroke-width="2"
				stroke-linecap="round"
				stroke-linejoin="round"
				aria-hidden="true"
			>
				<path d="m17 2 4 4-4 4" /><path d="M3 11v-1a4 4 0 0 1 4-4h14" />
				<path d="m7 22-4-4 4-4" /><path d="M21 13v1a4 4 0 0 1-4 4H3" />
			</svg>
			{#if queue.repeat === 'one'}
				<span
					class="absolute -right-0.5 -top-0.5 rounded-full bg-accent px-1 font-mono text-[8px] leading-tight text-accent-fg"
					>1</span
				>
			{/if}
		</button>
	{/if}
</div>
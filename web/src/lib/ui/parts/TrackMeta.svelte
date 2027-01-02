<script lang="ts">
	import type { Track } from '#lib/types.js';

	interface Props {
		track: Track | null;
		size?: 'sm' | 'md' | 'lg' | 'xl';
	}
	let { track, size = 'md' }: Props = $props();

	const titleSize = {
		sm: 'text-sm',
		md: 'text-lg',
		lg: 'text-2xl',
		xl: 'text-display'
	} as const;
	const artistSize = {
		sm: 'text-xs',
		md: 'text-sm',
		lg: 'text-base',
		xl: 'text-lg'
	} as const;
</script>

{#if track}
	<div class="min-w-0">
		<p class="line-clamp-2 font-display text-ink {titleSize[size]}">{track.title}</p>
		<p class="truncate text-ink-muted {artistSize[size]}">
			{track.artist}{#if track.album} · {track.album}{/if}
		</p>
	</div>
{/if}

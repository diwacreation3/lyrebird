<script lang="ts">
	import { favorites } from '#lib/favorites.svelte.js';

	interface Props {
		trackId: string;
		size?: 'sm' | 'md';
		class?: string;
	}
	let { trackId, size = 'md', class: className = '' }: Props = $props();

	const fav = $derived(favorites.has(trackId));
	const dims = $derived(size === 'sm' ? 'size-4' : 'size-5');
	const pad = $derived(size === 'sm' ? 'p-1.5' : 'p-2');

	async function onClick(e: MouseEvent): Promise<void> {
		e.stopPropagation();
		await favorites.toggle(trackId);
	}
</script>

<button
	type="button"
	onclick={onClick}
	aria-label={fav ? 'Remove from favorites' : 'Add to favorites'}
	aria-pressed={fav}
	class="rounded-full {pad} transition-colors {fav
		? 'text-accent'
		: 'text-ink-muted hover:text-ink'} {className}"
>
	{#if fav}
		<svg class={dims} viewBox="0 0 24 24" fill="currentColor" aria-hidden="true">
			<path
				d="M12 21s-7.5-4.35-10-9.28C.5 8.05 2.36 4.5 6 4.5c2.04 0 3.6 1.1 4.5 2.5h1c.9-1.4 2.46-2.5 4.5-2.5 3.64 0 5.5 3.55 4 7.22C19.5 16.65 12 21 12 21z"
			/>
		</svg>
	{:else}
		<svg
			class={dims}
			viewBox="0 0 24 24"
			fill="none"
			stroke="currentColor"
			stroke-width="2"
			stroke-linejoin="round"
			aria-hidden="true"
		>
			<path
				d="M12 21s-7.5-4.35-10-9.28C.5 8.05 2.36 4.5 6 4.5c2.04 0 3.6 1.1 4.5 2.5h1c.9-1.4 2.46-2.5 4.5-2.5 3.64 0 5.5 3.55 4 7.22C19.5 16.65 12 21 12 21z"
			/>
		</svg>
	{/if}
</button>

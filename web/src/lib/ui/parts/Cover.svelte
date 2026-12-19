<script lang="ts">
	interface Props {
		src?: string | null;
		alt?: string;
		class?: string;
	}
	let { src = null, alt = '', class: className = '' }: Props = $props();
</script>

{#if src}
	<img {src} {alt} class="h-full w-full object-cover {className}" loading="lazy" decoding="async" />
{:else}
	<div class="h-full w-full bg-linear-to-br from-accent/70 to-accent-muted {className}"></div>
{/if}

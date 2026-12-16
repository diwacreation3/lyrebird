<script lang="ts">
	import { THEMES, theme } from '../theme.svelte';
</script>

<div class="flex flex-wrap items-center justify-center gap-2" role="radiogroup" aria-label="Room theme">
	{#each THEMES as t (t.id)}
		{@const selected = theme.current === t.id}
		<button
			type="button"
			role="radio"
			aria-checked={selected}
			title={t.description}
			onclick={() => theme.set(t.id)}
			class="flex items-center gap-2 rounded-full border px-3 py-1.5 font-mono text-xs transition-colors duration-200 {selected
				? 'border-accent bg-accent-subtle text-ink'
				: 'border-line bg-surface text-ink-muted hover:text-ink'}"
		>
			<span class="flex -space-x-1" aria-hidden="true">
				{#each t.swatches as c, i (i)}
					<span class="size-3 rounded-full border border-black/10" style="background:{c}"></span>
				{/each}
			</span>
			<span>{t.label}</span>
		</button>
	{/each}
</div>

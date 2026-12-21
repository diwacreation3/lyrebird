<script lang="ts">
    import { goto } from "$app/navigation";
    import { player } from "#lib/player/player.svelte.js";
    import { queue } from "#lib/player/queue.svelte.js";
    import Cover from "./parts/Cover.svelte";
    import TrackMeta from "./parts/TrackMeta.svelte";
    import Transport from "./parts/Transport.svelte";
    import Equalizer from "./parts/Equalizer.svelte";

    const cur = $derived(queue.current);
    const pct = $derived(
        player.duration > 0 ? (player.position / player.duration) * 100 : 0,
    );

    function fmt(t: number): string {
        if (!Number.isFinite(t) || t < 0) return "0:00";
        const m = Math.floor(t / 60);
        const s = Math.floor(t % 60)
            .toString()
            .padStart(2, "0");
        return `${m}:${s}`;
    }
</script>

{#if cur}
    <div
        class="fixed inset-x-0 bottom-0 z-20 border-t border-line bg-surface/90 backdrop-blur supports-[backdrop-filter]:bg-surface/70"
    >
        <div class="h-0.5 w-full bg-surface-2">
            <div
                class="h-full bg-accent transition-[width] duration-200"
                style="width:{pct}%"
            ></div>
        </div>
        <div class="mx-auto flex max-w-5xl items-center gap-2 px-3 py-2 sm:gap-3 sm:px-4 sm:py-2.5">
            <button
                type="button"
                class="flex min-w-0 flex-1 items-center gap-3 text-left"
                onclick={() => goto("/listen")}
            >
                <div class="size-10 shrink-0 overflow-hidden rounded-md">
                    <Cover src={cur.coverUrl} alt="" />
                </div>
                <TrackMeta track={cur} size="sm" />
                <Equalizer bars={4} class="ml-2 shrink-0" />
            </button>

            <Transport size="sm" />

            <span
                class="hidden w-24 text-right font-mono text-[11px] tabular-nums text-ink-muted sm:inline"
            >
                {fmt(player.position)} / {fmt(player.duration)}
            </span>
        </div>
    </div>
{/if}

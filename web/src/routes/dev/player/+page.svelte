<script lang="ts">
	import { onMount } from "svelte";
	import ThemeSwitcher from "#lib/components/ThemeSwitcher.svelte";
	import { player } from "#lib/player/player.svelte.js";
	import { queue } from "#lib/player/queue.svelte.js";
	import type { Track } from "#lib/types.js";
	// --- Synthetic demo assets (no network, no files) -------------------

	function makeWavBlobUrl(
		freqs: number[],
		duration: number,
		sampleRate = 22050,
	): string {
		const n = Math.floor(duration * sampleRate);
		const buf = new ArrayBuffer(44 + n * 2);
		const v = new DataView(buf);
		const w = (o: number, s: string) => {
			for (let i = 0; i < s.length; i++)
				v.setUint8(o + i, s.charCodeAt(i));
		};
		w(0, "RIFF");
		v.setUint32(4, 36 + n * 2, true);
		w(8, "WAVE");
		w(12, "fmt ");
		v.setUint32(16, 16, true);
		v.setUint16(20, 1, true);
		v.setUint16(22, 1, true);
		v.setUint32(24, sampleRate, true);
		v.setUint32(28, sampleRate * 2, true);
		v.setUint16(32, 2, true);
		v.setUint16(34, 16, true);
		w(36, "data");
		v.setUint32(40, n * 2, true);
		for (let i = 0; i < n; i++) {
			const t = i / sampleRate;
			let s = 0;
			for (const f of freqs) s += Math.sin(2 * Math.PI * f * t);
			s /= freqs.length;
			const env = Math.min(
				1,
				i / (sampleRate * 0.05),
				(n - i) / (sampleRate * 0.05),
			);
			v.setInt16(
				44 + i * 2,
				Math.max(-1, Math.min(1, s * 0.35 * env)) * 32767,
				true,
			);
		}
		return URL.createObjectURL(new Blob([buf], { type: "audio/wav" }));
	}

	function makeCoverDataUrl(c1: string, c2: string): string {
		const c = document.createElement("canvas");
		c.width = 128;
		c.height = 128;
		const ctx = c.getContext("2d")!;
		const g = ctx.createLinearGradient(0, 0, 128, 128);
		g.addColorStop(0, c1);
		g.addColorStop(1, c2);
		ctx.fillStyle = g;
		ctx.fillRect(0, 0, 128, 128);
		ctx.beginPath();
		ctx.arc(64, 64, 30, 0, Math.PI * 2);
		ctx.fillStyle = "rgba(0,0,0,0.35)";
		ctx.fill();
		ctx.beginPath();
		ctx.arc(64, 64, 6, 0, Math.PI * 2);
		ctx.fillStyle = "rgba(255,255,255,0.6)";
		ctx.fill();
		return c.toDataURL("image/png");
	}

	onMount(() => {
		player.attach();
		queue.init();

		const tracks: Track[] = [
			{
				id: "demo-1",
				title: "Emerald Trial",
				artist: "Demo Synth",
				album: "Dev Player Tests",
				coverUrl: makeCoverDataUrl("#064e3b", "#34d399"),
				streamUrl: makeWavBlobUrl([220, 330], 2.5),
			},
			{
				id: "demo-2",
				title: "Violet Hour",
				artist: "Demo Synth",
				album: "Dev Player Tests",
				coverUrl: makeCoverDataUrl("#3b0764", "#ec4899"),
				streamUrl: makeWavBlobUrl([294, 440], 3),
			},
			{
				id: "demo-3",
				title: "Amber Drift",
				artist: "Demo Synth",
				album: "Dev Player Tests",
				coverUrl: makeCoverDataUrl("#78350f", "#f59e0b"),
				streamUrl: makeWavBlobUrl([349, 523], 2),
			},
		];
		void queue.setQueue(tracks, 0, false);
	});

	function fmt(t: number): string {
		if (!Number.isFinite(t)) return "0:00";
		const m = Math.floor(t / 60);
		const s = Math.floor(t % 60)
			.toString()
			.padStart(2, "0");
		return `${m}:${s}`;
	}
</script>

<main class="min-h-screen bg-canvas p-8 text-ink">
	<div class="mx-auto flex max-w-2xl flex-col gap-6">
		<header class="flex items-center justify-between">
			<h1 class="font-display text-3xl">Player dev — 3.4</h1>
			<a
				class="font-mono text-xs text-ink-muted hover:underline"
				href="/"
			>
				home
			</a>
		</header>

		<ThemeSwitcher />

		<section
			class="rounded-2xl border border-line bg-surface p-5 transition-colors duration-500"
		>
			{#if queue.current}
				<div class="flex items-center gap-4">
					<img
						src={queue.current.coverUrl}
						alt=""
						class="size-20 rounded-lg"
					/>
					<div class="min-w-0 flex-1">
						<p
							class="font-mono text-[10px] uppercase tracking-[0.2em] text-accent"
						>
							Track {queue.index + 1}/{queue.tracks.length}
						</p>
						<h2 class="truncate font-display text-2xl">
							{queue.current.title}
						</h2>
						<p class="truncate text-sm text-ink-muted">
							{queue.current.artist}
						</p>
					</div>
				</div>

				<div class="mt-4 flex items-center gap-3">
					<span class="font-mono text-xs text-ink-muted">
						{fmt(player.position)}
					</span>
					<input
						type="range"
						class="flex-1"
						min="0"
						max={player.duration || 1}
						step="0.01"
						value={player.position}
						oninput={(e) =>
							player.seek(Number(e.currentTarget.value))}
						aria-label="Seek"
					/>
					<span class="font-mono text-xs text-ink-muted">
						{fmt(player.duration)}
					</span>
				</div>

				<div class="mt-4 flex items-center justify-center gap-4">
					<button
						class="rounded-full border border-line px-3 py-1 text-sm"
						onclick={() => void queue.prev()}
					>
						Prev
					</button>
					<button
						class="rounded-full bg-accent px-5 py-2 font-medium text-accent-fg"
						onclick={() => player.toggle()}
					>
						{player.playing ? "Pause" : "Play"}
					</button>
					<button
						class="rounded-full border border-line px-3 py-1 text-sm"
						onclick={() => void queue.next()}
					>
						Next
					</button>
				</div>

				<p
					class="mt-3 text-center font-mono text-[11px] text-ink-muted"
				>
					energy: {player.energy.toFixed(2)}
					{#if player.loading}
						(loading)
					{/if}
					{#if player.error}
						· {player.error}
					{/if}
				</p>
				<div
					class="mt-1 h-1 w-full overflow-hidden rounded-full bg-surface-2"
				>
					<div
						class="h-full bg-accent transition-[width] duration-100"
						style="width: {(player.energy * 100).toFixed(0)}%"
					></div>
				</div>
			{:else}
				<p class="text-ink-muted">No current track.</p>
			{/if}
		</section>

		<section
			class="rounded-2xl border border-line bg-surface p-5 transition-colors duration-500"
		>
			<p
				class="font-mono text-[10px] uppercase tracking-[0.2em] text-ink-muted"
			>
				Queue
			</p>
			<ul class="mt-2 divide-y divide-line">
				{#each queue.tracks as t, i (t.id)}
					<li class="flex items-center justify-between py-2">
						<button
							class="truncate text-left text-sm hover:underline"
							onclick={() => void queue.playIndex(i, true)}
						>
							<span class="font-mono text-xs text-ink-muted">
								{i + 1}.
							</span>
							{t.title}
						</button>
						{#if i === queue.index}
							<span
								class="font-mono text-[10px] uppercase text-accent"
							>
								current
							</span>
						{/if}
					</li>
				{/each}
			</ul>
			<div class="mt-3 flex gap-3 text-xs">
				<button
					class="rounded-full border border-line px-3 py-1"
					onclick={() => queue.toggleShuffle()}
				>
					Shuffle: {queue.shuffle ? "on" : "off"}
				</button>
				<button
					class="rounded-full border border-line px-3 py-1"
					onclick={() => queue.cycleRepeat()}
				>
					Repeat: {queue.repeat}
				</button>
			</div>
		</section>
	</div>
</main>

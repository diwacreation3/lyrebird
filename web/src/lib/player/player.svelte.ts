// Audio controller: wraps an HTMLAudioElement, exposes reactive state,
// samples RMS energy from an AnalyserNode, and supports seeking to a
// specific start position (resume) once metadata loads.

class PlayerController {
	// reactive
	position = $state(0);
	duration = $state(0);
	buffered = $state(0);
	playing = $state(false);
	loading = $state(false);
	error = $state<string | null>(null);
	volume = $state(1);
	energy = $state(0);
	outputLagMs = $state(150);
	currentSrc = $state<string | null>(null);

	// internal
	#audio: HTMLAudioElement | null = null;
	#ctx: AudioContext | null = null;
	#analyser: AnalyserNode | null = null;
	#source: MediaElementAudioSourceNode | null = null;
	#energyBuf: Float32Array<ArrayBuffer> | null = null;
	#rafId: number | null = null;
	#endedListeners: Set<() => void> = new Set();
	#beforeLoadListeners: Set<() => void> = new Set();
	#pendingSeek: number | null = null;
	#attached = false;

	// Lag-compensated position: audio output lags behind currentTime
	// (device output buffer + playback latency hint). Subtract it so the
	// lyric highlight matches what the user actually hears.
	get lyricPosition(): number {
		const t = this.position - this.outputLagMs / 1000;
		return t < 0 ? 0 : t;
	}

	attach(): void {
		if (this.#attached || typeof window === 'undefined') return;
		const audio = new Audio();
		audio.preload = 'metadata';
		audio.volume = this.volume;
		this.#audio = audio;

		audio.addEventListener('loadedmetadata', () => {
			this.duration = Number.isFinite(audio.duration) ? audio.duration : 0;
			if (this.#pendingSeek !== null) {
				const t = this.#pendingSeek;
				this.#pendingSeek = null;
				const d = this.duration;
				if (d === 0 || t < d - 2) {
					try {
						audio.currentTime = t;
						this.position = t;
					} catch {
						/* not ready */
					}
				}
			}
		});
		audio.addEventListener('durationchange', () => {
			this.duration = Number.isFinite(audio.duration) ? audio.duration : 0;
		});
		audio.addEventListener('timeupdate', () => {
			this.position = audio.currentTime;
		});
		audio.addEventListener('progress', () => {
			try {
				if (audio.buffered.length > 0) {
					this.buffered = audio.buffered.end(audio.buffered.length - 1);
				}
			} catch {
				/* ignore */
			}
		});
		audio.addEventListener('play', () => {
			this.playing = true;
		});
		audio.addEventListener('playing', () => {
			this.playing = true;
			this.loading = false;
			this.#startEnergy();
		});
		audio.addEventListener('pause', () => {
			this.playing = false;
		});
		audio.addEventListener('waiting', () => {
			this.loading = true;
		});
		audio.addEventListener('canplay', () => {
			this.loading = false;
		});
		audio.addEventListener('ended', () => {
			this.playing = false;
			this.#stopEnergy();
			for (const cb of this.#endedListeners) {
				try {
					cb();
				} catch {
					/* one bad listener shouldn't break others */
				}
			}
		});
		audio.addEventListener('error', () => {
			this.loading = false;
			this.playing = false;
			this.error = 'Playback failed';
		});
		audio.addEventListener('volumechange', () => {
			this.volume = audio.volume;
		});

		this.#attached = true;
	}

	/**
	 * Load a new source. If startAt > 0, seek there once metadata is known.
	 * Fires onBeforeLoad callbacks synchronously BEFORE resetting position,
	 * so progress reporters can flush the outgoing track's position.
	 */
	async load(src: string, autoplay = false, startAt = 0): Promise<void> {
		this.attach();
		const audio = this.#audio;
		if (!audio) return;

		for (const cb of this.#beforeLoadListeners) {
			try {
				cb();
			} catch {
				/* ignore */
			}
		}

		this.error = null;
		this.loading = true;
		this.position = 0;
		this.duration = 0;
		this.buffered = 0;
		this.currentSrc = src;
		this.#pendingSeek = startAt > 0 ? startAt : null;
		audio.src = src;

		if (autoplay) await this.play();
	}

	async play(): Promise<void> {
		this.attach();
		const audio = this.#audio;
		if (!audio) return;
		this.error = null;

		if (!this.#ctx) {
			try {
				this.#createGraph(audio);
			} catch {
				/* graph is optional */
			}
		}
		if (this.#ctx && this.#ctx.state === 'suspended') {
			this.#ctx.resume().catch(() => {});
		}

		try {
			await audio.play();
			this.#startEnergy();
		} catch (err: unknown) {
			const name =
				err && typeof err === 'object' && 'name' in err
					? String((err as { name?: string }).name)
					: '';
			if (name !== 'NotAllowedError') this.error = 'Cannot play this track';
			this.playing = false;
		}
	}

	pause(): void {
		this.#audio?.pause();
	}

	toggle(): void {
		if (this.playing) this.pause();
		else void this.play();
	}

	seek(seconds: number): void {
		const audio = this.#audio;
		if (!audio) return;
		const d = Number.isFinite(audio.duration) ? audio.duration : this.duration;
		const clamped = Math.max(0, Math.min(seconds, d || seconds));
		try {
			audio.currentTime = clamped;
			this.position = clamped;
		} catch {
			/* not ready */
		}
	}

	seekBy(delta: number): void {
		this.seek((this.#audio?.currentTime ?? this.position) + delta);
	}

	setVolume(v: number): void {
		const clamped = Math.max(0, Math.min(1, v));
		this.volume = clamped;
		if (this.#audio) this.#audio.volume = clamped;
	}

	/** Registers an ended listener. Multiple listeners allowed. */
	onEnded(cb: () => void): void {
		this.#endedListeners.add(cb);
	}

	/** Registers a callback fired at the start of load(), before state resets. */
	onBeforeLoad(cb: () => void): void {
		this.#beforeLoadListeners.add(cb);
	}

	#createGraph(audio: HTMLAudioElement): void {
		const Ctor: typeof AudioContext | undefined =
			window.AudioContext ??
			(window as unknown as { webkitAudioContext?: typeof AudioContext }).webkitAudioContext;
		if (!Ctor) return;
		const ctx = new Ctor({ latencyHint: 'playback' });
		const source = ctx.createMediaElementSource(audio);
		const analyser = ctx.createAnalyser();
		analyser.fftSize = 2048;
		analyser.smoothingTimeConstant = 0.6;
		source.connect(analyser);
		analyser.connect(ctx.destination);
		this.#ctx = ctx;
		this.#source = source;
		this.#analyser = analyser;
		this.#energyBuf = new Float32Array(analyser.fftSize);
	}

	#startEnergy(): void {
		if (this.#rafId != null) return;
		const tick = () => {
			if (!this.playing) {
				this.#rafId = null;
				this.energy = 0;
				return;
			}
			const audio = this.#audio;
			if (audio) {
				const t = audio.currentTime;
				if (t !== this.position) this.position = t;
			}
			const analyser = this.#analyser;
			const buf = this.#energyBuf;
			if (analyser && buf) {
				analyser.getFloatTimeDomainData(buf);
				let sum = 0;
				for (let i = 0; i < buf.length; i++) sum += buf[i] * buf[i];
				const rms = Math.sqrt(sum / buf.length);
				const target = Math.min(1, rms * 3);
				const alpha = target > this.energy ? 0.5 : 0.08;
				this.energy = this.energy + (target - this.energy) * alpha;
			}
			this.#rafId = requestAnimationFrame(tick);
		};
		this.#rafId = requestAnimationFrame(tick);
	}

	#stopEnergy(): void {
		if (this.#rafId != null) {
			cancelAnimationFrame(this.#rafId);
			this.#rafId = null;
		}
		this.energy = 0;
	}
}

export const player = new PlayerController();

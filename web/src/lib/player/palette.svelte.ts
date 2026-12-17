// Palette engine: extracts the dominant saturated color from the current
// cover and writes runtime accent vars on <html>.

type RGB = { r: number; g: number; b: number };

function loadImage(src: string): Promise<HTMLImageElement> {
	return new Promise((resolve, reject) => {
		const img = new Image();
		img.decoding = 'async';
		img.onload = () => resolve(img);
		img.onerror = () => reject(new Error('image load failed'));
		img.src = src;
	});
}

function extractAccent(src: string): Promise<RGB | null> {
	return loadImage(src).then((img) => {
		const size = 64;
		const canvas = document.createElement('canvas');
		canvas.width = size;
		canvas.height = size;
		const ctx = canvas.getContext('2d', { willReadFrequently: true });
		if (!ctx) return null;
		ctx.drawImage(img, 0, 0, size, size);

		let data: Uint8ClampedArray;
		try {
			data = ctx.getImageData(0, 0, size, size).data;
		} catch {
			return null;
		}

		interface Bucket {
			r: number;
			g: number;
			b: number;
			n: number;
		}
		const buckets = new Map<number, Bucket>();
		for (let i = 0; i < data.length; i += 4) {
			const r = data[i];
			const g = data[i + 1];
			const b = data[i + 2];
			const a = data[i + 3];
			if (a < 128) continue;
			const lum = (0.2126 * r + 0.7152 * g + 0.0722 * b) / 255;
			if (lum > 0.94 || lum < 0.05) continue;
			const key = ((r >> 4) << 8) | ((g >> 4) << 4) | (b >> 4);
			const bkt = buckets.get(key);
			if (bkt) {
				bkt.r += r;
				bkt.g += g;
				bkt.b += b;
				bkt.n++;
			} else {
				buckets.set(key, { r, g, b, n: 1 });
			}
		}
		if (buckets.size === 0) return null;

		let best: { r: number; g: number; b: number; score: number } | null = null;
		for (const bkt of buckets.values()) {
			const r = bkt.r / bkt.n;
			const g = bkt.g / bkt.n;
			const b = bkt.b / bkt.n;
			const mx = Math.max(r, g, b) / 255;
			const mn = Math.min(r, g, b) / 255;
			const sat = mx === 0 ? 0 : (mx - mn) / mx;
			const score = Math.pow(sat + 0.05, 1.5) * Math.log2(bkt.n + 1);
			if (!best || score > best.score) best = { r, g, b, score };
		}
		if (!best) return null;
		return { r: Math.round(best.r), g: Math.round(best.g), b: Math.round(best.b) };
	});
}

function luminance(rgb: RGB): number {
	const toLin = (c: number) => {
		const s = c / 255;
		return s <= 0.04045 ? s / 12.92 : Math.pow((s + 0.055) / 1.055, 2.4);
	};
	return 0.2126 * toLin(rgb.r) + 0.7152 * toLin(rgb.g) + 0.0722 * toLin(rgb.b);
}

function pickForeground(rgb: RGB): string {
	const L = luminance(rgb);
	const contrastWhite = 1.05 / (L + 0.05);
	const contrastBlack = (L + 0.05) / 0.05;
	return contrastWhite >= contrastBlack ? '#ffffff' : '#0a0a0a';
}

class PaletteController {
	accent = $state<RGB | null>(null);
	#cache = new Map<string, RGB | null>();
	#requestId = 0;

	async applyFromUrl(url: string | null | undefined): Promise<void> {
		const id = ++this.#requestId;
		if (!url) {
			this.#reset();
			return;
		}
		let rgb: RGB | null;
		if (this.#cache.has(url)) {
			rgb = this.#cache.get(url) ?? null;
		} else {
			try {
				rgb = await extractAccent(url);
			} catch {
				rgb = null;
			}
			this.#cache.set(url, rgb);
		}
		if (id !== this.#requestId) return;
		if (!rgb) {
			this.#reset();
			return;
		}
		this.accent = rgb;
		const el = document.documentElement;
		const rgbStr = `rgb(${rgb.r} ${rgb.g} ${rgb.b})`;
		el.style.setProperty('--color-accent', rgbStr);
		el.style.setProperty('--color-accent-fg', pickForeground(rgb));
		el.style.setProperty(
			'--color-accent-muted',
			`color-mix(in oklch, ${rgbStr} 60%, var(--color-canvas))`
		);
		el.style.setProperty(
			'--color-accent-subtle',
			`color-mix(in oklch, ${rgbStr} 14%, var(--color-canvas))`
		);
	}

	#reset(): void {
		this.accent = null;
		const el = document.documentElement;
		for (const p of [
			'--color-accent',
			'--color-accent-fg',
			'--color-accent-muted',
			'--color-accent-subtle'
		]) {
			el.style.removeProperty(p);
		}
	}
}

export const palette = new PaletteController();
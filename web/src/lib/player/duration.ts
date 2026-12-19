// Client-side duration probe with cache. Uses a throwaway <audio> with
// preload="metadata" — the browser fetches just the header via range request.

const STORAGE_KEY = 'lyrebird.durations.v1';
const cache = new Map<string, number | null>();
const inflight = new Map<string, Promise<number | null>>();
let loaded = false;

function ensureLoaded(): void {
	if (loaded || typeof window === 'undefined') return;
	loaded = true;
	try {
		const raw = localStorage.getItem(STORAGE_KEY);
		if (!raw) return;
		const obj = JSON.parse(raw) as Record<string, unknown>;
		for (const [k, v] of Object.entries(obj)) {
			cache.set(k, typeof v === 'number' && Number.isFinite(v) ? v : null);
		}
	} catch {
		/* ignore */
	}
}

function persist(): void {
	if (typeof window === 'undefined') return;
	try {
		const obj: Record<string, number | null> = {};
		let i = 0;
		for (const [k, v] of cache) {
			if (i++ >= 2000) break;
			obj[k] = v;
		}
		localStorage.setItem(STORAGE_KEY, JSON.stringify(obj));
	} catch {
		/* ignore */
	}
}

export function getDuration(url: string): Promise<number | null> {
	ensureLoaded();
	if (cache.has(url)) return Promise.resolve(cache.get(url) ?? null);
	const existing = inflight.get(url);
	if (existing) return existing;

	const p = new Promise<number | null>((resolve) => {
		if (typeof Audio === 'undefined') {
			resolve(null);
			return;
		}
		const a = new Audio();
		a.preload = 'metadata';
		let done = false;
		const finish = (value: number | null) => {
			if (done) return;
			done = true;
			inflight.delete(url);
			cache.set(url, value);
			persist();
			try {
				a.removeAttribute('src');
				a.load();
			} catch {
				/* ignore */
			}
			resolve(value);
		};
		const timer = setTimeout(() => finish(null), 6000);
		a.addEventListener('loadedmetadata', () => {
			clearTimeout(timer);
			finish(Number.isFinite(a.duration) ? a.duration : null);
		});
		a.addEventListener('error', () => {
			clearTimeout(timer);
			finish(null);
		});
		a.src = url;
	});
	inflight.set(url, p);
	return p;
}

export const THEMES = [
	{ id: 'dusk', label: 'Dusk', description: 'Cool ivory · eucalyptus', swatches: ['#f3f2ec', '#242b28', '#2d6f66'] },
	{ id: 'nocturne', label: 'Nocturne', description: 'Midnight blue · pale gold', swatches: ['#0a0e17', '#e6e9f2', '#d4b46a'] },
	{ id: 'velvet', label: 'Velvet', description: 'Oxblood · brass', swatches: ['#140b0d', '#f2e7de', '#cda76c'] },
	{ id: 'studio', label: 'Studio', description: 'Graphite · VU green', swatches: ['#101214', '#e8e6e1', '#5fbf8a'] },
	{ id: 'daylight', label: 'Daylight', description: 'Warm paper · dusty blue', swatches: ['#f7f4ee', '#2b2620', '#3f6b8a'] }
] as const;

export type ThemeId = (typeof THEMES)[number]['id'];

const STORAGE_KEY = 'lyrebird-theme';
const DEFAULT_THEME: ThemeId = 'dusk';

function isThemeId(v: unknown): v is ThemeId {
	return typeof v === 'string' && THEMES.some((t) => t.id === v);
}

class ThemeController {
	current = $state<ThemeId>(DEFAULT_THEME);

	constructor() {
		if (typeof document !== 'undefined') {
			const fromDom = document.documentElement.dataset.theme;
			const id = isThemeId(fromDom) ? fromDom : DEFAULT_THEME;
			this.current = id;
			document.documentElement.dataset.theme = id;
		}
	}

	set(id: ThemeId) {
		if (!isThemeId(id)) return;
		this.current = id;
		if (typeof document !== 'undefined') {
			document.documentElement.dataset.theme = id;
		}
		try {
			localStorage.setItem(STORAGE_KEY, id);
		} catch {
			/* storage unavailable */
		}
	}

	next() {
		const i = THEMES.findIndex((t) => t.id === this.current);
		this.set(THEMES[(i + 1) % THEMES.length].id);
	}
}

export const theme = new ThemeController();

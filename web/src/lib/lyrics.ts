// SPDX-License-Identifier: AGPL-3.0-or-later
// LRC parser: raw LRC text -> sorted, timestamped lines.

export interface LyricLine {
	time: number; // seconds
	text: string;
}

const TIME_TAG = /\[(\d{1,3}):(\d{2})(?:[.:](\d{1,3}))?\]/g;
const WORD_TAG = /<\d{1,3}:\d{2}(?:[.:]\d{1,3})?>/g;

export function parseLrc(lrc: string): LyricLine[] {
	const out: LyricLine[] = [];
	for (const raw of lrc.split(/\r?\n/)) {
		const line = raw.trim();
		if (!line) continue;

		const times: number[] = [];
		let cursor = 0;
		TIME_TAG.lastIndex = 0;
		let m: RegExpExecArray | null;
		while ((m = TIME_TAG.exec(line)) !== null) {
			if (m.index !== cursor) break; // only leading tags count
			const min = parseInt(m[1], 10);
			const sec = parseInt(m[2], 10);
			const fracStr = (m[3] ?? '').padEnd(3, '0').slice(0, 3);
			const frac = fracStr ? parseInt(fracStr, 10) / 1000 : 0;
			times.push(min * 60 + sec + frac);
			cursor = TIME_TAG.lastIndex;
		}
		if (times.length === 0) continue; // metadata [ar:] etc. or unsynced

		const text = line
			.slice(cursor)
			.replace(WORD_TAG, '')
			.replace(/\s+/g, ' ')
			.trim();
		if (!text) continue;

		for (const t of times) out.push({ time: t, text });
	}
	out.sort((a, b) => a.time - b.time);
	return out;
}
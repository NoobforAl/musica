// Prepares the result of a deep check for the panel. It uses nothing from VS Code.

import type { DeepResult, PlaceInText, StyleName } from '../protocol.ts';
import type { DeepView } from './messages.ts';
import { split } from './problems.ts';

/** A result, with the text that was checked. The page knows places only by their number. */
export interface Deep {
	view: DeepView;
	places: PlaceInText[];
	text: string;
}

/** Where a line and a character are in a text, counted in characters from its start. */
export function offsetIn(text: string, at: { line: number; character: number }): number {
	let start = 0;
	for (let line = 0; line < at.line; line++) {
		const end = /\r\n|\r|\n/g;
		end.lastIndex = start;
		if (!end.exec(text)) {
			return text.length;
		}
		start = end.lastIndex;
	}
	return Math.min(start + at.character, text.length);
}

export function prepare(result: DeepResult, styles: StyleName[], text: string): Deep {
	const places: PlaceInText[] = [];
	const keep = (place: PlaceInText | undefined) => {
		if (!place) {
			return;
		}
		return places.push(place) - 1;
	};
	const pieces = result.pieces.map((p) => ({
		...p,
		tension: p.tension.map(({ place, ...t }) => ({ ...t, place: keep(place) })),
	}));
	const findings = result.findings.map((f) => ({
		...split(String(f.message)),
		code: String(f.code ?? ''),
		line: f.range.start.line + 1,
		place: keep({ uri: result.uri, range: f.range }),
		also: (f.relatedInformation ?? []).map((r) => ({ text: r.message, place: keep(r.location) })),
	}));
	return { view: { style: result.style, styles, old: false, pieces, findings }, places, text };
}

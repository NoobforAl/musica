// Puts every note of a piece at its place in time.

import type { Node, Origin, Piece, Rat } from './music.ts';

export interface PlacedNote {
	player: string;
	/** Start and length in whole notes. */
	at: number;
	length: number;
	/** Notes such as F#4, or a drum such as kick. */
	names: string[];
	drum: boolean;
	marks: string[];
	text: string;
	origin: Origin;
}

/** A small file can hold a huge number of notes in repeats, so the picture stops here. */
export const maxNotes = 20_000;

export function toNumber(rat: Rat): number {
	const [top, bottom = '1'] = rat.split('/');
	return Number(top) / Number(bottom);
}

/** Returns the notes in written order. `complete` is false if there were too many. */
export function placeNotes(piece: Piece): { notes: PlacedNote[]; complete: boolean } {
	const notes: PlacedNote[] = [];
	let steps = 0;
	let player = '';
	const full = () => notes.length >= maxNotes || steps >= maxNotes * 10;

	/** Places a node and returns where it ends. */
	function walk(node: Node, at: number, scale: number): number {
		steps++;
		if (full()) {
			return at;
		}
		switch (node.kind) {
			case 'note': {
				const length = toNumber(node.length) * scale;
				const { marks = [], text = '', origin } = node;
				const drum = Boolean(node.drum);
				let names = node.pitches ?? [];
				if (node.drum) {
					names = [node.drum];
				}
				notes.push({ player, at, length, names, drum, marks, text, origin });
				return at + length;
			}
			case 'rest':
				return at + toNumber(node.length) * scale;
			case 'sequence':
				return (node.items ?? []).reduce((time, item) => walk(item, time, scale), at);
			case 'parallel':
				return Math.max(at, ...node.voices.map((voice) => walk(voice, at, scale)));
			case 'tuplet':
				return walk(node.child, at, scale * toNumber(node.ratio));
			case 'repeat': {
				let end = at;
				for (let i = 0; i < node.count && !full(); i++) {
					end = walk(node.child, end, scale);
				}
				return end;
			}
			case 'instance':
				return walk(node.body, at, scale);
			default: // a loudness word, or a kind added to Musica later
				return at;
		}
	}

	for (const cell of piece.cells ?? []) {
		player = cell.player;
		for (const voice of cell.voices) {
			walk(voice, toNumber(cell.start), 1);
		}
	}
	return { notes, complete: !full() };
}

/** The height of a note in semitones, 60 for C4. */
export function height(pitch: string): number {
	const found = /^(?<letter>[A-G])(?<signs>#*|b*)(?<octave>-?\d+)$/.exec(pitch)?.groups;
	if (!found) {
		return 60;
	}
	const { letter = 'C', signs = '', octave = '4' } = found;
	const step = { C: 0, D: 2, E: 4, F: 5, G: 7, A: 9, B: 11 }[letter] ?? 0;
	const natural = 12 * (Number(octave) + 1) + step;
	if (signs.startsWith('b')) {
		return natural - signs.length;
	}
	return natural + signs.length;
}

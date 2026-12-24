// Draws compiled music as a picture: time goes right, higher notes are higher, and each
// player has a band. It uses nothing from VS Code, so tests and other tools can call it.
// Real sheet music will come from the server in phase 7 and take this picture's place.

import type { Music, Piece } from './music.ts';
import { height, type PlacedNote, placeNotes, toNumber } from './place.ts';

export interface DrawOptions {
	/** A white background and dark lines, for a file. Otherwise the colours of the page. */
	forFile?: boolean;
}

const wholeWidth = 260; // one whole note
const row = 10; // one semitone
const left = 110;
const right = 20;
const bandGap = 18;
const colours = [
	'#7fb0ff',
	'#ffb469',
	'#7ed6a0',
	'#ee9ad8',
	'#e6d25c',
	'#79d7e4',
	'#c3a6ff',
	'#ff9c94',
];

/** Makes text safe inside SVG. Names and words come from the music file. */
export function escapeText(text: string): string {
	const signs: Record<string, string> = { '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;' };
	return (
		text
			// biome-ignore lint/suspicious/noControlCharactersInRegex: SVG does not allow these characters.
			.replace(/[\u0000-\u0008\u000b\u000c\u000e-\u001f]/g, '')
			.replace(/[&<>"]/g, (c) => signs[c] ?? c)
	);
}

const round = (n: number) => Math.round(n * 100) / 100;

export function draw(music: Music, options: DrawOptions = {}): string {
	let y = 10;
	let width = 400;
	const parts: string[] = [];
	for (const piece of music.pieces ?? []) {
		const drawn = drawPiece(piece, y);
		parts.push(drawn.svg);
		y = drawn.bottom + 30;
		width = Math.max(width, drawn.width);
	}
	const size = `width="${round(width)}" height="${round(y)}" viewBox="0 0 ${round(width)} ${round(y)}"`;
	let paper = '';
	let ink = '';
	if (options.forFile) {
		paper = '<rect width="100%" height="100%" fill="#fff"/>';
		ink = ' color="#222"';
	}
	return (
		`<svg xmlns="http://www.w3.org/2000/svg" ${size}${ink} font-family="sans-serif" font-size="12" fill="currentColor">` +
		`${paper}${parts.join('')}</svg>`
	);
}

function drawPiece(piece: Piece, top: number): { svg: string; bottom: number; width: number } {
	const { notes, complete } = placeNotes(piece);
	const measures = piece.timeline.measures ?? [];
	const x = (time: number) => round(left + time * wholeWidth);
	const last = measures.at(-1);
	let end = 0;
	if (last) {
		end = toNumber(last.start) + toNumber(last.length);
	}
	const out = [
		`<text x="10" y="${top + 16}" font-size="16" font-weight="bold">${escapeText(piece.name)}</text>`,
	];
	if (!complete) {
		out.push(
			`<text x="${left}" y="${top + 32}">Only the first part is shown, because this piece is very long.</text>`
		);
	}
	for (const section of piece.timeline.sections ?? []) {
		const from = measures[section.from];
		if (from) {
			out.push(
				`<text x="${x(toNumber(from.start)) + 3}" y="${top + 46}" font-style="italic">${escapeText(section.name)}</text>`
			);
		}
	}

	const linesTop = top + 52;
	let y = linesTop + 18;
	(piece.players ?? []).forEach((player, i) => {
		const own = notes.filter((n) => n.player === player.id);
		if (own.length === 0) {
			return;
		}
		const band = drawBand(own, y, x, colours[i % colours.length] ?? '#7fb0ff');
		const middle = round(y + band.height / 2 + 4);
		out.push(
			`<rect x="${left}" y="${y}" width="${round(end * wholeWidth)}" height="${band.height}" opacity="0.06"/>`
		);
		out.push(
			`<text x="${left - 8}" y="${middle}" text-anchor="end">${escapeText(player.label || player.id || player.instrument)}</text>`
		);
		out.push(band.svg);
		y += band.height + bandGap;
	});

	const line = (at: number) =>
		`<path d="M${x(at)} ${linesTop}V${y - bandGap}" stroke="currentColor" stroke-opacity="0.35"/>`;
	for (const measure of measures) {
		const start = toNumber(measure.start);
		out.push(
			line(start),
			`<text x="${x(start) + 3}" y="${linesTop + 10}" font-size="10" opacity="0.7">${measure.number}</text>`
		);
	}
	out.push(line(end));
	return { svg: `<g>${out.join('')}</g>`, bottom: y, width: x(end) + right };
}

function drawBand(notes: PlacedNote[], top: number, x: (time: number) => number, colour: string) {
	// Drums have no height, so each kind gets its own row.
	const drums = [...new Set(notes.filter((n) => n.drum).flatMap((n) => n.names))];
	const pitches = notes.filter((n) => !n.drum).flatMap((n) => n.names.map(height));
	const highest = pitches.reduce((a, b) => Math.max(a, b), Number.NEGATIVE_INFINITY);
	const lowest = pitches.reduce((a, b) => Math.min(a, b), Number.POSITIVE_INFINITY);
	let pitchRows = 0;
	if (pitches.length > 0) {
		pitchRows = highest - lowest + 1;
	}
	const out: string[] = [];
	for (const note of notes) {
		const width = Math.max(2, round(note.length * wholeWidth - 1.5));
		const about = [note.names.join(' '), note.text && `"${note.text}"`, ...note.marks]
			.filter(Boolean)
			.join(', ');
		const place = `data-file="${escapeText(note.origin.file)}" data-line="${note.origin.line}"`;
		out.push(
			`<g class="note" ${place}><title>${escapeText(`${about} (line ${note.origin.line})`)}</title>`
		);
		for (const name of note.names) {
			let rowsDown = highest - height(name);
			if (note.drum) {
				rowsDown = pitchRows + drums.indexOf(name);
			}
			const at = top + 4 + row * rowsDown;
			out.push(
				`<rect x="${x(note.at)}" y="${at}" width="${width}" height="${row}" rx="2" fill="${colour}" stroke="#0006" stroke-width="0.5"/>`
			);
			if (width >= name.length * 5.5 + 4) {
				out.push(
					`<text x="${x(note.at) + 3}" y="${at + 8}" font-size="8.5" fill="#111">${escapeText(name)}</text>`
				);
			}
		}
		out.push('</g>');
	}
	return { svg: out.join(''), height: (pitchRows + drums.length) * row + 8 };
}

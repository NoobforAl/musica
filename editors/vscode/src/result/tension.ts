// Draws how the tension of a piece rises and falls, one point for each measure. It uses nothing
// from VS Code or the page, so tests can call it.

import { escapeText } from './draw.ts';
import type { DeepPiece } from './messages.ts';

const height = 176;
const [top, right, bottom, left] = [24, 14, 44, 40];
const letter = 6.5; // about how wide a letter is
const steps = [1, 2, 4, 8, 16, 20, 40, 100, 200, 400, 1000, 2000, 4000, 10000];

export interface Curve {
	svg: string;
	/** The place of each measure in the picture. */
	points: { x: number; y: number }[];
}

const round = (n: number) => Math.round(n * 10) / 10;

/** The curve for a panel of this width. */
export function drawTension({ tension, sections }: DeepPiece, width: number): Curve {
	const wide = Math.max(width, 200);
	const one = (wide - left - right) / tension.length;
	const y = (value: number) => round(top + (1 - value) * (height - top - bottom));
	const points = tension.map((t, i) => ({ x: round(left + (i + 0.5) * one), y: y(t.total) }));
	const parts: string[] = [];
	for (const [value, name] of [
		[1, 'high'],
		[0.5, ''],
		[0, 'low'],
	] as const) {
		parts.push(`<path class="grid" d="M${left} ${y(value)}H${round(wide - right)}"/>`);
		parts.push(`<text x="${left - 8}" y="${y(value) + 4}" text-anchor="end">${name}</text>`);
	}
	const step = steps.find((s) => s * one >= 34) ?? tension.length;
	let free = 0;
	for (const [i, { measure }] of tension.entries()) {
		const { x } = points[i] as { x: number };
		if ((i === 0 || measure % step === 0) && x >= free) {
			parts.push(
				`<text x="${x}" y="${height - bottom + 16}" text-anchor="middle">${measure}</text>`
			);
			free = x + 28;
		}
	}
	for (const s of sections) {
		const from = tension.findIndex((t) => t.measure === s.from);
		const to = tension.findLastIndex((t) => t.measure === s.to);
		if (from < 0 || to < from) {
			continue;
		}
		const x = round(left + from * one);
		if (from > 0) {
			parts.push(`<path class="border" d="M${x} ${top}V${height - 4}"/>`);
		}
		if ((to - from + 1) * one > s.name.length * letter + 8) {
			parts.push(`<text x="${x + 5}" y="${height - 8}">${escapeText(s.name)}</text>`);
		}
	}
	const line = points.map((p) => `${p.x} ${p.y}`).join('L');
	const base = y(0);
	parts.push(
		`<path class="area" d="M${points[0]?.x} ${base}L${line}L${points.at(-1)?.x} ${base}Z"/>`,
		`<path class="line" d="M${line}"/>`
	);
	const highest = tension.reduce((best, t, i) => {
		if (t.total > (tension[best]?.total ?? 0)) {
			return i;
		}
		return best;
	}, 0);
	const peak = points[highest];
	if (peak) {
		const text = `highest in measure ${tension[highest]?.measure}`;
		const half = (text.length * letter) / 2;
		const x = round(Math.min(Math.max(peak.x, left + half), wide - right - half));
		parts.push(
			`<circle class="dot" cx="${peak.x}" cy="${peak.y}" r="4"/>`,
			`<text class="peak" x="${x}" y="${peak.y - 10}" text-anchor="middle">${text}</text>`
		);
	}
	const svg = `<svg viewBox="0 0 ${wide} ${height}" width="${wide}" height="${height}">${parts.join('')}</svg>`;
	return { svg, points };
}

/** The measure that is nearest to a place, as its number in the list. */
export function nearest(points: { x: number }[], x: number): number {
	let best = 0;
	for (const [i, p] of points.entries()) {
		if (Math.abs(p.x - x) < Math.abs((points[best]?.x ?? 0) - x)) {
			best = i;
		}
	}
	return best;
}

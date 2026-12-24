// Finds the printed notes that belong to a mistake. It uses nothing from VS Code.

import { bytesBefore } from './bytes.ts';
import type { Mark, Problem } from './messages.ts';

/** The first line of a message says what is wrong, the others how to correct it. */
export function split(message: string): { text: string; help: string } {
	const [text = '', ...help] = message.split('\n');
	return { text, help: help.join('\n').trim() };
}

/** Moves places from one version of a text to another. Everything between the first and the
 * last change counts as changed: a place in there becomes all of it. */
export function mover(
	before: string,
	after: string
): (from: number, to: number) => [number, number] {
	const shorter = Math.min(before.length, after.length);
	let start = 0;
	while (start < shorter && before[start] === after[start]) {
		start++;
	}
	let same = 0;
	while (
		same < shorter - start &&
		before[before.length - 1 - same] === after[after.length - 1 - same]
	) {
		same++;
	}
	const endBefore = before.length - same;
	const endAfter = after.length - same;
	return (from, to) => {
		let first = from;
		if (from >= endBefore) {
			first = from - endBefore + endAfter;
		} else if (from > start) {
			first = start;
		}
		let last = to;
		if (to > start) {
			last = Math.max(to, endBefore) - endBefore + endAfter;
		}
		return [first, Math.max(first, last)];
	};
}

/** The places of the notes in a page, from ids such as m120-125-3-1. */
export function notesOf(pages: string[]): { from: number; to: number }[] {
	const found = new Map<string, { from: number; to: number }>();
	for (const page of pages) {
		for (const [, from, to] of page.matchAll(/ id="m(?<from>\d+)-(?<to>\d+)-\d+-\d+"/g)) {
			found.set(`${from}-${to}`, { from: Number(from), to: Number(to) });
		}
	}
	return [...found.values()];
}

/** Chooses the notes to mark: those in the place of the mistake, or else on its lines. */
export function marks(
	notes: { from: number; to: number }[],
	drawn: string,
	now: string,
	problems: Problem[]
): Mark[] {
	const move = mover(now, drawn);
	const out = new Map<string, Mark>();
	const bytes = (from: number, to: number) => [bytesBefore(drawn, from), bytesBefore(drawn, to)];
	for (const { severity, text, from, to } of problems) {
		const [start, end] = move(from, to);
		const [first = 0, last = 0] = bytes(start, end);
		let here = notes.filter((n) => n.from < Math.max(last, first + 1) && n.to > first);
		if (here.length === 0) {
			let lineEnd = drawn.indexOf('\n', Math.max(start, end - 1));
			if (lineEnd < 0) {
				lineEnd = drawn.length;
			}
			const [low = 0, high = 0] = bytes(drawn.lastIndexOf('\n', start - 1) + 1, lineEnd);
			here = notes.filter((n) => n.from >= low && n.to <= high);
		}
		for (const n of here) {
			const key = `${n.from}-${n.to}`;
			const known = out.get(key);
			if (!known) {
				out.set(key, { ...n, severity, text });
			} else if (!known.text.split('\n').includes(text)) {
				known.text += `\n${text}`;
				if (severity === 'error') {
					known.severity = severity;
				}
			}
		}
	}
	return [...out.values()];
}

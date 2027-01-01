// What to write at the end of the lines that have mistakes. Without VS Code in it, for tests.

import { split } from './result/problems.ts';

export interface Found {
	line: number;
	error: boolean;
	message: string;
	/** Such as E301. */
	code?: string;
}

const longest = 160;

/** Too many beats, and too few. */
const aboutBeats = ['E301', 'E302'];

/** Leaves out what the counter of beats says in the line that someone is writing. */
export function withoutBeats(found: Found[], line: number | undefined): Found[] {
	return found.filter((f) => f.line !== line || !aboutBeats.includes(f.code ?? ''));
}

/** One text for each line: its worst message, and how many more there are. */
export function texts(found: Found[]): Found[] {
	const lines = new Map<number, Found[]>();
	for (const f of found) {
		lines.set(f.line, [...(lines.get(f.line) ?? []), f]);
	}
	return [...lines.values()].map((all) => {
		const worst = all.find((f) => f.error) ?? (all[0] as Found);
		let message = split(worst.message).text.replace(/\s+/g, ' ');
		if (message.length > longest) {
			message = `${message.slice(0, longest)}…`;
		}
		if (all.length > 1) {
			message += ` (and ${all.length - 1} more)`;
		}
		return { ...worst, message };
	});
}

/** Such as: 1 mistake, 2 warnings. Empty if all is well. */
export function count(found: Found[]): string {
	const mistakes = found.filter((f) => f.error).length;
	const many = (n: number, word: string) => {
		if (n === 0) {
			return [];
		}
		if (n === 1) {
			return [`1 ${word}`];
		}
		return [`${n} ${word}s`];
	};
	return [...many(mistakes, 'mistake'), ...many(found.length - mistakes, 'warning')].join(', ');
}

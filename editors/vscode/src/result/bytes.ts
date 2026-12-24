// The program counts places in bytes of UTF-8. VS Code counts in UTF-16.

/** The bytes before a place in a text. */
export function bytesBefore(text: string, offset: number): number {
	return Buffer.byteLength(text.slice(0, offset), 'utf8');
}

/** Turns two places in bytes into places in the text. */
export function placeOf(text: string, from: number, to: number): [number, number] {
	const bytes = Buffer.from(text, 'utf8');
	const start = bytes.toString('utf8', 0, from).length;
	return [start, start + bytes.toString('utf8', from, to).length];
}

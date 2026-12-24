// Messages between the extension and the page in the result panel.

export type ToPage =
	| { type: 'picture'; svg: string; note: string }
	/** Mistakes. The last good picture stays, but faded. */
	| { type: 'problem'; text: string }
	/** The cursor moved to this line of this file. */
	| { type: 'cursor'; file: string; line: number };

export type FromPage = { type: 'ready' } | { type: 'open'; file: string; line: number };

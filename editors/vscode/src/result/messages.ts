// Messages between the extension and the page in the result panel.

export type ToPage =
	| { type: 'picture'; svg: string; note: string }
	/** Sheet music, in place of the picture. */
	| { type: 'score'; pages: string[]; hand: boolean; note: string }
	/** Mistakes. The last good picture stays, but faded. */
	| { type: 'problem'; text: string }
	/** The cursor moved to this line of this file. */
	| { type: 'cursor'; file: string; line: number; from: number; to: number }
	/** The notes that sound now: where their text begins, and the measure. */
	| { type: 'sounding'; places: number[]; measure: number };

/** What the panel shows: a page written by hand, a printed one, or blocks for the notes over
 * time. */
export type View = 'hand' | 'score' | 'blocks';

export type FromPage =
	| { type: 'ready' }
	| { type: 'view'; view: View }
	| { type: 'open'; file: string; line: number }
	/** A click on a printed note. The place is counted in bytes. */
	| { type: 'note'; from: number; to: number };

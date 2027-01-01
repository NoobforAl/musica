// Messages between the extension and the page in the result panel.

import type { JudgedPiece, NoteInfo, PlayerName, StyleName, Tension } from '../protocol.ts';
import type { Part } from './part.ts';

export type Severity = 'error' | 'warning';

/** A mistake or a warning, for the list in the panel. */
export interface Problem {
	severity: Severity;
	/** Counted from 1. */
	line: number;
	text: string;
	/** How to correct it. */
	help: string;
	/** Its place in the text as it is now. */
	from: number;
	to: number;
}

/** Notes to mark. The place is that of the note's text when the page was drawn, in bytes. */
export interface Mark {
	from: number;
	to: number;
	severity: Severity;
	text: string;
}

/** A piece in the result of a deep check. Places are numbers that the extension knows. */
export type DeepPiece = JudgedPiece<Tension & { place?: number }>;

export interface DeepFinding {
	code: string;
	/** Counted from 1. */
	line: number;
	text: string;
	/** Where it is in the music, and what was measured. */
	help: string;
	place?: number;
	also: { text: string; place?: number }[];
}

export interface DeepView {
	style: string;
	styles: StyleName[];
	/** The music has changed since. */
	old: boolean;
	pieces: DeepPiece[];
	findings: DeepFinding[];
}

/** A note that the user clicked on the paper, and what can be done with it. */
export interface ChosenNote {
	from: number;
	measure: number;
	note: NoteInfo;
}

export type ToPage =
	| { type: 'picture'; svg: string; note: string }
	/** Sheet music, in place of the picture. */
	| {
			type: 'score';
			pages: string[];
			hand: boolean;
			note: string;
			players: PlayerName[];
			/** Who is shown alone; empty for all. */
			player: string;
			parts: Part[];
	  }
	/** The music cannot be shown. The last good picture stays, but as an old one. */
	| { type: 'problem'; text: string; again: boolean }
	/** What is wrong in the text, and the notes that belong to it. */
	| { type: 'problems'; list: Problem[]; marks: Mark[] }
	/** The cursor moved to this line of this file. */
	| { type: 'cursor'; file: string; line: number; from: number; to: number }
	/** The notes that sound now: where their text begins, the measure, and how far
	 * into it the music is, from 0 to 1. */
	| { type: 'sounding'; places: number[]; measure: number; in: number }
	/** What is heard now, or nothing. */
	| { type: 'playing'; now?: { measure: number; seconds: number; length: number } }
	| ({ type: 'volume' } & Volume)
	| { type: 'layout'; layout: Layout }
	| { type: 'view'; view: View }
	/** The result of a deep check, or none. A new one comes into view. */
	| { type: 'deep'; deep?: DeepView; fresh: boolean }
	/** The note that the bar belongs to, or none, and why the last change was not possible. The place is in bytes of the drawn text. */
	| { type: 'chosen'; chosen?: ChosenNote; why?: string }
	/** New music is being drawn. */
	| { type: 'busy'; busy: boolean }
	/** Paints a picture as a PNG file of this size. */
	| { type: 'paint'; id: number; svg: string; width: number; height: number };

/** What the panel shows: a page written by hand, a printed one, or blocks for the notes over
 * time. */
export type View = 'hand' | 'score' | 'blocks';

/** How loud the music is heard. It changes nothing in the music or in saved files. */
export interface Volume {
	/** From 0 to 100. */
	percent: number;
	muted: boolean;
}

/** What is on the screen: only the text, only the music, or both side by side. */
export type Layout = 'code' | 'both' | 'paper';

export type FromPage =
	| { type: 'ready' }
	| { type: 'view'; view: View }
	/** Shows one player alone, or all of them. */
	| { type: 'player'; player: string }
	| { type: 'layout'; layout: Layout }
	| { type: 'export' }
	| { type: 'play' }
	| { type: 'stop' }
	/** Goes to another time in the music that is heard. */
	| { type: 'seek'; seconds: number }
	| ({ type: 'volume' } & Volume)
	/** Runs the deep check again, in this style. */
	| { type: 'check'; style: string }
	| { type: 'closeDeep' }
	/** A click on a place in the result of the deep check. */
	| { type: 'deepPlace'; place: number }
	/** Try again to show the music. */
	| { type: 'again' }
	| { type: 'open'; file: string; line: number }
	/** A click on a problem. The place is in the text as it is now. */
	| { type: 'place'; from: number; to: number }
	/** A click on a printed note. The place is counted in bytes. */
	| { type: 'note'; from: number; to: number; measure: number }
	/** A button of the bar beside the chosen note. */
	| { type: 'change'; action: string }
	| { type: 'unchoose' }
	| { type: 'painted'; id: number; png?: ArrayBuffer; problem?: string };

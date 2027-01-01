// What the page and its two helpers say to each other.

/** The folder that Musica sees. */
export const root = '/music';

export type Kind = 'words' | 'piece' | 'sounding' | 'midi' | 'musicxml';

export type ToMusica =
	/** All texts of the user, as they are saved. */
	| { type: 'files'; files: Record<string, string> }
	/** A message in the Language Server Protocol. */
	| { type: 'tell'; message: object }
	| { type: 'ask'; id: number; kind: Kind; text: string };

export type FromMusica =
	| { type: 'loading'; part: number }
	| { type: 'ready' }
	| { type: 'heard'; message: Heard }
	| { type: 'answer'; id: number; result?: unknown; problem?: string }
	| { type: 'log'; text: string }
	| { type: 'broken'; problem: string };

/** A message of the language server. */
export interface Heard {
	id?: number | string;
	method?: string;
	params?: unknown;
	result?: unknown;
	error?: { code: number; message: string };
}

export interface ToPaper {
	id: number;
	sheets: string[];
	/** In tenths of a millimetre. */
	width: number;
}

export type FromPaper =
	| { type: 'ready' }
	| { type: 'drawn'; id: number; pages: string[]; problem?: string }
	| { type: 'broken'; problem: string };

// From internal/web

export interface Track {
	instrument: string;
	program: number;
	drums?: boolean;
	gain: number;
	pan: number;
}

export interface Note {
	at: number;
	length: number;
	track: number;
	key: number;
	loud: number;
}

export interface Piece {
	mistakes: boolean;
	problem?: string;
	title: string;
	seconds: number;
	pieces: string[];
	main: boolean;
	chosen: string;
	sheets: string[];
	tracks: Track[];
	notes: Note[];
}

export interface Sounding {
	at: number;
	until: number;
	from: number;
	to: number;
	paper?: string[];
}

export interface Word {
	from: number;
	to: number;
	class: string;
}

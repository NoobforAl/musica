// What this extension and `muse lsp` say to each other beyond the standard protocol.
// Keep it the same as "What the server adds" in docs/spec/editor.md.

import type { Location, Position } from 'vscode-languageclient';
import type { Music } from './result/music.ts';
import type { Part } from './result/part.ts';

/** Asks for the compiled music of an open file, including changes that are not saved. */
export const musicRequest = 'muse/music';
/** Draws an open file as sheet music. */
export const scoreRequest = 'muse/score';
/** Plays an open file. The answer comes when the music starts. */
export const playRequest = 'muse/play';
export const stopRequest = 'muse/stop';
/** How loud the music is heard, from 0 to 1. Files stay as they are. */
export const volumeNote = 'muse/volume';
/** Downloads the recordings that a file uses. */
export const getSoundsRequest = 'muse/getSounds';
/** Lists the recorded instruments, to choose from. */
export const instrumentsRequest = 'muse/instruments';
/** Downloads whole instruments. */
export const getInstrumentsRequest = 'muse/getInstruments';
/** Repairs the recordings that are there, and brings new ones. */
export const updateInstrumentsRequest = 'muse/updateInstruments';
/** The server says where the music is. */
export const playbackNote = 'muse/playback';
/** Whether everything is there to save sound. */
export const soundReadyRequest = 'muse/soundReady';
/** Saves a piece as a sound file. */
export const saveSoundRequest = 'muse/saveSound';
export const downloadNote = 'muse/download';

export interface MusicResult {
	/** The same JSON as `muse ir`, or null if there are mistakes. */
	music: Music | null;
}

export interface ScoreResult {
	/** SVG pictures. The id of a note is m, then the first and last byte of its text (UTF-8),
	 * its measure and a number of its own: m120-125-3-17. */
	pages: string[];
	/** What sheet music shows in another way. */
	notes: string[];
	/** The version of the text that was drawn. */
	version: number;
	/** Everyone who can be shown alone. */
	players?: PlayerName[];
	/** Who is shown alone, or nothing for all players. */
	player?: string;
	/** How this player plays each piece of the file. */
	parts?: Part[];
}

export interface PlayerName {
	id: string;
	/** Guitar, or a name from the composer such as Violin II. */
	name: string;
}

/** Sheet music on paper, to print or to save. */
export interface PrintResult {
	/** All pages in one file for a browser. */
	page: string;
	/** Each page as an SVG picture with its size on paper. */
	pages?: string[];
}

export interface SoundReady {
	/** Why there is no engine that makes sound, or nothing if there is one. */
	engine?: string;
	/** The pieces to choose from. If the file has main, it is empty. */
	pieces: string[];
	/** Recordings that are not on this computer. */
	missing?: Missing;
}

export interface SoundWish {
	/** An address, file:///... Its ending chooses the format. */
	file: string;
	/** Empty for main. */
	piece: string;
	/** As loud as music on streaming services. */
	streaming: boolean;
	/** Also one file for each player. */
	players: boolean;
	/** Files of players may replace others. */
	replace: boolean;
}

export interface SavedSound {
	seconds: number;
	/** Such as -14.0 LUFS. An older muse does not say it. */
	loudness?: string;
	/** The loudest moments were turned down much. */
	tooLoud: boolean;
	/** How many files for single players there are. */
	players?: number;
	warnings: string[];
	/** Nothing was saved, because these files of players exist already. */
	exist?: string[];
}

export interface Missing {
	instruments: string;
	/** Such as 61 MB. */
	size: string;
}

export interface PlayParams {
	textDocument: { uri: string };
	position: Position;
	fromCursor: boolean;
}

export interface PlayResult {
	title: string;
	/** In seconds. */
	length: number;
	/** The version of the text that is played. */
	version: number;
	warnings: string[];
	/** Recordings that are not on this computer. */
	missing?: Missing;
}

export interface Playback {
	uri: string;
	state: 'playing' | 'stopped';
	title?: string;
	measure?: number;
	/** How far into the measure, from 0 to 1. */
	in?: number;
	seconds: number;
	length?: number;
	/** The places of the notes that sound now. */
	notes?: Location[];
	/** Why the music stopped, if it was not the end. */
	problem?: string;
}

export interface Recorded {
	name: string;
	/** The version with many more recordings. */
	large: boolean;
	ready: boolean;
	/** What must still be downloaded. */
	size?: string;
	/** The library that it comes from. */
	from: string;
}

export interface RecordedList {
	instruments: Recorded[];
	/** The size of what is on this computer. */
	present: string;
}

export interface Download {
	instrument: string;
	percent: number;
}

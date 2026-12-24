// What this extension and `muse lsp` say to each other beyond the standard protocol.
// Keep it the same as "What the server adds" in docs/spec/editor.md.

import type { Location, Position } from 'vscode-languageclient';
import type { Music } from './result/music.ts';

/** Asks for the compiled music of an open file, including changes that are not saved. */
export const musicRequest = 'muse/music';
/** Plays an open file. The answer comes when the music starts. */
export const playRequest = 'muse/play';
export const stopRequest = 'muse/stop';
/** Downloads the recordings that a file uses. */
export const getSoundsRequest = 'muse/getSounds';
/** The server says where the music is. */
export const playbackNote = 'muse/playback';
export const downloadNote = 'muse/download';

export interface MusicResult {
	/** The same JSON as `muse ir`, or null if there are mistakes. */
	music: Music | null;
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
	missing?: { instruments: string; size: string };
}

export interface Playback {
	uri: string;
	state: 'playing' | 'stopped';
	title?: string;
	measure?: number;
	seconds: number;
	length?: number;
	/** The places of the notes that sound now. */
	notes?: Location[];
	/** Why the music stopped, if it was not the end. */
	problem?: string;
}

export interface Download {
	instrument: string;
	percent: number;
}

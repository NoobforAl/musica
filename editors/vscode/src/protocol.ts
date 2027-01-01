// What this extension and `musica lsp` say to each other beyond the standard protocol.
// Keep it the same as "What the server adds" in docs/spec/editor.md.

import type { Diagnostic, Location, Position, Range, TextEdit } from 'vscode-languageclient';
import type { Music } from './result/music.ts';
import type { Part } from './result/part.ts';

/** Asks for the compiled music of an open file, including changes that are not saved. */
export const musicRequest = 'musica/music';
/** Draws an open file as sheet music. */
export const scoreRequest = 'musica/score';
/** The styles that music can be compared with. */
export const stylesRequest = 'musica/styles';
/** Judges how the pieces of an open file are built. */
export const deepRequest = 'musica/deep';
/** Plays an open file. The answer comes when the music starts. */
export const playRequest = 'musica/play';
/** How full the line with the cursor is, or null if it has no notes. */
export const beatsRequest = 'musica/beats';
/** Gives the text of a new measure, as a snippet. */
export const nextMeasureRequest = 'musica/nextMeasure';
/** What the notes at a place are, and what can be done with them. */
export const noteRequest = 'musica/note';
/** Works out the text for higher, longer, louder notes and so on. */
export const changeRequest = 'musica/change';
/** Makes a new piece from sheet music, MIDI or a recording. */
export const importRequest = 'musica/import';
export const stopRequest = 'musica/stop';
/** How loud the music is heard, from 0 to 1. Files stay as they are. */
export const volumeNote = 'musica/volume';
/** Goes to another time in the music that is heard. */
export const seekNote = 'musica/seek';
/** Downloads the recordings that a file uses. */
export const getSoundsRequest = 'musica/getSounds';
/** Lists the recorded instruments, to choose from. */
export const instrumentsRequest = 'musica/instruments';
/** Downloads whole instruments. */
export const getInstrumentsRequest = 'musica/getInstruments';
/** Repairs the recordings that are there, and brings new ones. */
export const updateInstrumentsRequest = 'musica/updateInstruments';
/** Deletes the recordings of some instruments. */
export const removeInstrumentsRequest = 'musica/removeInstruments';
/** Deletes what older versions and stopped downloads left. */
export const removeUnusedRequest = 'musica/removeUnused';
/** Lists the models, which judge sound. */
export const modelsRequest = 'musica/models';
export const getModelRequest = 'musica/getModel';
export const removeModelRequest = 'musica/removeModel';
/** Lists the packages in the folder of an open file. */
export const packagesRequest = 'musica/packages';
/** Gets a package from GitHub, from another address or from this computer. */
export const addPackageRequest = 'musica/addPackage';
/** Gets every package that muse.toml asks for. */
export const fetchPackagesRequest = 'musica/fetchPackages';
export const removePackageRequest = 'musica/removePackage';
/** Gives the change that writes the use line of a package into an open file. */
export const usePackageRequest = 'musica/usePackage';
/** What the form for a piece and its project shows. */
export const settingsRequest = 'musica/settings';
/** Gives the change for one field of that form. */
export const setRequest = 'musica/set';
/** The server says where the music is. */
export const playbackNote = 'musica/playback';
/** Whether everything is there to save sound. */
export const soundReadyRequest = 'musica/soundReady';
/** Saves a piece as a sound file. */
export const saveSoundRequest = 'musica/saveSound';
export const downloadNote = 'musica/download';

export interface MusicResult {
	/** The same JSON as `musica ir`, or null if there are mistakes. */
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

export interface StyleName {
	name: string;
	/** What music in this style is like. */
	about: string;
}

export interface StylesResult {
	styles: StyleName[];
	/** The one from muse.toml, or general. */
	usual: string;
}

export type PlaceInText = Location;

/** One of the six subjects, such as harmony. */
export interface Rating {
	subject: string;
	/** From 0 to 100: how usual it is for the style. null if there is not enough music. */
	value: number | null;
	/** What it is based on, or what is missing. */
	about: string;
}

/** One measure of the tension curve. Every number goes from 0 to 1. */
export interface Tension {
	measure: number;
	total: number;
	dissonance: number;
	/** How far the notes are from the key. */
	key: number;
	height: number;
	/** How many notes start in a second. */
	density: number;
	loudness: number;
	/** How quickly the chords change. */
	chords: number;
	/** What the end of a phrase takes away. */
	rest: number;
	/** The first byte of the first note, if it is in this file. */
	note?: number;
}

export interface Section {
	name: string;
	from: number;
	to: number;
	/** Or suggested by Musica. */
	written: boolean;
}

export interface JudgedPiece<T> {
	piece: string;
	ratings: Rating[];
	tension: T[];
	sections: Section[];
	/** What was not looked at. */
	limits: string[];
}

export interface DeepResult {
	/** The file that was checked. The extension adds it. */
	uri: string;
	version: number;
	style: string;
	pieces: JudgedPiece<Tension & { place?: PlaceInText }>[];
	findings: Diagnostic[];
	/** Every file that the music comes from. */
	files: string[];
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
	/** Such as -14.0 LUFS. An older musica does not say it. */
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
	/** Only this composition. */
	piece?: string;
	/** Or only this pattern. */
	pattern?: string;
	/** Where to begin. */
	seconds?: number;
}

/** Besides these, each mark of a note is an action: it goes on or off. */
export type NoteAction =
	| 'up'
	| 'down'
	| 'octaveUp'
	| 'octaveDown'
	| 'halfUp'
	| 'halfDown'
	| 'longer'
	| 'shorter'
	| 'louder'
	| 'softer'
	| 'rest';

export interface NoteInfo {
	/** As it is written, or how many notes. */
	title: string;
	/** What else changes with it. */
	hint: string;
	/** Why it cannot become higher or lower, or empty. */
	pitch: string;
	/** Such as mf. Empty for a rest. */
	loud: string;
	marks: { mark: string; on: boolean }[];
	/** It can become a rest. */
	rest: boolean;
	range: Range;
}

export interface Changed {
	edits: TextEdit[];
	/** Where the same notes are in the new text, in bytes. */
	from: number;
	to: number;
	range: Range;
}

export interface Beats {
	/** Such as 3 of 4 beats. */
	text: string;
	full: boolean;
}

export interface NextMeasure {
	position: Position;
	text: string;
}

export interface ImportWish {
	/** An address, file:///... */
	file: string;
	/** For recordings, if the user knows them. Empty otherwise. */
	tempo: string;
	meter: string;
}

export interface Imported {
	/** The address of the new piece. */
	file: string;
	/** What the user should know about it. */
	notes: string[];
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
	/** Some of it is on this computer. */
	begun: boolean;
	/** What must still be downloaded. */
	size?: string;
	/** The size of all of it. */
	whole: string;
	/** Other instruments with the same recordings. */
	together: string[];
	/** The library that it comes from. */
	from: string;
	author: string;
	licence: string;
	page: string;
	/** What Musica does differently. */
	changes?: string;
}

export interface RecordedList {
	instruments: Recorded[];
	/** The size of what is on this computer. */
	present: string;
	/** The size of what nothing needs any more. */
	unused?: string;
	folder: string;
}

export interface Model {
	name: string;
	/** What it is for. */
	use: string;
	title: string;
	author: string;
	licence: string;
	page: string;
	changes: string;
	state: 'missing' | 'begun' | 'damaged' | 'ready';
	whole: string;
	/** What must still be downloaded. */
	size: string;
}

/** Who made a package. */
export interface Credits {
	about: string;
	authors: string[];
	licence: string;
	page: string;
	recordings: { in: string; author: string; licence: string; page: string }[];
}

export interface Package {
	/** owner/name */
	name: string;
	version: string;
	/** changed: someone changed its files on this computer. */
	state: 'ready' | 'missing' | 'changed';
	/** Another version that muse.toml asks for, or empty. */
	asks: string;
	/** The address of its zip file, or empty if it came from this computer. */
	from: string;
	/** github.com/owner/name, or empty. */
	project: string;
	/** What stands after use. */
	use: string[];
	/** Only if it is here. */
	credits?: Credits;
}

export interface AddedPackage {
	name: string;
	version: string;
	credits: Credits;
	/** How many files were left out. */
	left: number;
	size: string;
	use: string[];
	/** The version that it replaces. */
	before?: string;
	/** It is exactly what was here before. */
	same?: boolean;
	/** It comes from another place than before. */
	moved?: boolean;
}

export interface Download {
	instrument: string;
	percent: number;
}

/** The settings of one composition, as they are written. */
export interface PieceSettings {
	name: string;
	tempo: string;
	meter: string;
	key: string;
	/** If one instrument plays everything. */
	instrument: string;
}

export interface PlayerSettings {
	/** The ensemble that has this player, or empty. */
	of: string;
	name: string;
	instrument: string;
	label: string;
	volume: number | null;
	/** The name of a number that stands there in place of a volume. */
	volumeOf: string;
	/** From -100, left, to 100, right. */
	pan: number | null;
}

/** What the muse.toml of a piece says. */
export interface ProjectSettings {
	/** Its address, also if it is not there yet. */
	file: string;
	exists: boolean;
	/** A mistake in it, or empty. */
	problem: string;
	name: string;
	version: string;
	authors: string[];
	license: string;
	profile: string;
	piano: number;
	frets: number;
	breath: number;
	rules: string[];
	style: string;
	severity: { code: string; title: string; level: string }[];
}

export interface Settings {
	pieces: PieceSettings[];
	players: PlayerSettings[];
	/** main has a tempo of its own. */
	mainTempo: boolean;
	/** It is null if the piece was never saved. */
	project: ProjectSettings | null;
	choices: {
		instruments: string[];
		profiles: { name: string; piano: number; frets: number; breath: number }[];
		usualProfile: string;
		rules: string[];
		styles: { name: string; about: string }[];
	};
}

/** One change of the form. */
export interface SettingWish {
	of: 'piece' | 'player' | 'newPlayer' | 'project';
	/** The ensemble of a player. */
	group?: string;
	/** Of the composition or the player. */
	name?: string;
	field?: string;
	value: string | string[] | number | null;
}

export interface SettingEdit {
	file: string;
	/** The file is not there yet. */
	create: boolean;
	edits: TextEdit[];
}

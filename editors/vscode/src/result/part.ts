// How one player plays a part, step by step. The program finds it out; it follows
// internal/hands/hands.go, where each field is explained.

export type Picture =
	'strings' | 'keys' | 'valves' | 'slide' | 'holes' | 'bars' | 'drums' | 'range';

export interface Part {
	player: string;
	instrument: string;
	picture: Picture;
	/** The sounding range, such as E2. */
	low?: string;
	high?: string;
	/** The open strings, in the order they are strung. */
	open?: string[];
	/** 0 or missing for a violin. */
	frets?: number;
	/** Woodwinds: flute, oboe, clarinet, bassoon, sax or recorder. */
	chart?: string;
	valves?: number;
	/** Woodwinds: every key and hole, from the mouth down. */
	parts?: string[];
	drums?: string[];
	steps: Step[];
	/** What is not certain here. */
	notes?: string[];
}

export interface Step {
	/** In whole notes from the start of the written music. */
	at: number;
	length: number;
	measure: number;
	/** How far into the measure, from 0 to 1. */
	in: number;
	touches: Touch[];
}

export interface Touch {
	/** F#4, or the drum. */
	name: string;
	/** The MIDI key; 0 for a drum. */
	key: number;
	/** The place of the note in the text, in bytes. */
	from: number;
	to: number;
	marks?: string[];
	/** As players count: 1 is the last in open. */
	string?: number;
	/** Semitones above the open string. */
	fret: number;
	/** Strings: 1 index to 4 little finger, 5 thumb. Keys: 1 thumb to 5 little finger. */
	finger?: number;
	hand?: 'left' | 'right';
	/** Valves: 1 to 4 or thumb. Woodwinds: names from parts, with "half " before a half open one. */
	press?: string[];
	/** Trombone: the position, 1 to 7. */
	slide?: number;
	/** False if Musica found no way to play it. */
	known: boolean;
}

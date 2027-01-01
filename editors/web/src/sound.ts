// Simple sounds, made by the browser. They are for hearing whether the notes are right. The audio
// engine of Musica and its recorded instruments are not here.

import type { Note, Piece, Track } from './messages.ts';

interface Voice {
	/** How loud each overtone is, from the lowest. */
	overtones: number[];
	/** Seconds until the sound is there, and until it is gone after the key goes up. */
	attack: number;
	release: number;
	/** Seconds until a plucked or struck sound is almost gone. 0 holds it. */
	fades: number;
	/** How loud it is beside the others. */
	gain: number;
	/** How many times a second it trembles. */
	tremble?: number;
}

const voices = {
	piano: {
		overtones: [1, 0.45, 0.22, 0.12, 0.06, 0.03],
		attack: 0.004,
		release: 0.18,
		fades: 2.6,
		gain: 1,
	},
	bell: {
		overtones: [1, 0, 0.3, 0.18, 0, 0.06],
		attack: 0.002,
		release: 0.5,
		fades: 1.8,
		gain: 0.8,
	},
	organ: {
		overtones: [1, 0.6, 0.3, 0.25, 0, 0.12, 0, 0.1],
		attack: 0.03,
		release: 0.08,
		fades: 0,
		gain: 0.5,
	},
	plucked: {
		overtones: [1, 0.5, 0.33, 0.16, 0.1, 0.05],
		attack: 0.003,
		release: 0.12,
		fades: 1.5,
		gain: 1,
	},
	bass: { overtones: [1, 0.55, 0.2, 0.08], attack: 0.006, release: 0.12, fades: 2.4, gain: 1.2 },
	strings: {
		overtones: [1, 0.5, 0.35, 0.22, 0.14, 0.09, 0.05],
		attack: 0.07,
		release: 0.16,
		fades: 0,
		gain: 0.55,
		tremble: 5.2,
	},
	voice: {
		overtones: [1, 0.42, 0.2, 0.05, 0.04],
		attack: 0.08,
		release: 0.16,
		fades: 0,
		gain: 0.65,
		tremble: 5.4,
	},
	brass: {
		overtones: [1, 0.7, 0.5, 0.32, 0.2, 0.1],
		attack: 0.04,
		release: 0.1,
		fades: 0,
		gain: 0.45,
	},
	reed: {
		overtones: [1, 0.1, 0.55, 0.08, 0.28, 0.05, 0.1],
		attack: 0.035,
		release: 0.09,
		fades: 0,
		gain: 0.5,
	},
	flute: {
		overtones: [1, 0.18, 0.06, 0.02],
		attack: 0.05,
		release: 0.1,
		fades: 0,
		gain: 0.75,
		tremble: 4.8,
	},
} satisfies Record<string, Voice>;

/** The voice for an instrument, by its number in General MIDI, which puts them in groups of 8. */
export function voiceOf(program: number): keyof typeof voices {
	const groups: (keyof typeof voices)[] = [
		'piano',
		'bell',
		'organ',
		'plucked',
		'bass',
		'strings',
		'strings',
		'brass',
		'reed',
		'flute',
		'organ',
		'strings',
		'organ',
		'plucked',
		'bell',
		'flute',
	];
	if (program === 45 || program === 46) {
		return 'plucked'; // plucked strings and the harp stand between the violins
	}
	if (program === 47) {
		return 'bell'; // timpani
	}
	if (program >= 52 && program <= 54) {
		return 'voice';
	}
	return groups[Math.floor(program / 8)] ?? 'piano';
}

/** How far ahead notes are given to the browser. In a hidden tab, clocks go only once a second. */
const ahead = 1.5;

export class Player {
	readonly #context = new AudioContext();
	readonly #players: AudioNode;
	readonly #loud: GainNode;
	readonly #waves = new Map<Voice, PeriodicWave>();
	readonly #noise: AudioBuffer;
	#piece: Piece | undefined;
	#all: GainNode | undefined;
	#places: AudioNode[] = [];
	#next = 0;
	#began = 0;
	#clock = 0;

	onEnd: () => void = () => undefined;

	constructor() {
		const context = this.#context;
		this.#loud = context.createGain();
		// Many players together must not become too loud.
		const limit = new DynamicsCompressorNode(context, { threshold: -12, ratio: 16, attack: 0.002 });
		// It also brings soft music up, so the result is made smaller again.
		const trim = new GainNode(context, { gain: 0.5 });
		this.#players = limit;
		limit.connect(trim).connect(this.#loud).connect(context.destination);
		this.#noise = context.createBuffer(1, context.sampleRate / 2, context.sampleRate);
		const samples = this.#noise.getChannelData(0);
		for (let i = 0; i < samples.length; i++) {
			samples[i] = Math.random() * 2 - 1;
		}
	}

	get playing(): boolean {
		return this.#all !== undefined;
	}

	/** Where the music is, in seconds. */
	get now(): number {
		const heard = this.#context.currentTime - this.#context.outputLatency;
		return Math.max(0, heard - this.#began);
	}

	/** From 0 to 1. */
	set volume(volume: number) {
		this.#loud.gain.setTargetAtTime(volume, this.#context.currentTime, 0.02);
	}

	async play(piece: Piece, from: number): Promise<void> {
		this.stop();
		const context = this.#context;
		const all = context.createGain();
		// As many players as there are, the whole stays about as loud.
		all.gain.value = 1.6 / Math.sqrt(Math.max(piece.tracks.length, 1));
		all.connect(this.#players);
		this.#all = all;
		this.#piece = piece;
		this.#places = piece.tracks.map((track) => {
			const pan = new StereoPannerNode(context, { pan: Math.max(-1, Math.min(1, track.pan)) });
			const gain = new GainNode(context, { gain: Math.min(track.gain, 4) });
			gain.connect(pan).connect(all);
			return gain;
		});
		await context.resume();
		if (this.#all !== all) {
			return; // stopped, or begun again, before the speakers were ready
		}
		this.#began = context.currentTime + 0.08 - from;
		this.#next = piece.notes.findIndex((note) => note.at + note.length > from + 0.02);
		if (this.#next < 0) {
			this.#next = piece.notes.length;
		}
		this.#give();
		this.#clock = setInterval(() => this.#give(), 200) as unknown as number;
	}

	stop(): void {
		clearInterval(this.#clock);
		const all = this.#all;
		this.#all = undefined;
		if (all) {
			all.gain.setTargetAtTime(0, this.#context.currentTime, 0.015);
			setTimeout(() => all.disconnect(), 150);
		}
	}

	#give(): void {
		const piece = this.#piece;
		if (!piece) {
			return;
		}
		const now = this.#context.currentTime;
		for (; this.#next < piece.notes.length; this.#next++) {
			const note = piece.notes[this.#next];
			if (!note || this.#began + note.at > now + ahead) {
				break;
			}
			const track = piece.tracks[note.track];
			const place = this.#places[note.track];
			// A note from before the place where the music begins is heard only in part.
			const start = Math.max(this.#began + note.at, now);
			const end = this.#began + note.at + note.length;
			if (track && place && end > start) {
				this.#sound(note, track, place, start, end);
			}
		}
		if (now > this.#began + piece.seconds) {
			this.stop();
			this.onEnd();
		}
	}

	#sound(note: Note, track: Track, place: AudioNode, start: number, end: number): void {
		if (track.drums) {
			this.#strike(note, place, start);
			return;
		}
		const voice: Voice = voices[voiceOf(track.program)];
		const context = this.#context;
		const sound = new OscillatorNode(context, {
			frequency: 440 * 2 ** ((note.key - 69) / 12),
			periodicWave: this.#wave(voice),
		});
		const shape = new GainNode(context, { gain: 0 });
		const top = note.loud ** 1.6 * voice.gain;
		shape.gain.setValueAtTime(0, start);
		shape.gain.linearRampToValueAtTime(top, start + voice.attack);
		if (voice.fades > 0) {
			// High strings are short, so their sound goes sooner.
			const fades = voice.fades * 2 ** ((60 - note.key) / 24);
			shape.gain.setTargetAtTime(0, start + voice.attack, fades / 3);
		}
		const release = Math.max(end, start + voice.attack);
		shape.gain.setTargetAtTime(0, release, voice.release / 3);
		const last = release + voice.release * 2;
		if (voice.tremble && end - start > 0.4) {
			const tremble = new OscillatorNode(context, { frequency: voice.tremble });
			const depth = new GainNode(context, { gain: 0 });
			depth.gain.setValueAtTime(0, start + 0.2);
			depth.gain.linearRampToValueAtTime(7, start + 0.7);
			tremble.connect(depth).connect(sound.detune);
			tremble.start(start);
			tremble.stop(last);
		}
		sound.connect(shape).connect(place);
		sound.start(start);
		sound.stop(last);
	}

	#wave(voice: Voice): PeriodicWave {
		let wave = this.#waves.get(voice);
		if (!wave) {
			const imag = Float32Array.from([0, ...voice.overtones]);
			wave = this.#context.createPeriodicWave(new Float32Array(imag.length), imag);
			this.#waves.set(voice, wave);
		}
		return wave;
	}

	/** A drum: a low skin, a snare or a cymbal. */
	#strike(note: Note, place: AudioNode, start: number): void {
		const context = this.#context;
		const shape = new GainNode(context, { gain: note.loud ** 1.6 });
		shape.connect(place);
		const { low, high, seconds } = drumOf(note.key);
		shape.gain.setTargetAtTime(0, start + 0.004, seconds / 4);
		if (low > 0) {
			const skin = new OscillatorNode(context, { frequency: low * 2 });
			skin.frequency.setTargetAtTime(low, start, 0.02);
			skin.connect(shape);
			skin.start(start);
			skin.stop(start + seconds * 1.5);
		}
		if (high > 0) {
			const hiss = new AudioBufferSourceNode(context, { buffer: this.#noise, loop: true });
			const filter = new BiquadFilterNode(context, { type: 'highpass', frequency: high });
			const soft = new GainNode(context, { gain: 0.45 });
			hiss.connect(filter).connect(soft).connect(shape);
			hiss.start(start);
			hiss.stop(start + seconds * 1.5);
		}
	}
}

/** How a drum sounds, by its key in General MIDI: its tone and where its hiss begins, in hertz. */
export function drumOf(key: number): { low: number; high: number; seconds: number } {
	if (key === 35 || key === 36) {
		return { low: 52, high: 0, seconds: 0.35 };
	}
	if (key >= 37 && key <= 40) {
		return { low: 180, high: 1800, seconds: 0.2 };
	}
	if (key === 42 || key === 44) {
		return { low: 0, high: 8000, seconds: 0.07 };
	}
	if ([41, 43, 45, 47, 48, 50].includes(key)) {
		return { low: 80 + (key - 41) * 12, high: 0, seconds: 0.4 };
	}
	if (key === 46 || (key >= 49 && key <= 59)) {
		return { low: 0, high: 6000, seconds: 0.9 };
	}
	return { low: 320, high: 3000, seconds: 0.12 };
}

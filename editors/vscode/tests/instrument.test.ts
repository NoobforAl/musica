import assert from 'node:assert/strict';
import { test } from 'node:test';
import { describe, drawInstrument, stepAt, stepFromElsewhere } from '../src/result/instrument.ts';
import type { Part, Picture, Step, Touch } from '../src/result/part.ts';
import { height } from '../src/result/place.ts';

const touch = (name: string, more: Partial<Touch> = {}): Touch => {
	let key = 0;
	if (/\d$/.test(name) && /^[A-G]/.test(name)) {
		key = height(name);
	}
	return { name, key, from: 1, to: 3, fret: 0, known: true, ...more };
};
const step = (measure: number, ...touches: Touch[]): Step => ({
	at: measure - 1,
	length: 1,
	measure,
	in: 0,
	touches,
});
const part = (
	instrument: string,
	picture: Picture,
	more: Partial<Part>,
	...steps: Step[]
): Part => ({
	player: 'x',
	instrument,
	picture,
	...more,
	steps,
});
const count = (svg: string, kind: string) => svg.split(kind).length - 1;

const open = ['E2', 'A2', 'D3', 'G3', 'B3', 'E4'];
const guitar = (...touches: Touch[]) =>
	part('Guitar', 'strings', { open, frets: 19 }, step(3, ...touches));

test('a sentence for each kind of instrument', () => {
	const say = (p: Part) => describe(p, 0);
	assert.equal(
		say(guitar(touch('D4', { string: 2, fret: 3, finger: 3 }))),
		'Measure 3: D4 on string 2, fret 3, finger 3'
	);
	assert.equal(say(guitar(touch('E4', { string: 1 }))), 'Measure 3: E4 on string 1, open');
	const trumpet = (press?: string[]) =>
		part('Trumpet', 'valves', { valves: 3 }, step(1, touch('F#4', { press })));
	assert.equal(say(trumpet(['2'])), 'Measure 1: F#4, valve 2');
	assert.equal(say(trumpet(['1', '2'])), 'Measure 1: F#4, valves 1 and 2');
	assert.equal(say(trumpet()), 'Measure 1: F#4, no valves');
	const piano = part('Piano', 'keys', {}, step(2, touch('C4', { hand: 'right', finger: 1 })));
	assert.equal(say(piano), 'Measure 2: C4 with finger 1 of the right hand');
	const flute = part('Flute', 'holes', {}, step(1, touch('G4', { press: ['half 1', '2', 'Eb'] })));
	assert.equal(say(flute), 'Measure 1: G4, holes half 1 and 2, key Eb');
	const trombone = part(
		'Trombone',
		'slide',
		{},
		step(1, touch('C3', { slide: 1, press: ['thumb'] }))
	);
	assert.equal(say(trombone), 'Measure 1: C3, slide in position 1, with the trigger');
	assert.equal(
		say(guitar(touch('C1', { known: false }))),
		'Measure 3: C1, no way found to play it'
	);
	assert.equal(describe(piano, -1), 'Piano: nothing is played yet');
});

test('a chord on a guitar', () => {
	const svg = drawInstrument(
		guitar(touch('C4', { string: 2, fret: 1, finger: 1 }), touch('E4', { string: 1 })),
		0
	);
	assert.equal(count(svg, 'class="badge now"'), 1);
	assert.equal(count(svg, 'class="ring now"'), 1);
	assert.equal(count(svg, 'class="unused"'), 4);
	assert.equal(count(svg, 'class="wire"'), 19);
});

test('the high string is on top', () => {
	const y = (string: number) => {
		const svg = drawInstrument(guitar(touch('A4', { string, fret: 5, finger: 1 })), 0);
		return Number(/badge now"><circle cx="[\d.]+" cy="(?<y>[\d.]+)"/.exec(svg)?.groups?.y);
	};
	assert.ok(y(1) < y(6));
});

test('at rest only the next notes are shown', () => {
	const svg = drawInstrument(guitar(touch('C4', { string: 2, fret: 1, finger: 1 })), -1);
	assert.equal(count(svg, 'badge now'), 0);
	assert.equal(count(svg, 'badge next'), 1);
});

test('a note that cannot be played has a question mark', () => {
	for (const p of [
		guitar(touch('F4', { string: 1, fret: 1, known: false })),
		guitar(touch('C1', { known: false })),
		part('Piano', 'keys', {}, step(1, touch('C4', { known: false }))),
		part('Trumpet', 'valves', {}, step(1, touch('C9', { known: false }))),
		part('Flute', 'holes', {}, step(1, touch('C1', { known: false }))),
	]) {
		const svg = drawInstrument(p, 0);
		assert.match(svg, /lost/);
		assert.match(svg, />\?/);
	}
});

test('a keyboard has at least three octaves', () => {
	const piano = part('Piano', 'keys', { low: 'A0', high: 'C8' }, step(1, touch('E4')));
	assert.ok(count(drawInstrument(piano, 0), 'class="key ') >= 36);
	const low = part('Piano', 'keys', { low: 'A0', high: 'C8' }, step(1, touch('A0')));
	assert.equal(count(drawInstrument(low, 0), 'key natural now'), 1);
});

test('every picture has the same size at every step, and good numbers', () => {
	const press = ['thumb', 'half 1', '2', 'G#'];
	const hand = { hand: 'left', finger: 2 } as const;
	const steps = [
		step(1, touch('A2', { press, slide: 3, string: 4, fret: 7, finger: 3 })),
		step(2, touch('C#4', { known: false }), touch('F5', hand)),
		step(3, touch('kick'), touch('strange "<drum>"')),
	];
	const kinds: [string, Picture][] = [
		['Guitar', 'strings'],
		['Violin', 'strings'],
		['Piano', 'keys'],
		['Horn', 'valves'],
		['Trombone', 'slide'],
		['Flute', 'holes'],
		['Marimba', 'bars'],
		['Harp', 'bars'],
		['Timpani', 'bars'],
		['Organ', 'bars'],
		['DrumKit', 'drums'],
		['Soprano', 'range'],
	];
	for (const [instrument, picture] of kinds) {
		for (const own of [steps, []]) {
			const p = part(instrument, picture, { open, drums: ['kick', 'snare'] }, ...own);
			const sizes = new Set<string | undefined>();
			for (let i = -1; i <= own.length; i++) {
				const svg = drawInstrument(p, i);
				sizes.add(/viewBox="[^"]*"/.exec(svg)?.[0]);
				assert.doesNotMatch(svg, /NaN|undefined|Infinity|style=|<drum>/, instrument);
			}
			assert.equal(sizes.size, 1, instrument);
		}
	}
});

test('finds the step that sounds', () => {
	const at = (from: number) => touch('C4', { from, to: from + 2 });
	const p = part(
		'Piano',
		'keys',
		{},
		step(1, at(5)),
		{ ...step(1, at(9)), in: 0.25 },
		{ ...step(1, at(5)), in: 0.5 },
		step(2, at(5))
	);
	assert.equal(stepAt(p, [5], 1), 0);
	assert.equal(stepAt(p, [5], 1, 0.4), 0);
	assert.equal(stepAt(p, [5], 1, 0.495), 2); // a player can be a little early
	assert.equal(stepAt(p, [5], 1, 0.9), 2);
	assert.equal(stepAt(p, [5], 2), 3);
	assert.equal(stepAt(p, [9, 70], 1), 1);
	assert.equal(stepAt(p, [70], 1), -1);
	assert.equal(stepAt(p, [], 1), -1);
	const foreign = part('Piano', 'keys', {}, step(1, touch('C4', { from: 0, to: 0 })));
	assert.equal(stepAt(foreign, [0], 1), -1);
	assert.equal(stepFromElsewhere(foreign, 1, 0.5), 0);
	assert.equal(stepFromElsewhere(foreign, 2, 0.5), -1);
	assert.equal(stepFromElsewhere(p, 1, 0.5), -1);
});

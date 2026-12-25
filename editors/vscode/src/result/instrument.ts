// Draws one instrument and where the hands go at one moment. It uses nothing from VS Code or
// the page. All colours are in media/instrument.css.

import { escapeText } from './draw.ts';
import type { Part, Step, Touch } from './part.ts';
import { height } from './place.ts';

/** What is pressed in one picture: now, or in the next step. */
type When = 'now' | 'next';

interface Drawing {
	width: number;
	height: number;
	/** What is drawn, from the back to the front. */
	shapes: string[];
}

interface Look {
	part: Part;
	now: Touch[];
	next: Touch[];
	/** Every touch of the part, so that a picture keeps its size from step to step. */
	all: Touch[];
}

const wide = 560;
const letters = ['C', 'D', 'E', 'F', 'G', 'A', 'B'];
const naturals = new Set([0, 2, 4, 5, 7, 9, 11]);

/** One picture for the step at index; -1 is the instrument at rest. */
export function drawInstrument(part: Part, index: number): string {
	const look: Look = {
		part,
		now: part.steps[index]?.touches ?? [],
		next: part.steps[index + 1]?.touches ?? [],
		all: part.steps.flatMap((s) => s.touches),
	};
	const drawing = drawingOf(look);
	const size = `viewBox="0 0 ${round(drawing.width)} ${round(drawing.height)}"`;
	return (
		`<svg xmlns="http://www.w3.org/2000/svg" class="instrument-picture ${kindOf(part)}" ${size} role="img" ` +
		`aria-label="${escapeText(describe(part, index))}" text-anchor="middle" fill="currentColor">` +
		`${drawing.shapes.join('')}</svg>`
	);
}

/** Players are not exact, so a note can begin a little before its time: this part of a measure. */
const early = 0.012;

/** The step in this measure with a note from one of these places, or -1. A pattern has its
 * places more than once: then the last one that has begun when the music is so far into the
 * measure, from 0 to 1. */
export function stepAt(part: Part, places: number[], measure: number, now = 0): number {
	const fits = (s: Step) =>
		s.measure === measure && s.touches.some((t) => places.includes(t.from) && t.to > t.from);
	const begun = part.steps.findLastIndex((s) => fits(s) && s.in <= now + early);
	if (begun >= 0) {
		return begun;
	}
	return part.steps.findIndex(fits);
}

/** The step that sounds now, for music from another file, which has no place in this text. */
export function stepFromElsewhere(part: Part, measure: number, now: number): number {
	return part.steps.findLastIndex(
		(s) => s.measure === measure && s.in <= now + early && s.touches.every((t) => t.to <= t.from)
	);
}

function drawingOf(look: Look): Drawing {
	switch (kindOf(look.part)) {
		case 'strings':
			return drawStrings(look);
		case 'keys':
			return drawKeys(look);
		case 'valves':
			return drawValves(look);
		case 'slide':
			return drawSlide(look);
		case 'holes':
			return drawHoles(look);
		case 'bars':
			return drawBars(look);
		case 'harp':
			return drawHarp(look);
		case 'timpani':
			return drawTimpani(look);
		case 'drums':
			return drawDrums(look);
		default:
			return drawRange(look);
	}
}

/** The kind of picture. Some instruments with a place for each note look special. */
function kindOf(part: Part): string {
	const special: Record<string, string> = {
		Harp: 'harp',
		Timpani: 'timpani',
		Organ: 'keys',
		Accordion: 'keys',
	};
	if (part.picture === 'bars') {
		return special[part.instrument] ?? 'bars';
	}
	return part.picture;
}

// ---- Words ----

const drumNames: Record<string, string> = {
	tom1: 'high tom',
	tom2: 'middle tom',
	tom3: 'floor tom',
	hihat: 'hi-hat',
	openhat: 'open hi-hat',
	bassdrum: 'bass drum',
	sleighbells: 'sleigh bells',
	bongohigh: 'high bongo',
	bongolow: 'low bongo',
	agogohigh: 'high agogo',
	agogolow: 'low agogo',
	cajonslap: 'cajon slap',
	darbukarim: 'darbuka rim',
	framedrum: 'frame drum',
};

const drumName = (name: string) => drumNames[name] ?? name;

/** One sentence about the step, for a caption and for screen readers. */
export function describe(part: Part, index: number): string {
	const step = part.steps[index];
	if (!step) {
		return `${part.instrument.replace(/(?<=[a-z])(?=[A-Z])/g, ' ')}: nothing is played yet`;
	}
	return `Measure ${step.measure}: ${step.touches.map((t) => describeTouch(part, t)).join('; ')}`;
}

function describeTouch(part: Part, t: Touch): string {
	if (!t.known) {
		return `${t.name}, no way found to play it`;
	}
	switch (kindOf(part)) {
		case 'strings':
			return describeString(part, t);
		case 'keys':
			return t.name + withHand(t);
		case 'valves':
			return `${t.name}, ${describeValves(t.press ?? [])}`;
		case 'slide':
			return describeSlide(t);
		case 'holes':
			return `${t.name}, ${describeHoles(t.press ?? [])}`;
		case 'drums':
			return drumName(t.name) + withHand(t);
		default:
			return t.name + withHand(t);
	}
}

function describeString(part: Part, t: Touch): string {
	if (!t.string) {
		return t.name;
	}
	const out = [`${t.name} on string ${t.string}`];
	if (t.fret === 0) {
		out.push('open');
	} else if (part.frets) {
		out.push(`fret ${neckFret(part, t)}`);
	}
	if (t.fret > 0 && t.finger === 5) {
		out.push('thumb');
	} else if (t.fret > 0 && t.finger) {
		out.push(`finger ${t.finger}`);
	}
	return out.join(', ');
}

function withHand(t: Touch): string {
	if (t.finger && t.hand) {
		return ` with finger ${t.finger} of the ${t.hand} hand`;
	}
	if (t.finger) {
		return ` with finger ${t.finger}`;
	}
	if (t.hand) {
		return ` with the ${t.hand} hand`;
	}
	return '';
}

function describeValves(press: string[]): string {
	const numbers = press.filter((p) => p !== 'thumb');
	const out: string[] = [];
	if (numbers.length === 1) {
		out.push(`valve ${numbers[0]}`);
	} else if (numbers.length > 1) {
		out.push(`valves ${list(numbers)}`);
	}
	if (press.includes('thumb')) {
		out.push('thumb valve');
	}
	if (out.length === 0) {
		return 'no valves';
	}
	return list(out);
}

function describeSlide(t: Touch): string {
	const out = [t.name];
	if (t.slide) {
		out.push(`slide in position ${t.slide}`);
	}
	if (t.press?.includes('thumb')) {
		out.push('with the trigger');
	}
	return out.join(', ');
}

function describeHoles(press: string[]): string {
	const holes = press.filter((p) => isHole(whole(p)));
	const keys = press.filter((p) => !isHole(whole(p))).map(short);
	const out: string[] = [];
	if (holes.length === 1) {
		out.push(`hole ${holes[0]}`);
	} else if (holes.length > 1) {
		out.push(`holes ${list(holes)}`);
	}
	if (keys.length === 1) {
		out.push(`key ${keys[0]}`);
	} else if (keys.length > 1) {
		out.push(`keys ${list(keys)}`);
	}
	if (out.length === 0) {
		return 'all holes open';
	}
	return out.join(', ');
}

/** "1, 2 and 3" */
function list(words: string[]): string {
	const last = words.at(-1) ?? '';
	if (words.length < 2) {
		return last;
	}
	return `${words.slice(0, -1).join(', ')} and ${last}`;
}

// ---- Small shapes ----

const round = (n: number) => Math.round(n * 100) / 100;

/** The first value if the test is true, otherwise the second. */
function either<T>(test: boolean, yes: T, no: T): T {
	if (test) {
		return yes;
	}
	return no;
}

const names = (...all: (string | false | undefined)[]) => all.filter(Boolean).join(' ');

const text = (x: number, y: number, words: string, kind: string, more = '') =>
	`<text x="${round(x)}" y="${round(y)}" class="${kind}" ${more}>${escapeText(words)}</text>`;

const circle = (x: number, y: number, r: number, kind: string) =>
	`<circle cx="${round(x)}" cy="${round(y)}" r="${round(r)}" class="${kind}"/>`;

const oval = (x: number, y: number, rx: number, ry: number, kind: string) =>
	`<ellipse cx="${round(x)}" cy="${round(y)}" rx="${round(rx)}" ry="${round(ry)}" class="${kind}"/>`;

const box = (x: number, y: number, w: number, h: number, r: number, kind: string) =>
	`<rect x="${round(x)}" y="${round(y)}" width="${round(w)}" height="${round(h)}" rx="${r}" class="${kind}"/>`;

const line = (d: string, kind: string, more = '') => `<path d="${d}" class="${kind}" ${more}/>`;

/** Text in the middle of a shape. */
const middle = (x: number, y: number, words: string, kind: string) =>
	text(x, y, words, kind, 'dominant-baseline="central"');

/** Such as F# for F#4. */
const letterOf = (name: string) => name.replace(/-?\d+$/, '');

/** A round place for a finger. */
function badge(x: number, y: number, r: number, words: string, kind: string): string {
	const small = words.length > 1 && 'long';
	return `<g class="${names('badge', kind, small)}">${circle(x, y, r, 'round')}${middle(x, y + 0.5, words, 'inside')}</g>`;
}

const pillWidth = (words: string) => words.length * 7.4 + 16;

function pill(x: number, y: number, words: string, kind: string): string {
	const w = pillWidth(words);
	return `<g class="${names('pill', kind)}">${box(x - w / 2, y - 10, w, 20, 10, 'round')}${middle(x, y + 0.5, words, 'inside')}</g>`;
}

/** Notes that have no place in the picture, in a row. */
function lostNotes(touches: Touch[], y: number): string[] {
	let x = wide - 4;
	return touches.map((t) => {
		const words = `? ${t.name}`;
		const w = pillWidth(words);
		x -= w + 6;
		return pill(x + w / 2 + 6, y, words, 'lost');
	});
}

/** The name of the note in big letters, with the next one below. */
function bigName(look: Look, x: number, y: number, next = ''): string[] {
	const out: string[] = [];
	const [now] = look.now;
	if (now) {
		out.push(text(x, y, now.name, names('big', !now.known && 'lost')));
		if (!now.known) {
			out.push(middle(x, y + 24, '? no way found', 'quiet'));
		}
	}
	const [then] = look.next;
	if (then) {
		out.push(text(x, y + 52, `next ${then.name}${next}`, 'quiet'));
	}
	return out;
}

/** Moves badges that would cover each other up, by turns. */
function stagger<T extends { x: number }>(items: T[], room: number): (T & { up: number })[] {
	let last = Number.NEGATIVE_INFINITY;
	let up = 0;
	return [...items]
		.sort((a, b) => a.x - b.x)
		.map((item) => {
			up = either(item.x - last < room, (up + 1) % 2, 0);
			last = item.x;
			return { ...item, up };
		});
}

// ---- Strings ----

const dots = [3, 5, 7, 9, 12, 15, 17, 19, 21];

/** The fifth string of a banjo begins at the fifth fret. */
const shortString = (part: Part, string: number) => part.instrument === 'Banjo' && string === 5;

function neckFret(part: Part, t: Touch): number {
	if (shortString(part, t.string ?? 0) && t.fret > 0) {
		return t.fret + 5;
	}
	return t.fret;
}

function drawStrings(look: Look): Drawing {
	const { part, now, next, all } = look;
	const open = part.open ?? [];
	const fretted = Boolean(part.frets);
	const highest = all.reduce((a, t) => Math.max(a, neckFret(part, t)), 0);
	const frets = Math.max(part.frets || 14, either(fretted, highest, highest + 1));
	const placed = (t: Touch) => Boolean(t.string && t.string <= open.length);

	const top = either(
		all.every(placed),
		16,
		44 // room for the notes without a place
	);
	const gap = either(open.length > 4, 25, 30);
	const nut = 54;
	const end = wide - 6;
	const bottom = top + gap * open.length;
	const yOf = (string: number) => top + gap * (string - 0.5);

	// Real frets get close too fast to be read on a small screen, so these narrow more slowly.
	const ratio = 2 ** (-1 / 26);
	const wire = (n: number) => nut + ((end - nut) * (1 - ratio ** n)) / (1 - ratio ** (frets + 0.4));
	const place = (n: number) => either(fretted, (wire(n - 1) + wire(n)) / 2, wire(n));

	const shapes = [box(nut, top, end - nut, bottom - top, 4, 'wood')];
	const centre = (top + bottom) / 2;
	if (fretted) {
		for (const n of dots.filter((d) => d <= frets)) {
			if (n === 12) {
				shapes.push(
					circle(place(n), centre - gap, 4, 'mark'),
					circle(place(n), centre + gap, 4, 'mark')
				);
			} else {
				shapes.push(circle(place(n), centre, 4, 'mark'));
			}
			shapes.push(text(place(n), bottom + 18, String(n), 'quiet'));
		}
	} else if (frets > 12) {
		shapes.push(text(wire(12), bottom + 18, 'octave', 'quiet'));
	}
	for (let n = 1; n <= frets; n++) {
		const kind = names(either(fretted, 'wire', 'guide'), !fretted && n === 12 && 'strong');
		shapes.push(line(`M${round(wire(n))} ${top}V${bottom}`, kind));
	}
	shapes.push(box(nut - 5, top, 5, bottom - top, 2, 'nut'));

	const pressed = now.filter(placed);
	for (let string = 1; string <= open.length; string++) {
		const y = yOf(string);
		const own = pressed.find((t) => t.string === string);
		let from = nut;
		let thick = 1 + 0.45 * (string - 1);
		if (shortString(part, string)) {
			from = wire(5);
			thick = 1;
			shapes.push(circle(from, y, 3.5, 'peg'));
		}
		shapes.push(line(`M${round(from)} ${y}H${end}`, 'string', `stroke-width="${round(thick)}"`));
		if (own?.known) {
			if (own.fret > 0) {
				from = place(neckFret(part, own));
			}
			shapes.push(
				line(`M${round(from)} ${y}H${end}`, 'string sounding', `stroke-width="${round(thick + 1)}"`)
			);
		}
		shapes.push(
			middle(16, y, open[open.length - string] ?? '', names('open-name', own && 'strong'))
		);
		if (!own && fretted && now.length > 1) {
			shapes.push(line(`M35 ${y - 4}l8 8m0 -8l-8 8`, 'unused'));
		}
	}

	const finger = (t: Touch, when: When) => {
		const y = yOf(t.string ?? 1);
		const kind = names(when, !t.known && 'lost');
		if (t.fret === 0) {
			const ring = circle(39, y, 6, names('ring', kind));
			return ring + either(t.known, '', middle(39, y + 0.5, '?', 'tiny'));
		}
		let words = String(t.finger || letterOf(t.name));
		if (t.finger === 5) {
			words = 'T';
		}
		return badge(place(neckFret(part, t)), y, 11, either(t.known, words, '?'), kind);
	};
	const same = (a: Touch, b: Touch) => a.string === b.string && a.fret === b.fret;
	const coming = next.filter((t) => placed(t) && !pressed.some((p) => same(p, t)));
	shapes.push(...coming.map((t) => finger(t, 'next')), ...pressed.map((t) => finger(t, 'now')));
	shapes.push(
		...lostNotes(
			now.filter((t) => !placed(t)),
			18
		)
	);
	return { width: wide, height: bottom + 26, shapes };
}

// ---- Keyboards and bars ----

interface Place {
	x: number;
	width: number;
	sharp: boolean;
}

const isNatural = (key: number) => naturals.has(((key % 12) + 12) % 12);

/** The places of the keys from one natural key to another, side by side. */
function layKeys(from: number, to: number, width: number, thin: number): Map<number, Place> {
	const all = Array.from({ length: to - from + 1 }, (_, i) => from + i);
	const white = width / all.filter(isNatural).length;
	const out = new Map<number, Place>();
	let x = 0;
	for (const key of all) {
		if (isNatural(key)) {
			out.set(key, { x, width: white, sharp: false });
			x += white;
		} else {
			out.set(key, { x: x - (white * thin) / 2, width: white * thin, sharp: true });
		}
	}
	return out;
}

const octaveOf = (key: number) => Math.floor(key / 12) - 1;

/** Whole octaves, at least three, around what the part plays. */
function keyRange(look: Look): [number, number] {
	const used = look.all.map((t) => t.key);
	let low = 60;
	let high = 72;
	if (used.length > 0) {
		low = used.reduce((a, b) => Math.min(a, b));
		high = used.reduce((a, b) => Math.max(a, b));
	}
	const first = height(look.part.low ?? 'A0');
	const last = height(look.part.high ?? 'C8');
	let from = Math.floor(low / 12) * 12;
	let to = Math.max(Math.ceil(high / 12) * 12, from + 12);
	while (to - from < 36) {
		// Grow where there is more free room on this instrument.
		if (last - to > from - first) {
			to += 12;
		} else {
			from -= 12;
		}
	}
	// A piano begins in the middle of an octave.
	if (from < first && low >= first && isNatural(first)) {
		from = first;
	}
	return [from, to];
}

const badgeText = (t: Touch) => {
	if (!t.known) {
		return '?';
	}
	if (t.finger) {
		return String(t.finger);
	}
	return (t.hand ?? '').slice(0, 1).toUpperCase();
};

/** The names of the pressed keys, and every C that is not too close to them. */
function keyNames(places: Map<number, Place>, now: Touch[], y: number): string[] {
	const pressed = now.flatMap((t) => {
		const at = places.get(t.key);
		if (!at) {
			return [];
		}
		return [{ x: at.x + at.width / 2, t }];
	});
	const out = stagger(pressed, 18).map(({ x, t, up }) =>
		text(x, y + up * 13, letterOf(t.name), names('key-name', t.hand))
	);
	for (const [key, at] of places) {
		const x = at.x + at.width / 2;
		if (key % 12 === 0 && !pressed.some((p) => Math.abs(p.x - x) < 24)) {
			out.push(text(Math.min(Math.max(x, 11), wide - 11), y, `C${octaveOf(key)}`, 'quiet'));
		}
	}
	return out;
}

function drawKeys(look: Look): Drawing {
	const { now, next, all } = look;
	const [from, to] = keyRange(look);
	const places = layKeys(from, to, wide - 4, 0.62);
	const top = 6;
	const white = 126;
	const black = 78;
	const find = (touches: Touch[], key: number) => touches.find((t) => t.key === key);

	const drawKey = (key: number, at: Place) => {
		const pressed = find(now, key);
		const kind = names(
			'key',
			either(at.sharp, 'sharp', 'natural'),
			pressed && 'now',
			pressed?.hand,
			pressed && !pressed.known && 'lost'
		);
		const tall = either(at.sharp, black, white);
		let out = box(at.x + 2, top, at.width, tall, 3, kind);
		const coming = find(next, key);
		if (coming && !pressed) {
			out += box(
				at.x + 4,
				top + 2,
				at.width - 4,
				tall - 4,
				2,
				names('key-next', at.sharp && 'sharp', coming.hand)
			);
		}
		return out;
	};
	const shapes: string[] = [];
	for (const sharp of [false, true]) {
		for (const [key, at] of places) {
			if (at.sharp === sharp) {
				shapes.push(drawKey(key, at));
			}
		}
	}

	const size = Math.min(10, Math.max(8, (wide / places.size) * 1.1));
	for (const sharp of [false, true]) {
		const own = now.flatMap((t) => {
			const at = places.get(t.key);
			if (at?.sharp !== sharp || !badgeText(t)) {
				return [];
			}
			return [{ x: at.x + 2 + at.width / 2, t }];
		});
		const y = top + either(sharp, black, white) - 15;
		for (const { x, t, up } of stagger(own, size * 2)) {
			shapes.push(
				badge(
					Math.min(x, wide - size - 1),
					y - up * 20,
					size,
					badgeText(t),
					names('on-key', size < 10 && 'small', t.hand, !t.known && 'lost')
				)
			);
		}
	}
	const under = top + white + 18;
	shapes.push(...keyNames(places, now, under));
	let bottom = under + 20;
	if (all.some((t) => t.hand)) {
		shapes.push(...handLegend(bottom + 8));
		bottom += 22;
	}
	return { width: wide, height: bottom, shapes };
}

function handLegend(y: number): string[] {
	const one = (x: number, hand: string, words: string) =>
		`<g class="legend">${badge(x, y, 6, '', names('on-key', hand))}${text(x + 13, y, words, 'quiet', 'dominant-baseline="central" text-anchor="start"')}</g>`;
	return [one(wide / 2 - 92, 'left', 'left hand'), one(wide / 2 + 18, 'right', 'right hand')];
}

function drawBars(look: Look): Drawing {
	const { part, now, next, all } = look;
	const [low, high] = barRange(part, all);
	const places = layKeys(low, high, wide - 4, 0.8);
	const last = wide - 4;
	const upper = 74; // where the two rows meet
	const shapes: string[] = [];
	// Long bars are low, short bars are high.
	const tall = (x: number, most: number) => most * (1 - 0.42 * (x / last));
	const rail = (y: number, slope: number) =>
		shapes.push(line(`M0 ${round(y)}L${wide} ${round(y + slope)}`, 'rail'));
	rail(20, 20);
	rail(upper - 12, 0);
	rail(upper + 18, 0);
	rail(upper + 78, -27);

	const marked: { x: number; y: number; t: Touch }[] = [];
	for (const [key, at] of places) {
		const pressed = now.find((t) => t.key === key);
		const coming = next.some((t) => t.key === key) && !pressed;
		const kind = names(
			'bar',
			at.sharp && 'sharp',
			pressed && 'now',
			pressed?.hand,
			pressed && !pressed.known && 'lost',
			coming && 'next'
		);
		const w = Math.max(4, at.width - 2.5);
		const x = at.x + 2 + (at.width - w) / 2;
		const long = tall(at.x, either(at.sharp, 64, 92));
		const y = either(at.sharp, upper - long, upper + 5);
		shapes.push(box(x, y, w, long, 2.5, kind));
		if (pressed) {
			marked.push({ x: x + w / 2, y: y + long / 2, t: pressed });
		}
	}
	for (const { x, y, t } of marked) {
		if (badgeText(t)) {
			shapes.push(
				badge(x, y, 8, badgeText(t), names('on-key', 'small', t.hand, !t.known && 'lost'))
			);
		}
	}
	shapes.push(...keyNames(places, now, upper + 114));
	return { width: wide, height: upper + 134, shapes };
}

/** From one natural to another, over the range of the instrument and all that is played. */
function barRange(part: Part, all: Touch[]): [number, number] {
	let low = height(part.low ?? 'C4');
	let high = height(part.high ?? 'C6');
	for (const { key } of all) {
		low = Math.min(low, key);
		high = Math.max(high, key);
	}
	return [either(isNatural(low), low, low - 1), either(isNatural(high), high, high + 1)];
}

// ---- Harp ----

/** The number of a harp string, counted in letters: the pedals make the sharps and flats. */
function harpString(name: string): number {
	const letter = letters.indexOf(name.slice(0, 1));
	return Number(/-?\d+$/.exec(name)?.[0] ?? 4) * 7 + letter;
}

function drawHarp(look: Look): Drawing {
	const { part, now, next, all } = look;
	let low = harpString(part.low ?? 'C1');
	let high = harpString(part.high ?? 'G7');
	for (const t of all) {
		low = Math.min(low, harpString(t.name));
		high = Math.max(high, harpString(t.name));
	}
	const left = 26;
	const right = wide - 26;
	const xOf = (n: number) => left + ((right - left) * (n - low)) / Math.max(1, high - low);
	const part1 = (x: number) => (x - left) / (right - left);
	const topOf = (x: number) => 26 + 16 * Math.sin(part1(x) * Math.PI * 1.15) + 26 * part1(x);
	const bottomOf = (x: number) => 196 - 76 * part1(x);

	const along = Array.from({ length: 21 }, (_, i) => left + ((right - left) * i) / 20);
	const curve = (y: (x: number) => number) =>
		along.map((x) => `${round(x)} ${round(y(x))}`).join('L');
	const shapes = [
		line(`M${left - 14} ${bottomOf(left) + 8}V${topOf(left)}`, 'frame'),
		line(`M${left - 14} ${topOf(left)}L${curve(topOf)}`, 'frame'),
		line(
			`M${left - 14} ${bottomOf(left) + 8}L${right + 12} ${bottomOf(right) - 2}V${topOf(right)}L${right} ${topOf(right)}`,
			'frame'
		),
	];
	const badges: string[] = [];
	const pressed = stagger(
		now.map((t) => ({ x: xOf(harpString(t.name)), t })),
		23
	);
	for (let n = low; n <= high; n++) {
		const x = xOf(n);
		const letter = letters[((n % 7) + 7) % 7] ?? '';
		const own = pressed.some((p) => harpString(p.t.name) === n);
		const coming = next.some((t) => harpString(t.name) === n);
		const kind = names(
			'harp-string',
			letter === 'C' && 'red',
			letter === 'F' && 'blue',
			own && 'now',
			coming && !own && 'next'
		);
		shapes.push(line(`M${round(x)} ${round(topOf(x))}V${round(bottomOf(x))}`, kind));
		if (letter === 'C' || letter === 'F') {
			let words = letter;
			if (letter === 'C') {
				words = `C${Math.floor(n / 7)}`;
			}
			shapes.push(
				text(x, bottomOf(x) + 24, words, names('harp-name', either(letter === 'C', 'red', 'blue')))
			);
		}
		if (coming && !own) {
			badges.push(circle(x, (topOf(x) + bottomOf(x)) / 2, 7, 'ring next'));
		}
	}
	for (const { x, t, up } of pressed) {
		const y = (topOf(x) + bottomOf(x)) / 2 - up * 25;
		badges.push(
			badge(x, y, 12, either(t.known, letterOf(t.name), '?'), names('now', !t.known && 'lost'))
		);
	}
	return { width: wide, height: 226, shapes: [...shapes, ...badges] };
}

// ---- Timpani ----

function drawTimpani(look: Look): Drawing {
	const { now, next, all } = look;
	const found = new Map(all.map((t) => [t.key, t.name]));
	const drums = [...found].sort(([a], [b]) => a - b);
	const count = Math.max(drums.length, 2);
	const room = Math.min(150, (wide - 8) / count);
	const width = room * count;
	const shapes: string[] = [];
	for (let i = 0; i < count; i++) {
		const [key, name] = drums[i] ?? [-1, ''];
		const x = room * (i + 0.5) + (wide - width) / 2;
		const w = room * (0.46 - (0.08 * i) / count);
		const own = now.find((t) => t.key === key);
		const kind = names(
			'drum',
			own && 'now',
			own && !own.known && 'lost',
			!own && next.some((t) => t.key === key) && 'next'
		);
		const y = 40;
		const deep = w * 1.15;
		shapes.push(
			line(
				`M${round(x - w * 0.6)} ${y + w}L${round(x - w * 0.7)} 168M${round(x + w * 0.6)} ${y + w}L${round(x + w * 0.7)} 168`,
				'stand'
			),
			line(
				`M${round(x - w)} ${y}C${round(x - w)} ${round(y + deep)} ${round(x - w / 2)} ${round(y + deep * 1.2)} ${round(x)} ${round(y + deep * 1.2)}S${round(x + w)} ${round(y + deep)} ${round(x + w)} ${y}Z`,
				'kettle'
			),
			oval(x, y, w, w * 0.34, kind),
			middle(x, y + 1, name, names('drum-name', own && 'on'))
		);
	}
	return { width: wide, height: 176, shapes };
}

// ---- Drums ----

interface KitPiece {
	name: string;
	x: number;
	y: number;
	rx: number;
	ry: number;
	/** Where its name is, below its middle. */
	label: number;
	cymbal?: boolean;
}

const kit: KitPiece[] = [
	{ name: 'crash', x: 150, y: 34, rx: 62, ry: 13, label: 0, cymbal: true },
	{ name: 'ride', x: 420, y: 40, rx: 70, ry: 14, label: 0, cymbal: true },
	{ name: 'tom1', x: 232, y: 86, rx: 40, ry: 15, label: 0 },
	{ name: 'tom2', x: 328, y: 86, rx: 43, ry: 16, label: 0 },
	{ name: 'tom3', x: 440, y: 146, rx: 54, ry: 19, label: 0 },
	{ name: 'kick', x: 280, y: 176, rx: 60, ry: 60, label: 0 },
	{ name: 'snare', x: 138, y: 138, rx: 52, ry: 18, label: 0 },
];

function drawDrums(look: Look): Drawing {
	const { part, now, next, all } = look;
	const known = [...new Set([...(part.drums ?? []), ...all.map((t) => t.name)])];
	const kindFor = (name: string) => {
		const own = now.find((t) => t.name === name);
		return names(
			own && 'now',
			own && !own.known && 'lost',
			!own && next.some((t) => t.name === name) && 'next'
		);
	};
	const shapes: string[] = [];
	let top = 6;
	let rest = known;
	if (known.includes('kick')) {
		const inKit = new Set([...kit.map((k) => k.name), 'rim', 'hihat', 'openhat']);
		rest = known.filter((n) => !inKit.has(n));
		shapes.push(...drawKit(known, kindFor));
		top = 252;
	}
	const columns = Math.min(5, Math.max(1, rest.length));
	const w = Math.min(140, (wide - 8) / columns);
	const tall = 62;
	rest.forEach((name, i) => {
		const x = (wide - w * columns) / 2 + w * (i % columns);
		const y = top + (tall + 8) * Math.floor(i / columns);
		const kind = kindFor(name);
		shapes.push(
			box(x + 4, y, w - 8, tall, 10, names('drum', kind)),
			middle(x + w / 2, y + tall / 2, drumName(name), names('drum-name', kind))
		);
	});
	return { width: wide, height: top + (tall + 8) * Math.ceil(rest.length / columns), shapes };
}

function drawKit(known: string[], kindFor: (name: string) => string): string[] {
	const floor = 238;
	const out = [
		line(`M150 34L176 ${floor}M420 40L392 ${floor}M52 100V${floor}M138 160V${floor}`, 'stand'),
		line(
			`M52 212L34 ${floor}M52 212L70 ${floor}M138 212L118 ${floor}M138 212L158 ${floor}`,
			'stand'
		),
		line(`M396 170V${floor}M484 170V${floor}M226 206L206 ${floor}M334 206L354 ${floor}`, 'stand'),
	];
	for (const piece of kit) {
		if (known.includes(piece.name)) {
			out.push(drawKitPiece(piece, kindFor(piece.name), kindFor('rim')));
		}
	}
	if (known.includes('rim')) {
		const kind = kindFor('rim');
		out.push(
			text(138, 174, 'rim', names('drum-name', 'below', kind && `is-${kind.split(' ')[0]}`))
		);
	}
	const closed = kindFor('hihat');
	const open = kindFor('openhat');
	if (known.includes('hihat') || known.includes('openhat')) {
		// The upper cymbal is up when the hi-hat is open.
		const lift = either(open.startsWith('now'), 15, 5);
		const kind = [open, closed].find((k) => k.startsWith('now')) ?? (open || closed);
		out.push(
			oval(52, 106, 44, 9, names('cymbal', kind)),
			oval(52, 106 - lift, 44, 9, names('cymbal', kind)),
			line(`M52 ${98 - lift}V74`, 'stand'),
			text(
				52,
				134,
				either(open.startsWith('now'), 'open', 'hi-hat'),
				names('drum-name', 'below', kind.startsWith('now') && 'is-now')
			)
		);
	}
	return out;
}

function drawKitPiece(piece: KitPiece, kind: string, rim: string): string {
	const { x, y, rx, ry, name } = piece;
	const on = names('drum-name', kind);
	if (piece.cymbal) {
		return oval(x, y, rx, ry, names('cymbal', kind)) + middle(x, y + 0.5, name, on);
	}
	if (name === 'kick') {
		return (
			circle(x, y, rx, 'shell') + circle(x, y, rx - 7, names('drum', kind)) + middle(x, y, name, on)
		);
	}
	const deep = either(name === 'tom3', 58, either(name === 'snare', 22, 34));
	const shell = `M${x - rx} ${y}V${y + deep}A${rx} ${ry} 0 0 0 ${x + rx} ${y + deep}V${y}Z`;
	let out = line(shell, 'shell') + oval(x, y, rx, ry, names('drum', kind));
	if (name === 'snare') {
		out += oval(x, y, rx, ry, names('rim', rim));
	}
	return out + middle(x, y + 0.5, drumName(name).replace(/ tom$/, ''), on);
}

// ---- Valves ----

function drawValves(look: Look): Drawing {
	const { part, now, next, all } = look;
	const count = Math.max(1, part.valves ?? 3);
	const pressed = now[0]?.press ?? [];
	const coming = next[0]?.press ?? [];
	const thumb = part.instrument === 'Horn' || all.some((t) => t.press?.includes('thumb'));
	const first = 200 + either(thumb, 70, 0);
	const gap = 66;
	const shapes = bigName(look, 90, 88);

	if (count > 1) {
		// The pipes between the valves.
		const to = first + gap * (count - 1);
		shapes.push(line(`M${first - 34} 112H${to + 34}M${first} 150H${to}`, 'pipe'));
	}
	for (let i = 0; i < count; i++) {
		const n = String(i + 1);
		const x = first + gap * i;
		const down = pressed.includes(n);
		const y = either(down, 52, 26);
		const kind = names(either(down, 'now', ''), !down && coming.includes(n) && 'next');
		shapes.push(
			box(x - 4, y, 8, 74 - y, 0, 'stem'),
			box(x - 22, 70, 44, 104, 7, 'casing'),
			box(x - 25, 68, 50, 10, 4, 'cap'),
			box(x - 25, 160, 50, 10, 4, 'cap'),
			oval(x, y, 21, 11, names('button', kind)),
			middle(x, y + 0.5, n, names('button-name', kind))
		);
	}
	if (thumb) {
		const down = pressed.includes('thumb');
		const kind = names(down && 'now', !down && coming.includes('thumb') && 'next');
		const y = either(down, 122, 112);
		const x = first - 82;
		shapes.push(
			line(`M${x + 24} ${y}L${first - 24} 118`, 'pipe'),
			box(x - 28, y - 13, 56, 26, 13, names('button', kind)),
			middle(x, y + 0.5, 'thumb', names('button-name', 'small', kind))
		);
	}
	return { width: first + gap * (count - 1) + 50, height: 182, shapes };
}

// ---- Slide ----

function drawSlide(look: Look): Drawing {
	const { now, next, all } = look;
	const hand = (position: number) => 262 + (position - 1) * 28;
	const at = now[0]?.slide ?? 1;
	const x = hand(at);
	const end = x + 116;
	const shapes = bigName(look, 78, 88);
	shapes.push(
		// The bell and the bow behind the player.
		line(
			'M236 104H196C160 104 160 40 196 40H300C340 40 352 32 372 14V74C352 56 340 50 300 50H200C176 50 176 94 200 94H236Z',
			'brass'
		),
		line(`M232 99H${end - 40}M232 139H${end - 40}`, 'inner'),
		line('M232 99V139', 'inner'),
		line(`M${x} 99H${end - 18}C${end + 6} 99 ${end + 6} 139 ${end - 18} 139H${x}`, 'outer'),
		line(`M${x} 99V139`, 'grip')
	);
	for (let p = 1; p <= 7; p++) {
		const own = Boolean(now[0]?.slide) && p === at;
		const coming = next[0]?.slide === p && !own;
		shapes.push(line(`M${hand(p)} 150v8`, 'tick'));
		const kind = names(
			own && 'now',
			own && !now[0]?.known && 'lost',
			coming && 'next',
			!own && !coming && 'idle'
		);
		shapes.push(badge(hand(p), 173, 11, String(p), kind));
	}
	if (all.some((t) => t.press?.includes('thumb'))) {
		const down = now[0]?.press?.includes('thumb');
		const coming = !down && next[0]?.press?.includes('thumb');
		shapes.push(
			pill(196, 72, 'trigger', names(down && 'now', coming && 'next', !down && !coming && 'idle'))
		);
	}
	return { width: wide, height: 192, shapes };
}

// ---- Holes ----

/** "G#" instead of "G# key": the picture and the sentence say that it is a key. */
const short = (name: string) => name.replace(/ key$/, '');
const isHole = (name: string) => name === 'thumb' || /^[1-7]$/.test(name);

const whole = (name: string) => name.replace(/^half /, '');

type Hold = 'open' | 'half' | 'closed';

const hold = (touch: Touch | undefined, name: string): Hold => {
	if (touch?.press?.includes(name)) {
		return 'closed';
	}
	return either<Hold>(Boolean(touch?.press?.includes(`half ${name}`)), 'half', 'open');
};

/** Puts small labels in rows, so that none covers another. Row 0 is the lowest. */
function inRows(labels: { name: string; x: number }[]): { name: string; x: number; row: number }[] {
	const ends: number[] = [];
	return labels.map(({ name, x }) => {
		const w = pillWidth(name) + 5;
		let from = Math.min(Math.max(2, x - w / 2), wide - w - 2);
		// A label may move a little to the right to stay low.
		let row = ends.findIndex((e) => e <= from + 45 && e + w <= wide);
		if (row < 0) {
			row = ends.length;
		}
		from = Math.max(from, ends[row] ?? 0);
		ends[row] = from + w;
		return { name, x: from + w / 2, row };
	});
}

/** The outline of the body from the mouth at the left. */
function windBody(chart: string, y: number): string {
	const h = 25;
	if (chart === 'flute') {
		return `M8 ${y - h}H${wide - 8}V${y + h}H8Z`;
	}
	if (chart === 'recorder') {
		return `M6 ${y + 14}L58 ${y - h}H${wide - 40}L${wide - 8} ${y - h - 5}V${y + h + 5}L${wide - 40} ${y + h}H58L6 ${y + 20}Z`;
	}
	// A reed, and a bell that is wide for a saxophone.
	const bell = either(chart === 'sax', 26, either(chart === 'bassoon', 4, 14));
	return (
		`M6 ${y - 5}H46L62 ${y - h + 4}H${wide - 90}C${wide - 50} ${y - h + 4} ${wide - 30} ${y - h - bell / 2} ${wide - 8} ${y - h - bell}` +
		`V${y + h + bell}C${wide - 30} ${y + h + bell / 2} ${wide - 50} ${y + h - 4} ${wide - 90} ${y + h - 4}H62L46 ${y + 5}H6Z`
	);
}

function drawHoles(look: Look): Drawing {
	const { part, now, next, all } = look;
	const pressedNames = all.flatMap((t) => (t.press ?? []).map(whole));
	const parts = [...new Set([...(part.parts ?? []), ...pressedNames])];
	const [touch] = now;
	const [then] = next;

	// Holes need more room along the body than keys, and the two hands are apart.
	const weights = parts.map((name) => {
		if (name === 'thumb') {
			return 0.4;
		}
		return either(isHole(name), either(name === '4', 1.3, 1), 0.4);
	});
	const sum = weights.reduce((a, b) => a + b, 0) || 1;
	const start = 76;
	const end = wide - 80;
	let so = 0;
	const at = new Map(
		parts.map((name, i) => {
			so += weights[i] ?? 0;
			return [name, start + ((end - start) * so) / sum];
		})
	);
	const labels = inRows(
		parts.filter((name) => !isHole(name)).map((name) => ({ name, x: at.get(name) ?? start }))
	);
	const rows = labels.reduce((a, l) => Math.max(a, l.row + 1), 0);
	const flare = either(part.chart === 'sax', 22, 8);
	const body = 66 + rows * 25 + flare + 20;
	const shapes = [line(windBody(part.chart ?? '', body), 'body')];
	if (part.chart === 'flute') {
		shapes.push(oval(52, body, 20, 12, 'lip'), oval(52, body, 9, 5, 'mouth'));
	}

	const state = (name: string) => {
		const is = hold(touch, name);
		const will = hold(then, name);
		return { is, next: is === 'open' && will !== 'open' };
	};
	const drawHole = (name: string, x: number, y: number, r: number, words: string) => {
		const s = state(name);
		const kind = names('hole', s.is === 'closed' && 'now', s.next && 'next');
		let out = circle(x, y, r, kind);
		if (s.is === 'half') {
			out += line(`M${round(x)} ${y - r}A${r} ${r} 0 0 0 ${round(x)} ${y + r}Z`, 'half');
		}
		return (
			out +
			middle(
				x,
				y + 0.5,
				words,
				names('hole-name', s.is === 'closed' && 'on', s.is === 'half' && 'both')
			)
		);
	};
	for (const [name, x] of at) {
		if (name === 'thumb') {
			// The thumb is behind the body.
			shapes.push(
				line(`M${round(x)} ${body + 25}V${body + 38}`, 'tick'),
				drawHole(name, x, body + 50, 12, ''),
				text(x + 18, body + 50, 'thumb', 'quiet', 'dominant-baseline="central" text-anchor="start"')
			);
		} else if (isHole(name)) {
			shapes.push(drawHole(name, x, body, 14, name));
		}
	}
	for (const { name, x, row } of labels) {
		const s = state(name);
		const kind = names(
			either(s.is === 'open', '', 'now'),
			s.next && 'next',
			s.is === 'open' && !s.next && 'idle'
		);
		shapes.push(pill(x, body - flare - 34 - row * 25, short(name), kind));
	}

	if (touch) {
		shapes.push(
			text(8, 40, touch.name, names('big', !touch.known && 'lost'), 'text-anchor="start"')
		);
		if (!touch.known) {
			shapes.push(text(120, 36, '? no way found', 'quiet', 'text-anchor="start"'));
		}
	}
	if (then) {
		shapes.push(text(wide - 8, 36, `next ${then.name}`, 'quiet', 'text-anchor="end"'));
	}
	return { width: wide, height: body + either(at.has('thumb'), 70, 25 + flare + 14), shapes };
}

// ---- Range ----

function drawRange(look: Look): Drawing {
	const { now, next } = look;
	const [low, high] = barRange(look.part, look.all);
	const from = 30;
	const to = wide - 30;
	const xOf = (key: number) => from + ((to - from) * (key - low)) / Math.max(1, high - low);
	const y = 84;
	const shapes = [box(from - 8, y - 5, to - from + 16, 10, 5, 'ruler')];
	for (let key = low; key <= high; key++) {
		const x = round(xOf(key));
		if (key % 12 === 0) {
			shapes.push(line(`M${x} ${y + 10}v10`, 'tick strong'));
			shapes.push(text(x, y + 36, `C${octaveOf(key)}`, 'quiet'));
		} else if (isNatural(key)) {
			shapes.push(line(`M${x} ${y + 10}v5`, 'tick'));
		}
	}
	for (const t of next) {
		if (!now.some((n) => n.key === t.key)) {
			shapes.push(circle(xOf(t.key), y, 9, 'ring next'));
		}
	}
	for (const t of now) {
		shapes.push(circle(xOf(t.key), y, 10, names('spot', !t.known && 'lost')));
		if (!t.known) {
			shapes.push(middle(xOf(t.key), y + 0.5, '?', 'tiny'));
		}
	}
	if (now.length > 0) {
		const centre = now.reduce((sum, t) => sum + xOf(t.key), 0) / now.length;
		const words = now.map((t) => t.name).join(' ');
		const half = words.length * 12;
		const x = Math.min(Math.max(centre, half), wide - half);
		shapes.push(text(x, 56, words, names('big', now.some((t) => !t.known) && 'lost')));
	}
	return { width: wide, height: 130, shapes };
}

import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import { test } from 'node:test';
import { draw } from '../src/result/draw.ts';
import type { Music, Node, Piece } from '../src/result/music.ts';
import { height, maxNotes, placeNotes, toNumber } from '../src/result/place.ts';

const golden = path.join(import.meta.dirname, '..', '..', '..', 'testdata', 'golden');
const load = (name: string): Music => JSON.parse(fs.readFileSync(path.join(golden, name), 'utf8'));

const origin = { file: 'a.muse', line: 3 };
const note = (pitch: string, length = '1/4'): Node => ({
	kind: 'note',
	pitches: [pitch],
	length,
	origin,
});
const piece = (...voices: Node[]): Piece => ({
	name: 'Test',
	timeline: { measures: [{ number: 1, start: '0', length: '1' }] },
	players: [{ id: 'vi', instrument: 'Violin' }],
	cells: [{ player: 'vi', start: '1', voices }],
});
const starts = (p: Piece) => placeNotes(p).notes.map((n) => [n.names[0], n.at, n.length]);

test('lengths and heights', () => {
	assert.equal(toNumber('3/8'), 0.375);
	assert.equal(toNumber('2'), 2);
	assert.deepEqual(['C4', 'F#4', 'Bb3', 'C##4', 'Cb4', 'C-1'].map(height), [60, 66, 58, 62, 59, 0]);
});

test('notes follow each other, and voices start together', () => {
	const first: Node = {
		kind: 'sequence',
		items: [note('C4'), { kind: 'rest', length: '1/4' }, note('D4', '1/2')],
	};
	const second: Node = {
		kind: 'sequence',
		items: [{ kind: 'dynamic', word: 'f' }, note('C3', '1')],
	};
	assert.deepEqual(starts(piece(first, second)), [
		['C4', 1, 0.25],
		['D4', 1.5, 0.5],
		['C3', 1, 1],
	]);
});

test('a repeated triplet inside a pattern', () => {
	const three: Node = { kind: 'sequence', items: [note('C4'), note('D4'), note('E4')] };
	const triplet: Node = { kind: 'tuplet', ratio: '2/3', child: three };
	const twice: Node = {
		kind: 'repeat',
		count: 2,
		child: { kind: 'instance', pattern: 'Turn', body: triplet },
	};
	const at = starts(piece({ kind: 'sequence', items: [twice, note('F4')] })).map(([, start]) =>
		Number(start).toFixed(4)
	);
	assert.deepEqual(at, ['1.0000', '1.1667', '1.3333', '1.5000', '1.6667', '1.8333', '2.0000']);
});

test('huge repeats stop early and say so', () => {
	let node = note('C4');
	for (let i = 0; i < 12; i++) {
		node = { kind: 'repeat', count: 1000, child: node };
	}
	const { notes, complete } = placeNotes(piece(node));
	assert.equal(notes.length, maxNotes);
	assert.equal(complete, false);
	const silent: Node = { kind: 'repeat', count: 1e12, child: { kind: 'rest', length: '1/4' } };
	assert.equal(placeNotes(piece(silent)).complete, false);
});

test('names from the file cannot add anything to the picture', () => {
	const bad = piece(note('C4'));
	bad.name = `<img src=x onerror="alert(1)">`;
	bad.players = [{ id: 'vi', instrument: 'Violin', label: '</text><script>' }];
	const voices: Node[] = [
		{
			kind: 'note',
			pitches: ['C4'],
			length: '1',
			text: `"><script>`,
			origin: { file: `"><b>`, line: 1 },
		},
	];
	bad.cells = [{ player: 'vi', start: '1', voices }];
	assert.doesNotMatch(draw({ pieces: [bad] }), /<(?:img|script|b)\b/);
});

for (const name of fs.readdirSync(golden).filter((f) => f.endsWith('.json'))) {
	test(`picture of ${name}`, () => {
		const music = load(name);
		const svg = draw(music, { forFile: true });
		assert.doesNotMatch(svg, /NaN|undefined|Infinity/);
		let expected = 0;
		for (const p of music.pieces ?? []) {
			const { notes, complete } = placeNotes(p);
			assert.ok(complete);
			expected += notes.length;
			// Every note lies inside the measures of its piece.
			const last = p.timeline.measures?.at(-1);
			assert.ok(last);
			const end = toNumber(last.start) + toNumber(last.length);
			for (const n of notes) {
				assert.ok(n.at >= 0 && n.at + n.length <= end + 1e-9, `${n.names} at ${n.at}`);
			}
		}
		assert.equal(svg.match(/class="note"/g)?.length ?? 0, expected);
	});
}

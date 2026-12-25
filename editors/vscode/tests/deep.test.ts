import assert from 'node:assert/strict';
import { test } from 'node:test';
import type { DeepResult, Tension } from '../src/protocol.ts';
import { offsetIn, prepare } from '../src/result/deep.ts';
import type { DeepPiece } from '../src/result/messages.ts';
import { drawTension, nearest } from '../src/result/tension.ts';

const tension = (measure: number, total: number): Tension => ({
	measure,
	total,
	dissonance: 0,
	key: 0,
	height: 0,
	density: 0,
	loudness: 0,
	chords: 0,
	rest: 0,
});
const piece = (totals: number[], more: Partial<DeepPiece> = {}): DeepPiece => ({
	piece: 'Test',
	ratings: [],
	tension: totals.map((t, i) => tension(i + 1, t)),
	sections: [],
	limits: [],
	...more,
});

test('lines and characters become places in the text', () => {
	const text = 'one\r\ntwo 🎵 x\nthree';
	assert.equal(offsetIn(text, { line: 0, character: 2 }), 2);
	assert.equal(offsetIn(text, { line: 1, character: 7 }), text.indexOf('x'));
	assert.equal(offsetIn(text, { line: 2, character: 0 }), text.indexOf('three'));
	assert.equal(offsetIn(text, { line: 9, character: 0 }), text.length);
	assert.equal(offsetIn(text, { line: 2, character: 99 }), text.length);
});

test('the page knows places only by their number', () => {
	const range = { start: { line: 1, character: 0 }, end: { line: 1, character: 2 } };
	const place = { uri: 'file:///other.muse', range };
	const result: DeepResult = {
		uri: 'file:///song.muse',
		version: 1,
		style: 'jazz',
		pieces: [{ ...piece([]), tension: [{ ...tension(1, 0.5), place }, tension(2, 0.4)] }],
		findings: [
			{
				range,
				code: 'M204',
				message: 'It returns.\nmeasure 1\nA fact.',
				relatedInformation: [{ location: place, message: 'measure 9' }],
			},
		],
		files: [],
	};
	const { view, places } = prepare(result, [], 'a\nb');
	assert.deepEqual(
		view.pieces[0]?.tension.map((t) => t.place),
		[0, undefined]
	);
	assert.deepEqual(view.findings, [
		{
			code: 'M204',
			line: 2,
			text: 'It returns.',
			help: 'measure 1\nA fact.',
			place: 1,
			also: [{ text: 'measure 9', place: 2 }],
		},
	]);
	assert.deepEqual(
		places.map((p) => p.uri),
		['file:///other.muse', 'file:///song.muse', 'file:///other.muse']
	);
	assert.doesNotMatch(JSON.stringify(view), /file:/);
});

test('the curve is higher where the tension is', () => {
	const { svg, points } = drawTension(piece([0, 0.5, 1, 0.2]), 600);
	const [a, b, c, d] = points.map((p) => p.y) as [number, number, number, number];
	assert.ok(a > d && d > b && b > c);
	assert.match(svg, /highest in measure 3/);
	assert.equal(nearest(points, 0), 0);
	assert.equal(nearest(points, (points[2]?.x ?? 0) + 3), 2);
	assert.equal(nearest(points, 9999), 3);
});

test('numbers and names of sections do not run into each other', () => {
	const sections = [
		{ name: 'Intro', from: 1, to: 200, written: true },
		{ name: 'A very long name', from: 201, to: 210, written: true },
		{ name: '<b>Coda</b>', from: 211, to: 500, written: true },
	];
	const { svg } = drawTension(piece(Array(500).fill(0.3), { sections }), 500);
	const numbers = [...svg.matchAll(/<text x="(?<x>[\d.]+)" y="148"/g)].map((m) => Number(m[1]));
	assert.ok(numbers.length > 3);
	for (const [i, x] of numbers.slice(1).entries()) {
		assert.ok(x - (numbers[i] ?? 0) >= 28);
	}
	assert.match(svg, /Intro/);
	assert.doesNotMatch(svg, /very long|<b>/);
	assert.match(svg, /&lt;b&gt;Coda/);
	assert.doesNotMatch(svg, /NaN|undefined|Infinity/);
});

test('one measure, all equal, and a very narrow panel', () => {
	for (const totals of [[0.4], [0, 0, 0], Array(3000).fill(0.5)]) {
		const { svg, points } = drawTension(piece(totals), 10);
		assert.doesNotMatch(svg, /NaN|undefined|Infinity/);
		assert.equal(points.length, totals.length);
	}
});

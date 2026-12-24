import assert from 'node:assert/strict';
import { test } from 'node:test';
import { bytesBefore, placeOf } from '../src/result/bytes.ts';

test('places in bytes and in the text', () => {
	const text = '// Süß 🎵\nvi.C5 D5';
	const at = text.indexOf('D5');
	const from = bytesBefore(text, at);
	assert.equal(from, at + 2 + 2); // ü and ß have two bytes, the picture four for two places
	assert.deepEqual(placeOf(text, from, from + 2), [at, at + 2]);
});

import assert from 'node:assert/strict';
import { test } from 'node:test';
import { count, texts } from '../src/lines.ts';

const warning = { line: 3, error: false, message: 'Too low.' };
const error = { line: 3, error: true, message: 'Too long.\nRemove a note.' };

test('a line shows its worst mistake', () => {
	assert.deepEqual(texts([warning, error, { ...warning, line: 5 }]), [
		{ line: 3, error: true, message: 'Too long. (and 1 more)' },
		{ line: 5, error: false, message: 'Too low.' },
	]);
	assert.ok((texts([{ ...error, message: 'a'.repeat(999) }])[0]?.message.length ?? 999) < 200);
	assert.deepEqual(texts([]), []);
});

test('the status bar counts', () => {
	assert.equal(count([warning, error, warning]), '1 mistake, 2 warnings');
	assert.equal(count([warning]), '1 warning');
	assert.equal(count([]), '');
});

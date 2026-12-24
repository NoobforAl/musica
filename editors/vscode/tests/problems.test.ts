import assert from 'node:assert/strict';
import { test } from 'node:test';
import { bytesBefore } from '../src/result/bytes.ts';
import type { Problem } from '../src/result/messages.ts';
import { marks, mover, notesOf, split } from '../src/result/problems.ts';

const drawn = '// Süß 🎵\nmeasure 1 { vi.C5 D5 half }\nmeasure 2 { vi.E5 whole }\n';
const place = (text: string, part: string) => {
	const at = text.indexOf(part);
	assert.ok(at >= 0, part);
	return { from: at, to: at + part.length };
};
const inBytes = (part: string) => {
	const { from, to } = place(drawn, part);
	return { from: bytesBefore(drawn, from), to: bytesBefore(drawn, to) };
};
const notes = ['C5', 'D5 half', 'E5 whole'].map(inBytes);
const problem = (now: string, part: string, more: Partial<Problem> = {}): Problem => ({
	severity: 'error',
	line: 1,
	text: 'Wrong.',
	help: '',
	...place(now, part),
	...more,
});
const marked = (now: string, ...problems: Problem[]) =>
	marks(notes, drawn, now, problems).map((m) => m.from);

test('the notes of a page', () => {
	const page = '<g id="m12-15-1-1" class="note"/><g id="m12-15-2-9"/><g id="other"/>';
	assert.deepEqual(notesOf([page, '<g id="m20-22-1-1"/>']), [
		{ from: 12, to: 15 },
		{ from: 20, to: 22 },
	]);
});

test('what is wrong and how to correct it', () => {
	assert.deepEqual(split('Too long.\nTry: Remove 1 beat.'), {
		text: 'Too long.',
		help: 'Try: Remove 1 beat.',
	});
	assert.deepEqual(split('Too long.'), { text: 'Too long.', help: '' });
});

test('places move when text before them changes', () => {
	const now = `// more\n${drawn}`;
	const { from, to } = place(now, 'E5 whole');
	const { from: start, to: end } = place(drawn, 'E5 whole');
	assert.deepEqual(mover(now, drawn)(from, to), [start, end]);
	assert.deepEqual(mover(drawn, now)(start, end), [from, to]);
	assert.deepEqual(mover(drawn, drawn)(start, end), [start, end]);
	assert.deepEqual(mover('', 'abc')(0, 0), [3, 3]);
});

test('a note is marked in the page as it is now', () => {
	assert.deepEqual(marked(drawn, problem(drawn, 'D5 half')), [inBytes('D5 half').from]);
});

test('a note is marked in an older page', () => {
	// The mistake came with the change.
	const wrong = drawn.replace('D5 half', 'D5 hlaf');
	assert.deepEqual(marked(wrong, problem(wrong, 'hlaf')), [inBytes('D5 half').from]);
	// It is after another change.
	const other = drawn.replace('Süß', 'Sehr süß');
	assert.deepEqual(marked(other, problem(other, 'E5 whole')), [inBytes('E5 whole').from]);
	// Text was added in place of nothing.
	const added = drawn.replace('E5 whole', 'E5 whole F5');
	assert.deepEqual(marked(added, problem(added, 'F5')), [inBytes('E5 whole').from]);
});

test('without a note in its place, the notes of the line are marked', () => {
	assert.deepEqual(marked(drawn, problem(drawn, 'measure 1')), [
		inBytes('C5').from,
		inBytes('D5 half').from,
	]);
	assert.deepEqual(marked(drawn, problem(drawn, '// S')), []);
});

test('one note can have several problems, and an error counts more', () => {
	const found = marks(notes, drawn, drawn, [
		problem(drawn, 'C5', { severity: 'warning', text: 'Low.' }),
		problem(drawn, 'C5', { text: 'Wrong.' }),
		problem(drawn, 'C5', { text: 'Wrong.' }),
	]);
	assert.deepEqual(found, [{ ...inBytes('C5'), severity: 'error', text: 'Low.\nWrong.' }]);
});

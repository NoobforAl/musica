import assert from 'node:assert/strict';
import test from 'node:test';
import { clock, readTime } from '../src/time.ts';

test('times are read as people write them', () => {
	const good = { '0:10': 10, ' 1:05 ': 65, '75': 75, '12.5': 12.5, '0:07.5': 7.5, '10:00': 600 };
	for (const [text, seconds] of Object.entries(good)) {
		assert.equal(readTime(text), seconds, text);
	}
	for (const text of ['', 'soon', '1:5', '1:75', '-3', '1:2:3', '1:234', ':10', '5 s']) {
		assert.equal(readTime(text), undefined, text);
	}
	assert.equal(clock(65.9), '1:05');
});

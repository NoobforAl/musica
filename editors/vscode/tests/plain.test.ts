import assert from 'node:assert/strict';
import { test } from 'node:test';
import { plain } from '../src/plain.ts';

test('a message never has a link', () => {
	assert.equal(
		plain('[Play](command:x) and [y](http://z)'),
		'[Play] (command:x) and [y] (http://z)'
	);
	assert.equal(plain('Nothing here (really).'), 'Nothing here (really).');
});

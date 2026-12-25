import assert from 'node:assert/strict';
import { test } from 'node:test';
import { deflateSync, inflateSync } from 'node:zlib';
import { pdf, readPNG } from '../src/result/pdf.ts';

/** A PNG file. The check numbers are left out, because Musica does not read them. */
function png(width: number, height: number, colours: number, lines: number[]): Uint8Array {
	const part = (name: string, data: Buffer) => {
		const length = Buffer.alloc(4);
		length.writeUInt32BE(data.length);
		return Buffer.concat([length, Buffer.from(name), data, Buffer.alloc(4)]);
	};
	const head = Buffer.alloc(13);
	head.writeUInt32BE(width, 0);
	head.writeUInt32BE(height, 4);
	head[8] = 8;
	head[9] = colours;
	const packed = deflateSync(Buffer.from(lines));
	return Buffer.concat([
		Buffer.from('89504e470d0a1a0a', 'hex'),
		part('IHDR', head),
		part('IDAT', packed.subarray(0, 5)), // the data may come in several parts
		part('IDAT', packed.subarray(5)),
		part('IEND', Buffer.alloc(0)),
	]);
}
const colour = png(2, 1, 2, [0, 1, 2, 3, 4, 5, 6]);

test('the points of a picture', () => {
	const read = readPNG(colour);
	assert.deepEqual([read.width, read.height], [2, 1]);
	assert.deepEqual([...inflateSync(read.data)], [0, 1, 2, 3, 4, 5, 6]);
	const clear = readPNG(png(2, 1, 6, [1, 1, 2, 3, 255, 4, 5, 6, 0]));
	assert.deepEqual([...inflateSync(clear.data)], [1, 1, 2, 3, 4, 5, 6]);
	assert.throws(() => readPNG(Buffer.from('nothing like a picture')), /not a PNG/);
	assert.throws(() => readPNG(png(2, 1, 0, [0, 1, 2])), /cannot be put/);
});

test('every place in the table of a PDF is right', () => {
	const sheet = { png: colour, width: 210, height: 297 };
	const file = Buffer.from(pdf('Süß 🎵', [sheet, { ...sheet, height: 420 }])).toString('latin1');
	const [, start = ''] = /startxref\n(?<start>\d+)\n%%EOF\n$/.exec(file) ?? [];
	const table = file.slice(Number(start));
	assert.match(table, /^xref\n0 10\n/);
	const places = [...table.matchAll(/(?<at>\d{10}) 00000 n /g)].map((m) => Number(m[1]));
	assert.equal(places.length, 9);
	places.forEach((at, i) => {
		assert.ok(file.startsWith(`${i + 1} 0 obj\n`, at));
	});
	assert.match(file, /\/Count 2>>/);
	assert.match(file, /MediaBox\[0 0 595\.28 841\.89\].*MediaBox\[0 0 595\.28 1190\.55\]/s);
});

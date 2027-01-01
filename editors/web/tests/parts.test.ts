import assert from 'node:assert/strict';
import test from 'node:test';
import { cut } from '../src/explain.ts';
import { freeName, goodName, keep, read, toName } from '../src/files.ts';
import { pack, unpack } from '../src/share.ts';
import { drumOf, voiceOf } from '../src/sound.ts';
import { clean, Memory } from '../src/workers/memory.ts';

test('a shared link gives the same text back', async () => {
	const text = '// 𝄞 é سلام\ncomposition "Canon" {\n}\n'.repeat(200);
	const link = await pack(text);
	assert.match(link, /^[\w-]+$/);
	assert.ok(link.length < 400);
	assert.equal(await unpack(link), text);
	await assert.rejects(unpack(`${link.slice(0, 40)}`));
	await assert.rejects(unpack('%%%'));
});

test('a small link cannot fill the memory', async () => {
	const bomb = new Blob([new Uint8Array(20_000_000)]).stream();
	const packed = bomb.pipeThrough(new CompressionStream('deflate-raw'));
	const bytes = Buffer.from(await new Response(packed).arrayBuffer());
	await assert.rejects(unpack(bytes.toString('base64url')), /too long/);
});

test('names of files', () => {
	assert.equal(toName(' my song '), 'my song.muse');
	assert.equal(toName('ideas/melody.muse'), 'ideas/melody.muse');
	for (const bad of ['', '../x', '/x', 'a//b', '.hidden', 'a/../b', 'x<y']) {
		assert.equal(toName(bad), undefined, bad);
	}
	assert.ok(goodName('آهنگ.muse'));
	assert.equal(freeName({ 'song.muse': '', 'song-2.muse': '' }, 'song'), 'song-3.muse');
});

test('files are kept, and damaged ones are left out', () => {
	const store = new Map<string, string>();
	const storage = {
		getItem: (key: string) => store.get(key) ?? null,
		setItem: (key: string, value: string) => void store.set(key, value),
	};
	assert.equal(read(storage), undefined);
	const kept = { files: { 'a.muse': 'x', 'b.muse': 'y' }, open: 'b.muse' };
	assert.ok(keep(storage, kept));
	assert.deepEqual(read(storage), kept);
	store.set('musica-files', '{"files":{"../a.muse":"x","c.muse":5,"d.muse":"z"},"open":"gone"}');
	assert.deepEqual(read(storage), { files: { 'd.muse': 'z' }, open: 'd.muse' });
	store.set('musica-files', '{');
	assert.equal(read(storage), undefined);
});

test('explanations become pieces of text', () => {
	assert.deepEqual(
		cut('**half**, a length\\. Write `C4 half`.\n\n```musica\nC4 half\n```\n<b>x</b>'),
		[
			[
				{ kind: 'strong', text: 'half' },
				{ kind: 'text', text: ', a length. Write ' },
				{ kind: 'word', text: 'C4 half' },
				{ kind: 'text', text: '.' },
			],
			[{ kind: 'code', text: 'C4 half' }],
			[{ kind: 'text', text: '<b>x</b>' }],
		]
	);
});

test('instruments have a voice, by their number', () => {
	const voices = {
		0: 'piano',
		24: 'plucked',
		32: 'bass',
		40: 'strings',
		46: 'plucked',
		52: 'voice',
	};
	for (const [program, voice] of Object.entries({
		...voices,
		56: 'brass',
		68: 'reed',
		73: 'flute',
	})) {
		assert.equal(voiceOf(Number(program)), voice, program);
	}
	assert.ok(drumOf(36).low < drumOf(38).low);
	assert.ok(drumOf(42).seconds < drumOf(49).seconds);
});

test('the small disk', async () => {
	assert.equal(clean('a/./b/../c', '/music'), '/music/a/c');
	assert.equal(clean('/../x', '/music'), '/x');
	const disk = new Memory('/music');
	disk.set({ 'song.muse': 'abcdef', 'ideas/melody.muse': 'x' });
	const ask = (name: string, ...args: unknown[]) =>
		new Promise<unknown>((done, fail) => {
			const method = (disk as unknown as Record<string, (...all: unknown[]) => void>)[name];
			method?.call(disk, ...args, (error: Error | null, result: unknown) => {
				if (error) {
					fail(error);
				} else {
					done(result);
				}
			});
		});
	assert.deepEqual(await ask('readdir', '/music'), ['ideas', 'song.muse']);
	const fd = await ask('open', '/music/song.muse', 0, 0);
	const into = new Uint8Array(4);
	assert.equal(await ask('read', fd, into, 0, 4, null), 4);
	assert.equal(await ask('read', fd, into, 0, 4, null), 2); // goes on where it was
	assert.equal(new TextDecoder().decode(into), 'efcd');
	await assert.rejects(ask('open', '/music/new.muse', 0, 0), { code: 'ENOENT' });
	await assert.rejects(ask('open', '/music/song.muse', 1, 0), { code: 'EPERM' });
	await assert.rejects(ask('unlink', '/music/song.muse'), { code: 'EPERM' });
});

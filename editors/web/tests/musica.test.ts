// The real Musica, as it runs in the browser. npm test builds it first.

import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import fs from 'node:fs';
import path from 'node:path';
import test from 'node:test';
import { pathToFileURL } from 'node:url';
import zlib from 'node:zlib';
import { Memory } from '../src/workers/memory.ts';

const program = path.join(import.meta.dirname, '../../../dist/editor/musica.wasm.gz');

interface Heard {
	id?: number;
	method?: string;
	result?: unknown;
	params?: { uri: string; diagnostics: { code: string }[] };
}

test('the checker, the suggestions and the notes work without a disk', async () => {
	const memory = new Memory('/music');
	const log: string[] = [];
	memory.said = (text) => log.push(text);
	const heard: Heard[] = [];
	const answers = new Map<number, unknown>();
	let wake = () => undefined as unknown;
	const until = async <T>(look: () => T | undefined): Promise<T> => {
		for (;;) {
			const found = look();
			if (found !== undefined) {
				return found;
			}
			await new Promise<void>((done, fail) => {
				const late = setTimeout(() => fail(new Error(`no answer. ${log.join('')}`)), 20_000);
				wake = () => {
					clearTimeout(late);
					done();
				};
			});
		}
	};
	const musica = {
		hear: (text: string) => {
			heard.push(JSON.parse(text));
			wake();
		},
		answer: (id: number, result: unknown, problem: unknown) => {
			answers.set(id, result ?? problem);
			wake();
		},
		ready: () => {
			heard.push({ method: 'ready' });
			wake();
		},
		tell: (_text: string) => undefined as unknown,
		ask: (_id: number, _kind: string, _text: string) => undefined as unknown,
	};
	Object.assign(globalThis, { musica, fs: memory });
	const root = execFileSync('go', ['env', 'GOROOT'], { encoding: 'utf8' }).trim();
	await import(pathToFileURL(path.join(root, 'lib', 'wasm', 'wasm_exec.js')).href);
	const go = new (
		globalThis as unknown as {
			Go: new () => {
				importObject: WebAssembly.Imports;
				run(i: WebAssembly.Instance): Promise<void>;
			};
		}
	).Go();
	const bytes = new Uint8Array(zlib.gunzipSync(fs.readFileSync(program)));
	const { instance } = await WebAssembly.instantiate(bytes, go.importObject);
	const ended = go.run(instance);
	await until(() => heard.find((m) => m.method === 'ready'));

	const tell = (message: object) => musica.tell(JSON.stringify({ jsonrpc: '2.0', ...message }));
	const answer = (id: number) => until(() => heard.find((m) => m.id === id));
	const files = {
		'song.muse':
			'use "ideas"\ncomposition Song {\n    instrument Piano\n    measure 1 { melody.Walk }\n}\n',
		'ideas/melody.muse': 'pattern Walk { C4 half  E4 half }\n',
	};
	memory.set(files);
	tell({ id: 1, method: 'initialize', params: { capabilities: {}, rootUri: 'file:///music' } });
	await answer(1);
	const uri = 'file:///music/song.muse';
	const textDocument = { uri, languageId: 'musica', version: 1, text: files['song.muse'] };
	tell({ method: 'textDocument/didOpen', params: { textDocument } });
	const mistakes = () => heard.findLast((m) => m.params?.uri === uri)?.params?.diagnostics;
	// The other file is only on the small disk.
	assert.deepEqual(await until(mistakes), []);

	const long = files['song.muse'].replace('melody.Walk', 'melody.Walk  G4 half');
	tell({
		method: 'textDocument/didChange',
		params: { textDocument: { uri, version: 2 }, contentChanges: [{ text: long }] },
	});
	const [found] = await until(() => [mistakes()].find((m) => (m ?? []).length > 0));
	assert.equal(found?.code, 'E301');

	tell({
		id: 2,
		method: 'textDocument/completion',
		params: { textDocument: { uri }, position: { line: 2, character: 4 } },
	});
	assert.match(JSON.stringify((await answer(2)).result), /"tempo"/);

	musica.ask(1, 'piece', JSON.stringify({ files, name: 'song.muse', piece: '' }));
	const piece = JSON.parse(String(await until(() => answers.get(1))));
	assert.equal(piece.notes.length, 2);
	assert.match(piece.sheets[0], /<score-partwise/);
	musica.ask(2, 'midi', JSON.stringify({ files, name: 'song.muse', piece: '' }));
	const midi = (await until(() => answers.get(2))) as Uint8Array;
	assert.equal(new TextDecoder().decode(midi.subarray(0, 4)), 'MThd');

	tell({ id: 3, method: 'shutdown' });
	await answer(3);
	tell({ method: 'exit' });
	await ended;
	assert.deepEqual(log, []);
});

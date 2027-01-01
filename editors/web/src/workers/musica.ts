// Musica itself: the checker and the language server, written in Go, beside the page.

import type { FromMusica, ToMusica } from '../messages.ts';
import { root } from '../messages.ts';
import { load } from './load.ts';
import { Memory } from './memory.ts';

declare const MUSICA_SIZE: number;

interface Program {
	tell(message: string): void;
	ask(id: number, kind: string, text: string): void;
}

declare const Go: new () => {
	importObject: WebAssembly.Imports;
	run(instance: WebAssembly.Instance): Promise<void>;
};

const send = (message: FromMusica, move: Transferable[] = []) => postMessage(message, move);
const memory = new Memory(root);
memory.said = (text) => send({ type: 'log', text });
const waiting: ToMusica[] = [];
let ready = false;

const musica = {
	hear: (message: string) => send({ type: 'heard', message: JSON.parse(message) }),
	answer: (id: number, result: string | Uint8Array<ArrayBuffer> | null, problem: string | null) => {
		if (typeof result === 'string') {
			send({ type: 'answer', id, result: JSON.parse(result) });
		} else if (result) {
			send({ type: 'answer', id, result }, [result.buffer]);
		} else {
			send({ type: 'answer', id, problem: problem ?? '' });
		}
	},
	ready: () => {
		ready = true;
		send({ type: 'ready' });
		for (const message of waiting.splice(0)) {
			handle(message);
		}
	},
};
Object.assign(globalThis, { musica, fs: memory });

function handle(message: ToMusica): void {
	const program = musica as unknown as Program;
	switch (message.type) {
		case 'files':
			memory.set(message.files);
			break;
		case 'tell':
			program.tell(JSON.stringify(message.message));
			break;
		case 'ask':
			program.ask(message.id, message.kind, message.text);
			break;
	}
}

addEventListener('message', ({ data }: MessageEvent<ToMusica>) => {
	if (ready) {
		handle(data);
	} else {
		waiting.push(data);
	}
});

async function begin(): Promise<void> {
	const url = new URL('musica.wasm.gz', import.meta.url);
	const program = await load(url, MUSICA_SIZE, (part) => send({ type: 'loading', part }));
	// From Go, for the same version that made the program. It uses the disk from above.
	// @ts-expect-error: it is a plain script, which build.mjs finds.
	await import('wasm_exec');
	const go = new Go();
	const { instance } = await WebAssembly.instantiate(program, go.importObject);
	await go.run(instance);
	throw new Error('Musica stopped');
}

begin().catch((error: unknown) => send({ type: 'broken', problem: String(error) }));

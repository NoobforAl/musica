// A link with a whole piece in it. The part after # never leaves the browser, so no server sees it.

import { largest } from './files.ts';

async function through(
	bytes: BlobPart,
	change: CompressionStream | DecompressionStream,
	most: number
): Promise<Uint8Array<ArrayBuffer>> {
	const reader = new Blob([bytes]).stream().pipeThrough(change).getReader();
	const parts: Uint8Array<ArrayBuffer>[] = [];
	let size = 0;
	for (let next = await reader.read(); !next.done; next = await reader.read()) {
		parts.push(next.value as Uint8Array<ArrayBuffer>);
		size += next.value.length;
		if (size > most) {
			await reader.cancel();
			throw new Error('This piece is too long for a link.');
		}
	}
	return new Uint8Array(await new Blob(parts).arrayBuffer());
}

export async function pack(text: string): Promise<string> {
	const bytes = await through(text, new CompressionStream('deflate-raw'), largest);
	let letters = '';
	for (const byte of bytes) {
		letters += String.fromCharCode(byte);
	}
	return btoa(letters).replaceAll('+', '-').replaceAll('/', '_').replaceAll('=', '');
}

/** The text in a link. A small link can hold a huge text, so there is a limit. */
export async function unpack(packed: string): Promise<string> {
	const letters = atob(packed.replaceAll('-', '+').replaceAll('_', '/'));
	const bytes = Uint8Array.from(letters, (letter) => letter.charCodeAt(0));
	const text = await through(bytes, new DecompressionStream('deflate-raw'), largest * 4);
	return new TextDecoder('utf-8', { fatal: true }).decode(text);
}

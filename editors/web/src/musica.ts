// Talks to Musica and to Verovio, which run beside the page.

import type {
	FromMusica,
	FromPaper,
	Heard,
	Kind,
	Piece,
	Sounding,
	ToMusica,
	ToPaper,
	Word,
} from './messages.ts';
import { root } from './messages.ts';

interface Waiting {
	done(result: unknown): void;
	fail(problem: Error): void;
}

export interface Position {
	line: number;
	character: number;
}

export interface Range {
	start: Position;
	end: Position;
}

export interface Edit {
	range: Range;
	newText: string;
}

export interface Mistake {
	range: Range;
	severity: number;
	code?: string;
	source: string;
	message: string;
	data?: { help?: string };
}

export interface Fix {
	title: string;
	diagnostics?: Mistake[];
	isPreferred?: boolean;
	edit?: { changes: Record<string, Edit[]> };
}

export interface Suggestion {
	label: string;
	kind: number;
	detail?: string;
	documentation?: string;
	sortText?: string;
	textEdit?: Edit;
	additionalTextEdits?: Edit[];
}

export const address = (name: string) =>
	`file://${root}/${name.split('/').map(encodeURIComponent).join('/')}`;

/** The name of a file from its address, as Musica writes it. */
export const nameOf = (uri: string) =>
	decodeURIComponent(uri.slice('file://'.length)).slice(root.length + 1);

export class Musica {
	readonly #worker: Worker;
	readonly #answers = new Map<string, Waiting>();
	#next = 0;
	readonly #versions = new Map<string, number>();

	onLoading: (part: number) => void = () => undefined;
	onReady: () => void = () => undefined;
	onBroken: (problem: string) => void = () => undefined;
	onMistakes: (name: string, mistakes: Mistake[]) => void = () => undefined;

	constructor() {
		this.#worker = new Worker(new URL('musica.js', import.meta.url), { type: 'module' });
		this.#worker.addEventListener('message', ({ data }: MessageEvent<FromMusica>) =>
			this.#hear(data)
		);
		this.#worker.addEventListener('error', () => this.onBroken('Musica did not start.'));
		const textDocument = { hover: { contentFormat: ['markdown'] } };
		this.#call('initialize', {
			processId: null,
			rootUri: `file://${root}`,
			capabilities: { textDocument },
		}).then(
			() => this.#tell('initialized', {}),
			() => undefined // onBroken has said it
		);
	}

	#send(message: ToMusica): void {
		this.#worker.postMessage(message);
	}

	#hear(data: FromMusica): void {
		switch (data.type) {
			case 'loading':
				this.onLoading(data.part);
				break;
			case 'ready':
				this.onReady();
				break;
			case 'broken':
				this.onBroken(data.problem);
				break;
			case 'answer':
				this.#finish(`a${data.id}`, data.result, data.problem);
				break;
			case 'heard':
				this.#heard(data.message);
				break;
			case 'log':
				// Only useful for finding mistakes in Musica itself.
				// biome-ignore lint/suspicious/noConsole: this is the log
				console.info(data.text);
				break;
		}
	}

	#heard({ id, method, params, result, error }: Heard): void {
		if (method === 'textDocument/publishDiagnostics') {
			const { uri, diagnostics } = params as { uri: string; diagnostics: Mistake[] };
			this.onMistakes(nameOf(uri), diagnostics);
		} else if (id !== undefined && !method) {
			this.#finish(`l${id}`, result, error?.message);
		}
	}

	#finish(key: string, result: unknown, problem?: string): void {
		const waiting = this.#answers.get(key);
		this.#answers.delete(key);
		if (problem === undefined) {
			waiting?.done(result);
		} else {
			waiting?.fail(new Error(problem));
		}
	}

	#wait(key: string): Promise<unknown> {
		return new Promise((done, fail) => {
			this.#answers.set(key, { done, fail });
		});
	}

	#tell(method: string, params: object): void {
		this.#send({ type: 'tell', message: { jsonrpc: '2.0', method, params } });
	}

	#call(method: string, params: object): Promise<unknown> {
		this.#next++;
		const answer = this.#wait(`l${this.#next}`);
		this.#send({ type: 'tell', message: { jsonrpc: '2.0', id: this.#next, method, params } });
		return answer;
	}

	#ask(kind: Kind, text: string): Promise<unknown> {
		this.#next++;
		const answer = this.#wait(`a${this.#next}`);
		this.#send({ type: 'ask', id: this.#next, kind, text });
		return answer;
	}

	/** Tells which files there are. */
	files(files: Record<string, string>): void {
		this.#send({ type: 'files', files });
		this.#tell('workspace/didChangeWatchedFiles', { changes: [] });
	}

	open(name: string, text: string): void {
		const version = (this.#versions.get(name) ?? 0) + 1;
		this.#versions.set(name, version);
		const textDocument = { uri: address(name), languageId: 'musica', version, text };
		this.#tell('textDocument/didOpen', { textDocument });
	}

	change(name: string, text: string): void {
		const version = (this.#versions.get(name) ?? 0) + 1;
		this.#versions.set(name, version);
		const textDocument = { uri: address(name), version };
		this.#tell('textDocument/didChange', { textDocument, contentChanges: [{ text }] });
	}

	close(name: string): void {
		this.#tell('textDocument/didClose', { textDocument: { uri: address(name) } });
	}

	#at(name: string, position?: Position): object {
		return { textDocument: { uri: address(name) }, position };
	}

	async suggest(name: string, position: Position): Promise<Suggestion[]> {
		const found = await this.#call('textDocument/completion', this.#at(name, position));
		if (Array.isArray(found)) {
			return found;
		}
		return (found as { items?: Suggestion[] } | null)?.items ?? [];
	}

	async explain(
		name: string,
		position: Position
	): Promise<{ contents: { value: string }; range: Range } | null> {
		const found = await this.#call('textDocument/hover', this.#at(name, position));
		return found as { contents: { value: string }; range: Range } | null;
	}

	async tidy(name: string): Promise<Edit[]> {
		const options = { tabSize: 4, insertSpaces: true };
		const found = await this.#call('textDocument/formatting', { ...this.#at(name), options });
		return (found as Edit[] | null) ?? [];
	}

	async fixes(name: string, mistakes: Mistake[], range: Range): Promise<Fix[]> {
		const context = { diagnostics: mistakes };
		const found = await this.#call('textDocument/codeAction', {
			...this.#at(name),
			range,
			context,
		});
		return (found as Fix[] | null) ?? [];
	}

	async words(text: string): Promise<Word[]> {
		return (await this.#ask('words', text)) as Word[];
	}

	async piece(files: Record<string, string>, name: string, piece: string): Promise<Piece> {
		return (await this.#ask('piece', JSON.stringify({ files, name, piece }))) as Piece;
	}

	/** What sounds when, in the last piece. */
	async sounding(paper: string): Promise<Sounding[]> {
		return (await this.#ask('sounding', paper)) as Sounding[];
	}

	async file(
		kind: 'midi' | 'musicxml',
		files: Record<string, string>,
		name: string,
		piece: string
	): Promise<Uint8Array<ArrayBuffer>> {
		const wish = JSON.stringify({ files, name, piece });
		return (await this.#ask(kind, wish)) as Uint8Array<ArrayBuffer>;
	}
}

export class Paper {
	readonly #worker: Worker;
	#waiting: Waiting | undefined;
	#id = 0;

	onBroken: (problem: string) => void = () => undefined;

	constructor() {
		this.#worker = new Worker(new URL('paper.js', import.meta.url), { type: 'module' });
		this.#worker.addEventListener('error', () => this.onBroken('Verovio did not start.'));
		this.#worker.addEventListener('message', ({ data }: MessageEvent<FromPaper>) => {
			if (data.type === 'broken') {
				this.onBroken(data.problem);
			} else if (data.type === 'drawn' && data.id === this.#id) {
				if (data.problem) {
					this.#waiting?.fail(new Error(data.problem));
				} else {
					this.#waiting?.done(data.pages);
				}
				this.#waiting = undefined;
			}
		});
	}

	/** Draws the newest music. What was asked before gives undefined. */
	draw(sheets: string[], width: number): Promise<string[] | undefined> {
		this.#waiting?.done(undefined);
		this.#id++;
		const wish: ToPaper = { id: this.#id, sheets, width };
		this.#worker.postMessage(wish);
		return new Promise((done, fail) => {
			this.#waiting = { done: done as (result: unknown) => void, fail };
		});
	}
}

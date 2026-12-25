// Runs `musica lsp`. Mistakes, formatting, completion, hover, rename and quick fixes need no
// code here: the client offers whatever the server says it can do.

import * as vscode from 'vscode';
import { type Diagnostic, LanguageClient, State } from 'vscode-languageclient/node';
import type { Program } from './program.ts';
import {
	type DeepResult,
	type Download,
	deepRequest,
	downloadNote,
	getInstrumentsRequest,
	getSoundsRequest,
	instrumentsRequest,
	type MusicResult,
	musicRequest,
	type Playback,
	type PlayParams,
	type PlayResult,
	type PrintResult,
	playbackNote,
	playRequest,
	type RecordedList,
	type SavedSound,
	type ScoreResult,
	type SoundReady,
	type SoundWish,
	type StylesResult,
	saveSoundRequest,
	scoreRequest,
	soundReadyRequest,
	stopRequest,
	stylesRequest,
	updateInstrumentsRequest,
	volumeNote,
} from './protocol.ts';
import type { Music } from './result/music.ts';

export class Server implements vscode.Disposable {
	#client: LanguageClient | undefined;
	readonly #log: vscode.LogOutputChannel;
	#volume = 1;
	readonly #changed = new vscode.EventEmitter<void>();
	/** Fires when the server starts or stops. */
	readonly onDidChange = this.#changed.event;
	readonly #playback = new vscode.EventEmitter<Playback>();
	readonly onPlayback = this.#playback.event;
	readonly #download = new vscode.EventEmitter<Download>();
	readonly onDownload = this.#download.event;

	constructor(log: vscode.LogOutputChannel) {
		this.#log = log;
	}

	get running(): boolean {
		return this.#client?.state === State.Running;
	}

	async start(program: Program): Promise<void> {
		await this.stop();
		const client = new LanguageClient(
			'musica',
			'Musica',
			{ command: program.command, args: ['lsp'] },
			{
				documentSelector: [
					{ language: 'musica', scheme: 'file' },
					{ language: 'musica', scheme: 'untitled' },
				],
				outputChannel: this.#log,
				initializationOptions: {
					playability: vscode.workspace.getConfiguration('musica').get('playability', true),
				},
				synchronize: { configurationSection: 'musica' },
				// After a crash the client starts the server again, and gives up if it keeps crashing.
				connectionOptions: { maxRestartCount: 4 },
			}
		);
		this.#client = client;
		client.onDidChangeState(() => {
			this.#tellVolume(); // also after a crash
			this.#changed.fire();
		});
		client.onNotification(playbackNote, (p: Playback) => this.#playback.fire(p));
		client.onNotification(downloadNote, (d: Download) => this.#download.fire(d));
		await client.start();
	}

	async stop(): Promise<void> {
		const client = this.#client;
		this.#client = undefined;
		try {
			await client?.dispose();
		} catch (error) {
			this.#log.warn(`The language server did not stop cleanly: ${error}`);
		}
	}

	async music(document: vscode.TextDocument): Promise<Music | null> {
		return (await this.#ask<MusicResult>(musicRequest, document)).music;
	}

	/** Without a player, Musica decides: a piece for one player shows how it is played. */
	score(document: vscode.TextDocument, hand: boolean, player?: string): Promise<ScoreResult> {
		return this.#ask(scoreRequest, document, { hand, player });
	}

	/** The sheet music on paper, to print or to save. */
	/** The same pages, to print or to save. */
	printed(document: vscode.TextDocument, hand: boolean, player?: string): Promise<PrintResult> {
		return this.#ask(scoreRequest, document, { print: true, hand, player });
	}

	styles(document: vscode.TextDocument): Promise<StylesResult> {
		return this.#ask(stylesRequest, document);
	}

	/** Judges how the music is built. */
	async deep(
		document: vscode.TextDocument,
		style: string,
		cancel: vscode.CancellationToken
	): Promise<DeepResult> {
		const uri = document.uri.toString();
		return { ...(await this.#ask<DeepResult>(deepRequest, document, { style }, cancel)), uri };
	}

	/** Turns messages from the server into those of VS Code. */
	async diagnostics(found: Diagnostic[]): Promise<vscode.Diagnostic[]> {
		return (await this.#client?.protocol2CodeConverter.asDiagnostics(found)) ?? [];
	}

	soundReady(document: vscode.TextDocument): Promise<SoundReady> {
		return this.#ask(soundReadyRequest, document);
	}

	saveSound(
		document: vscode.TextDocument,
		wish: SoundWish,
		cancel: vscode.CancellationToken
	): Promise<SavedSound> {
		return this.#ask(saveSoundRequest, document, wish, cancel);
	}

	play(
		document: vscode.TextDocument,
		at: vscode.Position,
		fromCursor: boolean
	): Promise<PlayResult> {
		const rest: Omit<PlayParams, 'textDocument'> = {
			position: { line: at.line, character: at.character },
			fromCursor,
		};
		return this.#ask(playRequest, document, rest);
	}

	/** From 0 to 1, for the ears only. */
	get volume(): number {
		return this.#volume;
	}

	set volume(value: number) {
		this.#volume = value;
		this.#tellVolume();
	}

	#tellVolume(): void {
		if (this.running) {
			void this.#client?.sendNotification(volumeNote, { volume: this.#volume });
		}
	}

	async stopMusic(): Promise<void> {
		if (this.running) {
			await this.#client?.sendRequest(stopRequest, {});
		}
	}

	async getSounds(document: vscode.TextDocument, cancel: vscode.CancellationToken): Promise<void> {
		await this.#ask(getSoundsRequest, document, {}, cancel);
	}

	/** Asks for something that belongs to no file. */
	async #plain<T>(request: string, params: object, cancel?: vscode.CancellationToken): Promise<T> {
		if (!this.#client || !this.running) {
			throw new Error('Musica is not running. See Musica: Show Log.');
		}
		if (cancel) {
			return this.#client.sendRequest<T>(request, params, cancel);
		}
		return this.#client.sendRequest<T>(request, params);
	}

	instruments(): Promise<RecordedList> {
		return this.#plain(instrumentsRequest, {});
	}

	getInstruments(
		names: string[],
		large: string[],
		cancel: vscode.CancellationToken
	): Promise<object> {
		return this.#plain(getInstrumentsRequest, { names, large }, cancel);
	}

	updateInstruments(cancel: vscode.CancellationToken): Promise<{ changed: number }> {
		return this.#plain(updateInstrumentsRequest, {}, cancel);
	}

	#ask<T>(
		request: string,
		document: vscode.TextDocument,
		rest: object = {},
		cancel?: vscode.CancellationToken
	): Promise<T> {
		if (!this.#client || !this.running) {
			return Promise.reject(new Error('Musica is not running. See Musica: Show Log.'));
		}
		const uri = this.#client.code2ProtocolConverter.asUri(document.uri);
		const params = { textDocument: { uri }, ...rest };
		if (cancel) {
			return this.#client.sendRequest<T>(request, params, cancel);
		}
		// With an undefined third value, the client would send a list.
		return this.#client.sendRequest<T>(request, params);
	}

	/** Turns an address from the server into one of VS Code. */
	uri(address: string): vscode.Uri {
		return this.#client?.protocol2CodeConverter.asUri(address) ?? vscode.Uri.parse(address);
	}

	dispose(): void {
		void this.stop();
		this.#changed.dispose();
		this.#playback.dispose();
		this.#download.dispose();
	}
}

// Runs `muse lsp`. Mistakes, formatting, completion, hover, rename and quick fixes need no
// code here: the client offers whatever the server says it can do.

import * as vscode from 'vscode';
import { LanguageClient, State } from 'vscode-languageclient/node';
import type { Program } from './program.ts';
import {
	type MuseCapabilities,
	type MusicParams,
	type MusicResult,
	musicRequest,
} from './protocol.ts';
import type { Music } from './result/music.ts';

export class Server implements vscode.Disposable {
	#client: LanguageClient | undefined;
	readonly #log: vscode.LogOutputChannel;
	readonly #changed = new vscode.EventEmitter<void>();
	/** Fires when the server starts or stops. */
	readonly onDidChange = this.#changed.event;

	constructor(log: vscode.LogOutputChannel) {
		this.#log = log;
	}

	get running(): boolean {
		return this.#client?.state === State.Running;
	}

	/** True if the server can compile text that is not saved. */
	get givesMusic(): boolean {
		const extra = this.#client?.initializeResult?.capabilities.experimental as
			| MuseCapabilities
			| undefined;
		return this.running && extra?.museMusic === true;
	}

	async start(program: Program): Promise<void> {
		await this.stop();
		const client = new LanguageClient(
			'muse',
			'Muse',
			{ command: program.command, args: ['lsp'] },
			{
				documentSelector: [
					{ language: 'muse', scheme: 'file' },
					{ language: 'muse', scheme: 'untitled' },
				],
				outputChannel: this.#log,
				// After a crash the client starts the server again, and gives up if it keeps crashing.
				connectionOptions: { maxRestartCount: 4 },
			}
		);
		this.#client = client;
		client.onDidChangeState(() => this.#changed.fire());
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

	async music(uri: vscode.Uri): Promise<Music | null> {
		if (!this.#client) {
			return null;
		}
		const params: MusicParams = {
			textDocument: { uri: this.#client.code2ProtocolConverter.asUri(uri) },
		};
		return (await this.#client.sendRequest<MusicResult>(musicRequest, params)).music;
	}

	dispose(): void {
		void this.stop();
		this.#changed.dispose();
	}
}

// Runs `musica lsp`. Mistakes, formatting, completion, hover, rename and quick fixes need no
// code here: the client offers whatever the server says it can do.

import * as vscode from 'vscode';
import { type Diagnostic, LanguageClient, State, type TextEdit } from 'vscode-languageclient/node';
import type { Program } from './program.ts';
import {
	type AddedPackage,
	addPackageRequest,
	type Beats,
	beatsRequest,
	type Changed,
	changeRequest,
	type DeepResult,
	type Download,
	deepRequest,
	downloadNote,
	fetchPackagesRequest,
	getInstrumentsRequest,
	getModelRequest,
	getSoundsRequest,
	type Imported,
	type ImportWish,
	importRequest,
	instrumentsRequest,
	type Model,
	type MusicResult,
	modelsRequest,
	musicRequest,
	type NextMeasure,
	type NoteInfo,
	nextMeasureRequest,
	noteRequest,
	type Package,
	type Playback,
	type PlayParams,
	type PlayResult,
	type PrintResult,
	packagesRequest,
	playbackNote,
	playRequest,
	type RecordedList,
	removeInstrumentsRequest,
	removeModelRequest,
	removePackageRequest,
	removeUnusedRequest,
	type SavedSound,
	type ScoreResult,
	type SettingEdit,
	type Settings,
	type SettingWish,
	type SoundReady,
	type SoundWish,
	type StylesResult,
	saveSoundRequest,
	scoreRequest,
	seekNote,
	setRequest,
	settingsRequest,
	soundReadyRequest,
	stopRequest,
	stylesRequest,
	updateInstrumentsRequest,
	usePackageRequest,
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

	readonly #saved: vscode.Disposable;

	constructor(log: vscode.LogOutputChannel) {
		this.#log = log;
		// VS Code watches only files in open folders, and a piece can be open alone.
		this.#saved = vscode.workspace.onDidSaveTextDocument(({ uri }) => {
			if (uri.path.endsWith('/muse.toml') && this.#client && this.running) {
				const changes = [{ uri: this.#client.code2ProtocolConverter.asUri(uri), type: 2 }];
				void this.#client.sendNotification('workspace/didChangeWatchedFiles', { changes });
			}
		});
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
					playLinks: true, // there is a command for them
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
		fromCursor: boolean,
		only: Pick<PlayParams, 'piece' | 'pattern' | 'seconds'> = {}
	): Promise<PlayResult> {
		const rest: Omit<PlayParams, 'textDocument'> = {
			position: { line: at.line, character: at.character },
			fromCursor,
			...only,
		};
		return this.#ask(playRequest, document, rest);
	}

	beats(
		document: vscode.TextDocument,
		{ line, character }: vscode.Position
	): Promise<Beats | null> {
		return this.#ask(beatsRequest, document, { position: { line, character } });
	}

	nextMeasure(
		document: vscode.TextDocument,
		{ line, character }: vscode.Position
	): Promise<NextMeasure> {
		return this.#ask(nextMeasureRequest, document, { position: { line, character } });
	}

	/** What the notes of a selection are. measure is the one on the paper, if it was clicked there. */
	note(document: vscode.TextDocument, range: vscode.Range, measure?: number): Promise<NoteInfo> {
		return this.#ask(noteRequest, document, { range: plainRange(range), measure });
	}

	change(
		document: vscode.TextDocument,
		range: vscode.Range,
		action: string,
		measure?: number
	): Promise<Changed> {
		return this.#ask(changeRequest, document, { range: plainRange(range), action, measure });
	}

	importMusic(wish: ImportWish, cancel: vscode.CancellationToken): Promise<Imported> {
		return this.#plain(importRequest, wish, cancel);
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

	/** Goes to another time in the music that is heard. */
	seek(seconds: number): void {
		if (this.running) {
			void this.#client?.sendNotification(seekNote, { seconds });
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

	removeInstruments(names: string[]): Promise<object> {
		return this.#plain(removeInstrumentsRequest, { names });
	}

	removeUnused(): Promise<object> {
		return this.#plain(removeUnusedRequest, {});
	}

	async models(): Promise<Model[]> {
		return (await this.#plain<{ models: Model[] }>(modelsRequest, {})).models;
	}

	getModel(name: string, cancel: vscode.CancellationToken): Promise<object> {
		return this.#plain(getModelRequest, { name }, cancel);
	}

	removeModel(name: string): Promise<object> {
		return this.#plain(removeModelRequest, { name });
	}

	async packages(document: vscode.TextDocument): Promise<Package[]> {
		return (await this.#ask<{ packages: Package[] }>(packagesRequest, document)).packages;
	}

	addPackage(
		document: vscode.TextDocument,
		what: string,
		cancel: vscode.CancellationToken
	): Promise<AddedPackage> {
		return this.#ask(addPackageRequest, document, { what }, cancel);
	}

	fetchPackages(document: vscode.TextDocument, cancel: vscode.CancellationToken): Promise<object> {
		return this.#ask(fetchPackagesRequest, document, {}, cancel);
	}

	removePackage(document: vscode.TextDocument, name: string): Promise<object> {
		return this.#ask(removePackageRequest, document, { name });
	}

	/** Writes the use line of a package into a file. It returns false if it was there already. */
	async usePackage(document: vscode.TextDocument, use: string): Promise<boolean> {
		const edits = await this.#ask<TextEdit[]>(usePackageRequest, document, { use });
		return edits.length > 0 && (await this.edit(document, edits));
	}

	settings(document: vscode.TextDocument): Promise<Settings> {
		return this.#ask(settingsRequest, document);
	}

	/** Changes one setting of a piece or of its project. It returns false if the text changed while
	 * Musica worked it out, or was closed. */
	async set(document: vscode.TextDocument, wish: SettingWish): Promise<boolean> {
		const { version } = document;
		const { file, create, edits } = await this.#ask<SettingEdit>(setRequest, document, wish);
		if (wish.of !== 'project') {
			return document.version === version && (await this.edit(document, edits));
		}
		const uri = this.uri(file);
		const change = new vscode.WorkspaceEdit();
		if (create) {
			change.createFile(uri, { ignoreIfExists: true });
		}
		for (const { range, newText } of edits) {
			change.replace(uri, rangeFrom(range), newText);
		}
		if (!(await vscode.workspace.applyEdit(change))) {
			return false;
		}
		// Musica reads this file from the disk.
		return (await vscode.workspace.openTextDocument(uri)).save();
	}

	/** Makes changes from the server in a file, in one step for undo. */
	async edit(document: vscode.TextDocument, edits: TextEdit[]): Promise<boolean> {
		if (!openNow(document)) {
			return false; // nobody would see the change
		}
		const change = new vscode.WorkspaceEdit();
		for (const { range, newText } of edits) {
			change.replace(document.uri, rangeFrom(range), newText);
		}
		return vscode.workspace.applyEdit(change);
	}

	async #ask<T>(
		request: string,
		document: vscode.TextDocument,
		rest: object = {},
		cancel?: vscode.CancellationToken
	): Promise<T> {
		if (!this.#client || !this.running) {
			throw new Error('Musica is not running. See Musica: Show Log.');
		}
		if (document.isClosed) {
			await openAgain(document);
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
		this.#saved.dispose();
		this.#changed.dispose();
		this.#playback.dispose();
		this.#download.dispose();
	}
}

function rangeFrom({ start, end }: TextEdit['range']): vscode.Range {
	return new vscode.Range(start.line, start.character, end.line, end.character);
}

/** The same file as it is open now. VS Code makes a new document when a file is opened again. */
export function openNow(document: vscode.TextDocument): vscode.TextDocument | undefined {
	const uri = document.uri.toString();
	return vscode.workspace.textDocuments.find((d) => d.uri.toString() === uri);
}

/** VS Code closes a tab that is only a preview when the user goes to the next file. Work that was
 * asked for before still needs the file. */
async function openAgain(document: vscode.TextDocument): Promise<void> {
	if (document.isUntitled) {
		throw new Error('This piece was closed before it was saved.');
	}
	await vscode.workspace.openTextDocument(document.uri);
}

function plainRange({ start, end }: vscode.Range): object {
	return {
		start: { line: start.line, character: start.character },
		end: { line: end.line, character: end.character },
	};
}

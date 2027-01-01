// Plays the music, shows where it is, and marks the notes that sound.

import * as path from 'node:path';
import * as vscode from 'vscode';
import { plain } from './plain.ts';
import type { Missing, Playback, PlayParams } from './protocol.ts';
import { cancelled, type Queue } from './queue.ts';
import type { Server } from './server.ts';
import { clock } from './time.ts';

/** Musica writes these answers for the user. Others are for the log. */
const forUser = -32803;

export class Player implements vscode.Disposable {
	readonly #server: Server;
	readonly #log: vscode.LogOutputChannel;
	readonly #queue: Queue;
	readonly #bar = vscode.window.createStatusBarItem(vscode.StatusBarAlignment.Left, 10);
	readonly #sounding = vscode.window.createTextEditorDecorationType({
		backgroundColor: new vscode.ThemeColor('editor.findMatchHighlightBackground'),
		borderRadius: '3px',
	});
	readonly #listeners: vscode.Disposable[];
	/** Files that changed since the music was read from them. Their places may be wrong now. */
	#changed = new Set<string>();
	/** The same for music that is still loading, while another piece may still be heard. */
	#loading: Set<string> | undefined;
	/** Pieces that the user wants to hear with the simple sounds. */
	readonly #simple = new Set<string>();
	/** What is heard now, also for tests. */
	now: Playback | undefined;

	constructor(server: Server, log: vscode.LogOutputChannel, queue: Queue) {
		this.#server = server;
		this.#queue = queue;
		this.#log = log;
		this.#bar.name = 'Musica';
		this.#bar.command = 'musica.stop';
		this.#bar.tooltip = 'Stop the music';
		this.#listeners = [
			server.onPlayback((p) => this.#show(p)),
			server.onDidChange(() => {
				if (!server.running) {
					this.#end();
				}
			}),
			vscode.workspace.onDidChangeTextDocument((e) => {
				if (e.contentChanges.length > 0) {
					this.#loading?.add(e.document.uri.toString());
					this.#changed.add(e.document.uri.toString());
					if (this.now) {
						this.#mark([]);
					}
				}
			}),
		];
	}

	async play(
		document: vscode.TextDocument,
		at: vscode.Position,
		fromCursor: boolean,
		only?: Pick<PlayParams, 'piece' | 'pattern' | 'seconds'>
	): Promise<void> {
		const loading = new Set<string>();
		this.#loading = loading;
		this.#bar.text = '$(loading~spin) Musica is loading the sounds';
		this.#bar.show();
		try {
			const started = await this.#server.play(document, at, fromCursor, only);
			this.#changed = loading;
			for (const warning of started.warnings) {
				void vscode.window.showWarningMessage(plain(warning));
			}
			if (started.missing) {
				void this.#offer(document, started.missing);
			}
		} catch (error) {
			// The piece from before goes on if this one has mistakes.
			if (this.explain(error) && this.#loading === loading) {
				if (this.now) {
					this.#show(this.now);
				} else {
					this.#end();
				}
			}
		} finally {
			if (this.#loading === loading) {
				this.#loading = undefined;
			}
		}
	}

	/** Goes to another time in the music that is heard. */
	seek(seconds: number): void {
		if (this.now) {
			const to = Math.min(Math.max(seconds, 0), this.now.length ?? 0);
			this.now = { ...this.now, seconds: to }; // so that two quick steps add up
			this.#server.seek(to);
		}
	}

	/** Goes some seconds back, or forward. */
	skip(by: number): void {
		this.seek((this.now?.seconds ?? 0) + by);
	}

	async stop(): Promise<void> {
		this.#loading = undefined;
		await this.#server.stopMusic();
		this.#end();
	}

	/** Asks once for each file whether to download the recorded instruments. */
	async #offer(document: vscode.TextDocument, missing: Missing): Promise<void> {
		const key = document.uri.toString();
		if (this.#simple.has(key)) {
			return;
		}
		this.#simple.add(key);
		const get = `Download (${missing.size})`;
		const all = 'See All Downloads';
		const answer = await vscode.window.showInformationMessage(
			`You hear simple sounds for: ${plain(missing.instruments)}. Recorded instruments sound much better.`,
			get,
			all
		);
		if (answer === all) {
			await vscode.commands.executeCommand('musica.getInstruments');
		}
		if (answer !== get) {
			return;
		}
		if (await this.download(document)) {
			const piece = path.posix.basename(document.uri.path);
			const text = `The instruments of ${piece} are ready. Play it again.`;
			void vscode.window.showInformationMessage(plain(text));
		} else {
			this.#simple.delete(key);
		}
	}

	/** Downloads the recordings that a file uses. It returns false if that did not work. */
	async download(document: vscode.TextDocument): Promise<boolean> {
		const done = await this.#wait('Musica: downloading instruments', (cancel) =>
			this.#server.getSounds(document, cancel).then(() => true)
		);
		return done ?? false;
	}

	/** Repairs damaged recordings and brings new ones. */
	async updateInstruments(): Promise<void> {
		const done = await this.#wait('Musica: checking the instruments', (cancel) =>
			this.#server.updateInstruments(cancel)
		);
		if (done) {
			let news = 'All your instruments are up to date.';
			if (done.changed > 0) {
				news = `Instruments with new recordings: ${done.changed}.`;
			}
			void vscode.window.showInformationMessage(news);
		}
	}

	/** Shows how far a download is. Without an answer, it failed or the user stopped it. */
	async #wait<T>(
		title: string,
		work: (cancel: vscode.CancellationToken) => Promise<T>
	): Promise<T | undefined> {
		const options = {
			location: vscode.ProgressLocation.Notification,
			title,
			cancellable: true,
		};
		return vscode.window.withProgress(options, async (progress, cancel) => {
			try {
				return await this.#queue.run(
					title.replace('Musica: ', ''),
					async (stop) => {
						let done = 0;
						const news = this.#server.onDownload((d) => {
							progress.report({ message: d.instrument, increment: d.percent - done });
							done = d.percent;
						});
						try {
							return await work(stop);
						} finally {
							news.dispose();
						}
					},
					cancel
				);
			} catch (error) {
				this.explain(error);
				return;
			}
		});
	}

	/** Returns false if the user stopped it, so there is nothing to explain. */
	explain(error: unknown): boolean {
		const { code, message } = error as { code?: number; message: string };
		if (code === cancelled) {
			return false;
		}
		if (code !== forUser) {
			this.#log.error(message);
		}
		void vscode.window.showErrorMessage(plain(message));
		return true;
	}

	#show(p: Playback): void {
		if (p.state === 'stopped') {
			if (p.problem) {
				void vscode.window.showErrorMessage(plain(p.problem));
			}
			this.#end();
			return;
		}
		this.now = p;
		void vscode.commands.executeCommand('setContext', 'musica.playing', true);
		const title = p.title || path.posix.basename(this.#server.uri(p.uri).path);
		const place = `measure ${p.measure}  ${clock(p.seconds)} / ${clock(p.length ?? 0)}`;
		let sound = '';
		if (this.#server.volume === 0) {
			sound = '  $(mute)';
		}
		this.#bar.text = `$(debug-stop) ${title}: ${place}${sound}`;
		this.#bar.show();
		this.#mark(p.notes ?? []);
	}

	#mark(notes: NonNullable<Playback['notes']>): void {
		for (const editor of vscode.window.visibleTextEditors) {
			if (editor.document.languageId !== 'musica') {
				continue;
			}
			const uri = editor.document.uri.toString();
			let here: vscode.Range[] = [];
			if (!this.#changed.has(uri)) {
				here = notes
					.filter((n) => this.#server.uri(n.uri).toString() === uri)
					.map(({ range: { start, end } }) => {
						return new vscode.Range(start.line, start.character, end.line, end.character);
					});
			}
			editor.setDecorations(this.#sounding, here);
		}
	}

	#end(): void {
		this.now = undefined;
		if (!this.#loading) {
			this.#bar.hide(); // else the next piece is loading, and it says so
		}
		this.#mark([]);
		void vscode.commands.executeCommand('setContext', 'musica.playing', false);
	}

	dispose(): void {
		for (const l of this.#listeners) {
			l.dispose();
		}
		this.#bar.dispose();
		this.#sounding.dispose();
	}
}

// Plays the music, shows where it is, and marks the notes that sound.

import * as path from 'node:path';
import * as vscode from 'vscode';
import { plain } from './plain.ts';
import type { Missing, Playback } from './protocol.ts';
import type { Server } from './server.ts';

/** Muse writes these answers for the user. Others are for the log. */
const forUser = -32803;
const cancelled = -32800;

const clock = (seconds: number) =>
	`${Math.floor(seconds / 60)}:${String(Math.floor(seconds % 60)).padStart(2, '0')}`;

export class Player implements vscode.Disposable {
	readonly #server: Server;
	readonly #log: vscode.LogOutputChannel;
	readonly #bar = vscode.window.createStatusBarItem(vscode.StatusBarAlignment.Left, 10);
	readonly #sounding = vscode.window.createTextEditorDecorationType({
		backgroundColor: new vscode.ThemeColor('editor.findMatchHighlightBackground'),
		borderRadius: '3px',
	});
	readonly #listeners: vscode.Disposable[];
	/** The text that is played, as it was. After a change its places may be wrong. */
	#document: vscode.TextDocument | undefined;
	#changed = new Set<string>();
	/** Pieces that the user wants to hear with the simple sounds. */
	readonly #simple = new Set<string>();
	/** What is heard now, also for tests. */
	now: Playback | undefined;

	constructor(server: Server, log: vscode.LogOutputChannel) {
		this.#server = server;
		this.#log = log;
		this.#bar.name = 'Muse';
		this.#bar.command = 'muse.stop';
		this.#bar.tooltip = 'Stop the music';
		this.#listeners = [
			server.onPlayback((p) => this.#show(p)),
			server.onDidChange(() => {
				if (!server.running) {
					this.#end();
				}
			}),
			vscode.workspace.onDidChangeTextDocument((e) => {
				if (this.now && e.contentChanges.length > 0) {
					this.#changed.add(e.document.uri.toString());
					this.#mark([]);
				}
			}),
		];
	}

	async play(
		document: vscode.TextDocument,
		at: vscode.Position,
		fromCursor: boolean
	): Promise<void> {
		this.#document = document;
		this.#changed.clear();
		this.#bar.text = '$(loading~spin) Muse is loading the sounds';
		this.#bar.show();
		try {
			const started = await this.#server.play(document, at, fromCursor);
			for (const warning of started.warnings) {
				void vscode.window.showWarningMessage(plain(warning));
			}
			if (started.missing) {
				void this.#offer(document, started.missing);
			}
		} catch (error) {
			if (this.explain(error)) {
				this.#end();
			}
		}
	}

	async stop(): Promise<void> {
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
		const answer = await vscode.window.showInformationMessage(
			`You hear simple sounds for: ${plain(missing.instruments)}. Recorded instruments sound much better.`,
			get
		);
		if (answer !== get) {
			return;
		}
		if (await this.download(document)) {
			void vscode.window.showInformationMessage('The instruments are ready. Play the piece again.');
		} else {
			this.#simple.delete(key);
		}
	}

	/** Downloads the recordings that a file uses. It returns false if that did not work. */
	async download(document: vscode.TextDocument): Promise<boolean> {
		const options = {
			location: vscode.ProgressLocation.Notification,
			title: 'Muse: downloading instruments',
			cancellable: true,
		};
		return vscode.window.withProgress(options, async (progress, cancel) => {
			let done = 0;
			const news = this.#server.onDownload((d) => {
				progress.report({ message: d.instrument, increment: d.percent - done });
				done = d.percent;
			});
			try {
				await this.#server.getSounds(document, cancel);
				return true;
			} catch (error) {
				this.explain(error);
				return false;
			} finally {
				news.dispose();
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
		void vscode.commands.executeCommand('setContext', 'muse.playing', true);
		const title = p.title || path.posix.basename(this.#document?.uri.path ?? '');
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
			if (editor.document.languageId !== 'muse') {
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
		this.#bar.hide();
		this.#mark([]);
		void vscode.commands.executeCommand('setContext', 'muse.playing', false);
	}

	dispose(): void {
		for (const l of this.#listeners) {
			l.dispose();
		}
		this.#bar.dispose();
		this.#sounding.dispose();
	}
}

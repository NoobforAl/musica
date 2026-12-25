// Plays the music, shows where it is, and marks the notes that sound.

import * as path from 'node:path';
import * as vscode from 'vscode';
import { plain } from './plain.ts';
import type { Missing, Playback, Recorded, RecordedList } from './protocol.ts';
import type { Server } from './server.ts';

/** Musica writes these answers for the user. Others are for the log. */
const forUser = -32803;
const cancelled = -32800;

const clock = (seconds: number) =>
	`${Math.floor(seconds / 60)}:${String(Math.floor(seconds % 60)).padStart(2, '0')}`;

/** One line of the list of instruments to download. */
function choice(i: Recorded): vscode.QuickPickItem & { instrument: Recorded } {
	if (i.large) {
		const detail = 'With many more recordings, for the best sound';
		return { label: `${i.name}, large`, description: i.size, detail, instrument: i };
	}
	return { label: i.name, description: i.size, detail: i.from, instrument: i };
}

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
		this.#bar.text = '$(loading~spin) Musica is loading the sounds';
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
		const done = await this.#wait('Musica: downloading instruments', (cancel) =>
			this.#server.getSounds(document, cancel).then(() => true)
		);
		return done ?? false;
	}

	/** Lets the user choose instruments to download, for all pieces. */
	async chooseInstruments(): Promise<void> {
		let list: RecordedList;
		try {
			list = await this.#server.instruments();
		} catch (error) {
			this.explain(error);
			return;
		}
		const items = list.instruments.filter((i) => !i.ready).map(choice);
		if (items.length === 0) {
			void vscode.window.showInformationMessage(
				`All recorded instruments are on this computer (${list.present}).`
			);
			return;
		}
		const chosen = await vscode.window.showQuickPick(items, {
			canPickMany: true,
			matchOnDetail: true,
			title: `Download instruments (${list.present} are on this computer)`,
			placeHolder: 'Choose instruments. The box at the top left chooses all.',
		});
		if (!chosen?.length) {
			return;
		}
		const names = (large: boolean) =>
			chosen.filter((c) => c.instrument.large === large).map((c) => c.instrument.name);
		const done = await this.#wait('Musica: downloading instruments', (cancel) =>
			this.#server.getInstruments(names(false), names(true), cancel)
		);
		if (done) {
			void vscode.window.showInformationMessage('The instruments are ready.');
		}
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
			let done = 0;
			const news = this.#server.onDownload((d) => {
				progress.report({ message: d.instrument, increment: d.percent - done });
				done = d.percent;
			});
			try {
				return await work(cancel);
			} catch (error) {
				this.explain(error);
				return;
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
		void vscode.commands.executeCommand('setContext', 'musica.playing', true);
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
		this.#bar.hide();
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

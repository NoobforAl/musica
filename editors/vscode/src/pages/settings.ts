// The page Musica: Settings: a form for the settings of a piece and of its project. They stay in the
// text. Each change is written there at once, and the page then shows what the text says.

import * as path from 'node:path';
import * as vscode from 'vscode';
import { ask } from '../export.ts';
import { plain } from '../plain.ts';
import type { SettingWish } from '../protocol.ts';
import type { Server } from '../server.ts';
import type { FromSettings, SettingsState, ToSettings } from './messages.ts';
import { Page } from './page.ts';

const body = `<header>
<h1>Settings</h1>
<p class="quiet">Each change is written into your text at once. Undo in the text takes it back.</p>
</header>
<p id="news" role="status" hidden></p>
<main id="form"></main>`;

/** So long the page waits for the next letter that someone writes in the text. */
const pause = 300;

export class SettingsPage implements vscode.Disposable {
	readonly #server: Server;
	readonly #page: Page<ToSettings, FromSettings>;
	readonly #listeners: vscode.Disposable[];
	#document: vscode.TextDocument | undefined;
	/** The piece that the page shows. What the user changes belongs to this one, also if another
	 * file is in front by now. */
	#shown: vscode.TextDocument | undefined;
	#news: string | undefined;
	#turn = 0;
	#timer: NodeJS.Timeout | undefined;
	/** Changes wait for each other, because each one needs the text after the one before. */
	#last: Promise<unknown> = Promise.resolve();
	/** What the page shows, also for tests. */
	state: SettingsState | undefined;

	constructor(extension: vscode.Uri, server: Server) {
		this.#server = server;
		this.#page = new Page(extension, {
			id: 'musica.settings',
			title: 'Musica: Settings',
			script: 'settings.js',
			body,
		});
		this.#listeners = [
			this.#page,
			this.#page.onMessage((m) => void this.answer(m)),
			server.onDidChange(() => void this.refresh()),
			vscode.workspace.onDidSaveTextDocument(({ uri }) => {
				if (uri.path.endsWith('/muse.toml')) {
					void this.refresh();
				}
			}),
			vscode.workspace.onDidChangeTextDocument(({ document }) => {
				if (document === this.#document && this.#page.open) {
					clearTimeout(this.#timer);
					this.#timer = setTimeout(() => void this.refresh(), pause);
				}
			}),
			vscode.window.onDidChangeActiveTextEditor((editor) => {
				const document = editor?.document;
				if (document?.languageId === 'musica' && document !== this.#document) {
					this.#document = document;
					this.#news = undefined;
					void this.refresh();
				}
			}),
		];
	}

	async show(document: vscode.TextDocument | undefined): Promise<void> {
		this.#document = document ?? this.#document;
		this.#news = undefined;
		this.#page.show();
		await this.refresh();
	}

	/** Reads the settings again. Of several answers, only the newest counts. */
	async refresh(): Promise<void> {
		if (!this.#page.open) {
			return;
		}
		const turn = ++this.#turn;
		const document = this.#document;
		const state: SettingsState = {};
		let news = this.#news;
		if (document) {
			state.piece = path.posix.basename(document.uri.path);
			try {
				state.settings = await this.#server.settings(document);
				if (state.settings.project) {
					const file = this.#server.uri(state.settings.project.file);
					state.file = vscode.workspace.asRelativePath(file);
				}
			} catch (error) {
				news = (error as Error).message;
			}
		}
		if (news) {
			state.news = news;
		}
		if (turn === this.#turn) {
			this.state = state;
			this.#shown = document;
			this.#page.send({ type: 'state', state });
		}
	}

	async answer(m: FromSettings): Promise<void> {
		const document = this.#shown;
		if (m.type === 'ready') {
			await this.refresh();
		} else if (m.type === 'open') {
			await this.#open();
		} else if (document && m.type === 'code') {
			await vscode.window.showTextDocument(document.uri);
		} else if (document && m.type === 'set') {
			this.#news = undefined;
			try {
				await this.set(document, m.wish);
			} catch (error) {
				this.#news = (error as Error).message;
			}
			await this.refresh();
		}
	}

	/** Writes one change into the text. */
	set(document: vscode.TextDocument, wish: SettingWish): Promise<void> {
		const next = this.#last.then(() => this.#set(document, wish));
		this.#last = next.catch(() => undefined);
		return next;
	}

	async #set(document: vscode.TextDocument, wish: SettingWish): Promise<void> {
		if (wish.of === 'project') {
			// Musica reads the muse.toml on the disk, so changes in the editor must be there first.
			const { project } = await this.#server.settings(document);
			if (project) {
				const file = this.#server.uri(project.file).toString();
				const open = vscode.workspace.textDocuments.find((d) => d.uri.toString() === file);
				if (open?.isDirty) {
					await open.save();
				}
			}
		}
		if (!(await this.#server.set(document, wish))) {
			throw new Error('The text changed in the meantime, or was closed. Please try again.');
		}
	}

	/** Turns a warning off for all pieces of the project. */
	async turnOff(document: vscode.TextDocument, code: string): Promise<void> {
		try {
			await this.set(document, { of: 'project', field: `lint.severity.${code}`, value: 'off' });
		} catch (error) {
			const open = 'Open muse.toml';
			if ((await ask.error(plain((error as Error).message), open)) === open) {
				this.#shown = document;
				await this.#open();
			}
			return;
		}
		const open = 'Open Settings';
		const text = `${code} is off in this project now.`;
		if ((await ask.tell(text, open)) === open) {
			await this.show(document);
		}
	}

	async #open(): Promise<void> {
		if (!this.#shown) {
			return;
		}
		const { project } = await this.#server.settings(this.#shown);
		if (project?.exists) {
			await vscode.window.showTextDocument(this.#server.uri(project.file));
		}
	}

	dispose(): void {
		clearTimeout(this.#timer);
		for (const l of this.#listeners) {
			l.dispose();
		}
	}
}

/** A warning can be turned off for the whole project. */
export const turnOffWarnings: vscode.CodeActionProvider = {
	provideCodeActions(document, _range, { diagnostics }) {
		if (document.isUntitled) {
			return []; // there is no project yet
		}
		const codes = new Map<string, vscode.Diagnostic[]>();
		for (const d of diagnostics) {
			// Mistakes have codes with E, and notes of the compiler W or I. Only rules can be off.
			if (d.source === 'musica' && typeof d.code === 'string' && /^[PATMS]\d+$/.test(d.code)) {
				codes.set(d.code, [...(codes.get(d.code) ?? []), d]);
			}
		}
		return [...codes].map(([code, about]) => {
			const title = `Turn ${code} off in the whole project`;
			const action = new vscode.CodeAction(title, vscode.CodeActionKind.QuickFix);
			action.diagnostics = about;
			action.command = { command: 'musica.turnOff', title, arguments: [document.uri, code] };
			return action;
		});
	},
};

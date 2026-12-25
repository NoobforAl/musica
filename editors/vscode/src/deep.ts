// The deep check: how the music is built. It runs only when the user asks for it, and says when
// its result no longer fits the text.

import * as vscode from 'vscode';
import { ask } from './export.ts';
import type { Player } from './player.ts';
import { prepare } from './result/deep.ts';
import type { ResultPanel } from './result/panel.ts';
import type { Server } from './server.ts';

const capital = (name: string) => name.charAt(0).toUpperCase() + name.slice(1);

export class DeepCheck implements vscode.Disposable {
	readonly #server: Server;
	readonly #panel: ResultPanel;
	readonly #player: Player;
	readonly #underlined = vscode.languages.createDiagnosticCollection('musica-deep');
	/** The files that each result was made from. A change in one of them makes it an old one. */
	readonly #files = new Map<string, { document: vscode.TextDocument; files: Set<string> }>();
	readonly #listeners: vscode.Disposable[];

	constructor(server: Server, panel: ResultPanel, player: Player) {
		this.#server = server;
		this.#panel = panel;
		this.#player = player;
		this.#listeners = [
			vscode.workspace.onDidChangeTextDocument(({ document, contentChanges }) => {
				if (contentChanges.length > 0) {
					this.#changed(document.uri);
				}
			}),
			vscode.workspace.onDidSaveTextDocument(({ uri }) => {
				if (uri.path.endsWith('/muse.toml')) {
					this.#changed();
				}
			}),
			vscode.workspace.onDidCloseTextDocument((document) => this.forget(document)),
			panel.onCheck((style) => {
				if (!panel.document) {
					return;
				}
				if (style === undefined) {
					this.forget(panel.document);
				} else {
					void this.run(panel.document, style);
				}
			}),
		];
	}

	/** Checks a file, and shows the result in the text and below the paper. Without a style, the
	 * user chooses one. */
	async run(document: vscode.TextDocument, wanted?: string): Promise<void> {
		try {
			const { styles, usual } = await this.#server.styles(document);
			let style = wanted;
			if (!style) {
				const items = styles
					.map(({ name, about }) => ({ label: capital(name), detail: about, name }))
					.sort((a, b) => Number(b.name === usual) - Number(a.name === usual));
				style = (await ask.pick(items, 'Which style should Musica compare the music with?'))?.name;
			}
			if (!style) {
				return;
			}
			const text = document.getText();
			const { version } = document;
			const chosen = style;
			const result = await vscode.window.withProgress(
				{
					location: vscode.ProgressLocation.Notification,
					title: 'Musica: checking how the music is built',
					cancellable: true,
				},
				(_, cancel) => this.#server.deep(document, chosen, cancel)
			);
			const key = document.uri.toString();
			const files = new Set(result.files.map((f) => this.#server.uri(f).toString()));
			this.#files.set(key, { document, files: files.add(key) });
			const found = await this.#server.diagnostics(result.findings);
			if (this.#panel.document !== document || this.#panel.layout === 'code') {
				await this.#panel.show(document);
			}
			const deep = prepare(result, styles, text);
			deep.view.old = document.version !== version;
			if (!deep.view.old) {
				this.#underlined.set(document.uri, found);
			}
			this.#panel.setDeep(document, deep);
		} catch (error) {
			this.#player.explain(error);
		}
	}

	/** Without a file, everything has changed. */
	#changed(uri?: vscode.Uri): void {
		for (const { document, files } of this.#files.values()) {
			if (!uri || files.has(uri.toString())) {
				this.#underlined.delete(document.uri); // the places may be wrong now
				this.#panel.ageDeep(document);
			}
		}
	}

	forget(document: vscode.TextDocument): void {
		if (this.#files.delete(document.uri.toString())) {
			this.#underlined.delete(document.uri);
			this.#panel.setDeep(document, undefined);
		}
	}

	dispose(): void {
		for (const l of this.#listeners) {
			l.dispose();
		}
		this.#underlined.dispose();
	}
}

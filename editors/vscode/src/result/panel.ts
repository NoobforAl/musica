// The panel beside the text that shows the result, and follows the file being edited.

import { randomBytes } from 'node:crypto';
import * as path from 'node:path';
import * as vscode from 'vscode';
import { draw } from './draw.ts';
import type { FromPage, ToPage } from './messages.ts';
import type { Music } from './music.ts';

/** What compiling a file gave: the music, or what to tell the user instead. */
export type Compiled = { music: Music } | { problem: string };

export interface Compiler {
	compile(document: vscode.TextDocument): Promise<Compiled>;
	/** True if it can read changes that are not saved. */
	readonly live: boolean;
}

const typingPause = 250; // milliseconds

export class ResultPanel implements vscode.Disposable {
	static readonly viewType = 'muse.result';
	readonly #compiler: Compiler;
	readonly #extension: vscode.Uri;
	readonly #listeners: vscode.Disposable[];
	#panel: vscode.WebviewPanel | undefined;
	#document: vscode.TextDocument | undefined;
	#timer: NodeJS.Timeout | undefined;
	#turn = 0;
	#music: Music | undefined;
	/** What the page shows, sent again when the page is loaded again. */
	#shown: ToPage[] = [];

	constructor(extension: vscode.Uri, compiler: Compiler) {
		this.#extension = extension;
		this.#compiler = compiler;
		this.#listeners = [
			vscode.workspace.onDidChangeTextDocument((e) => {
				if (e.document === this.#document) {
					this.#edited(e.contentChanges.length > 0);
				}
			}),
			// A saved file can be one that the shown file uses.
			vscode.workspace.onDidSaveTextDocument((d) => {
				if (d.languageId === 'muse') {
					void this.refresh();
				}
			}),
			vscode.window.onDidChangeActiveTextEditor((editor) => {
				if (this.#panel && editor?.document.languageId === 'muse') {
					void this.#follow(editor.document);
				}
			}),
			vscode.window.onDidChangeTextEditorSelection((e) => {
				if (e.textEditor.document.languageId === 'muse') {
					this.#cursor(e.textEditor);
				}
			}),
		];
	}

	/** What the page shows now, for tests. */
	get shown(): readonly ToPage[] {
		return this.#shown;
	}

	async show(document: vscode.TextDocument): Promise<void> {
		if (this.#panel) {
			this.#panel.reveal(undefined, true);
		} else {
			this.#open();
		}
		await this.#follow(document);
	}

	async refresh(): Promise<void> {
		clearTimeout(this.#timer);
		const document = this.#document;
		if (!this.#panel || !document) {
			return;
		}
		const turn = ++this.#turn;
		const compiled = await this.#compiler.compile(document);
		// A newer request, another file or a closed panel makes this answer useless.
		if (turn !== this.#turn || !this.#panel) {
			return;
		}
		if ('problem' in compiled) {
			this.#send({ type: 'problem', text: compiled.problem });
			return;
		}
		this.#music = compiled.music;
		let svg = '';
		let note = 'This file has no composition, so there is nothing to show.';
		if (compiled.music.pieces?.length) {
			svg = draw(compiled.music);
			note = this.#staleNote();
		}
		this.#shown = [];
		this.#send({ type: 'picture', svg, note });
		const editor = vscode.window.visibleTextEditors.find((e) => e.document === document);
		if (editor) {
			this.#cursor(editor);
		}
	}

	async save(): Promise<void> {
		if (!this.#music?.pieces?.length || !this.#document) {
			void vscode.window.showInformationMessage('Open the result of a piece first, then save it.');
			return;
		}
		const svg = draw(this.#music, { forFile: true });
		const { uri } = this.#document;
		let defaultUri: vscode.Uri | undefined;
		if (uri.scheme === 'file') {
			defaultUri = uri.with({ path: `${uri.path.replace(/\.muse$/, '')}.svg` });
		}
		const target = await vscode.window.showSaveDialog({
			defaultUri,
			filters: { 'SVG image': ['svg'] },
		});
		if (target) {
			await vscode.workspace.fs.writeFile(target, new TextEncoder().encode(svg));
		}
	}

	dispose(): void {
		clearTimeout(this.#timer);
		this.#panel?.dispose();
		for (const l of this.#listeners) {
			l.dispose();
		}
	}

	async #follow(document: vscode.TextDocument): Promise<void> {
		if (document !== this.#document) {
			this.#document = document;
			this.#music = undefined;
			this.#shown = [];
			this.#send({ type: 'picture', svg: '', note: '' });
			if (this.#panel) {
				this.#panel.title = `Result: ${path.posix.basename(document.uri.path)}`;
			}
		}
		await this.refresh();
	}

	/** VS Code also calls this without new text, when the file becomes unsaved. */
	#edited(newText: boolean): void {
		if (!this.#panel) {
			return;
		}
		if (this.#compiler.live) {
			if (!newText) {
				return;
			}
			clearTimeout(this.#timer);
			this.#timer = setTimeout(() => void this.refresh(), typingPause);
			return;
		}
		const picture = this.#shown.find((m) => m.type === 'picture');
		if (picture && picture.note !== this.#staleNote()) {
			this.#send({ ...picture, note: this.#staleNote() });
		}
	}

	#staleNote(): string {
		if (this.#document?.isDirty && !this.#compiler.live) {
			return 'Save the file to update the picture.';
		}
		return '';
	}

	#cursor(editor: vscode.TextEditor): void {
		if (!this.#panel) {
			return;
		}
		this.#send({
			type: 'cursor',
			file: editor.document.uri.fsPath,
			line: editor.selection.active.line + 1,
		});
	}

	#send(message: ToPage): void {
		this.#shown = [...this.#shown.filter((m) => m.type !== message.type), message];
		void this.#panel?.webview.postMessage(message);
	}

	#open(): void {
		const files = ['dist', 'media'].map((f) => vscode.Uri.joinPath(this.#extension, f));
		const panel = vscode.window.createWebviewPanel(
			ResultPanel.viewType,
			'Result',
			{ viewColumn: vscode.ViewColumn.Beside, preserveFocus: true },
			{ enableScripts: true, localResourceRoots: files }
		);
		this.#panel = panel;
		panel.onDidDispose(() => {
			this.#panel = undefined;
			this.#document = undefined;
			this.#music = undefined;
			this.#shown = [];
		});
		panel.webview.onDidReceiveMessage((message: FromPage) => {
			if (message.type === 'ready') {
				for (const m of this.#shown) {
					void panel.webview.postMessage(m);
				}
			} else {
				void openLine(message.file, message.line);
			}
		});
		panel.webview.html = this.#page(panel.webview);
	}

	#page(webview: vscode.Webview): string {
		const url = (...parts: string[]) =>
			webview.asWebviewUri(vscode.Uri.joinPath(this.#extension, ...parts));
		const nonce = randomBytes(16).toString('base64');
		const allowed = `default-src 'none'; style-src ${webview.cspSource}; script-src 'nonce-${nonce}'`;
		return `<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta http-equiv="Content-Security-Policy" content="${allowed}">
<link rel="stylesheet" href="${url('media', 'result.css')}">
<title>Result</title>
</head>
<body>
<header>
<button id="smaller" title="Smaller" aria-label="Smaller">−</button>
<button id="larger" title="Larger" aria-label="Larger">+</button>
<span id="note" role="status"></span>
</header>
<pre id="problem" role="alert" hidden></pre>
<main id="picture"></main>
<script nonce="${nonce}" src="${url('dist', 'view.js')}"></script>
</body>
</html>`;
	}
}

async function openLine(file: string, line: number): Promise<void> {
	const uri = vscode.Uri.file(file);
	const open = vscode.window.visibleTextEditors.find((e) => e.document.uri.fsPath === uri.fsPath);
	const at = new vscode.Range(line - 1, 0, line - 1, 0);
	try {
		await vscode.window.showTextDocument(uri, {
			viewColumn: open?.viewColumn ?? vscode.ViewColumn.One,
			selection: at,
		});
	} catch {
		void vscode.window.showWarningMessage(`Muse cannot open ${file}.`);
	}
}

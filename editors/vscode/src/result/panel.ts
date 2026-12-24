// The panel beside the text that shows the result, and follows the file being edited.

import { randomBytes } from 'node:crypto';
import * as path from 'node:path';
import * as vscode from 'vscode';
import { plain } from '../plain.ts';
import type { Playback, ScoreResult } from '../protocol.ts';
import { bytesBefore, placeOf } from './bytes.ts';
import { draw } from './draw.ts';
import type { FromPage, ToPage, View } from './messages.ts';
import type { Music } from './music.ts';

/** What compiling a file gave: the music, or what to tell the user instead. */
export type Compiled = { music: Music } | { problem: string };

export interface Compiler {
	compile(document: vscode.TextDocument): Promise<Compiled>;
	/** Sheet music, or why there is none. */
	score(document: vscode.TextDocument, hand: boolean): Promise<ScoreResult | { problem: string }>;
	/** Sheet music as a page to print. */
	printed(document: vscode.TextDocument, hand: boolean): Promise<string>;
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
	#view: View = 'hand';
	/** The version of the text that the sheet music shows, or -1. */
	#drawn = -1;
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

	setView(view: View): void {
		this.#view = view;
		void this.refresh();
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
		const problem = await this.#show(document, turn);
		if (turn !== this.#turn || !this.#panel) {
			return;
		}
		if (problem !== undefined) {
			this.#blocks(problem);
		}
		const editor = vscode.window.visibleTextEditors.find((e) => e.document === document);
		if (editor) {
			this.#cursor(editor);
		}
	}

	/** Shows the sheet music. If there is none, it returns the reason, which can be empty. */
	async #show(document: vscode.TextDocument, turn: number): Promise<string | undefined> {
		if (this.#view === 'blocks' || !this.#music?.pieces?.length) {
			return '';
		}
		const { version } = document;
		const hand = this.#view === 'hand';
		const score = await this.#compiler.score(document, hand);
		if (turn !== this.#turn || !this.#panel) {
			return undefined;
		}
		if ('problem' in score) {
			return score.problem;
		}
		this.#drawn = version;
		this.#shown = [];
		this.#send({ type: 'score', pages: score.pages, hand, note: score.notes.join(' ') });
		return undefined;
	}

	/** Shows the notes as blocks. */
	#blocks(note: string): void {
		let svg = '';
		let text = 'This file has no composition, so there is nothing to show.';
		if (this.#music?.pieces?.length) {
			svg = draw(this.#music);
			text = note;
		}
		this.#drawn = -1;
		this.#shown = [];
		this.#send({ type: 'picture', svg, note: text });
	}

	/** Marks the printed notes that sound now. */
	follow(now: Playback | undefined): void {
		const document = this.#document;
		if (!this.#panel || !document || this.#drawn !== document.version) {
			return;
		}
		const uri = document.uri.toString();
		const text = document.getText();
		const places = (now?.notes ?? [])
			.filter((n) => vscode.Uri.parse(n.uri).toString() === uri)
			.map((n) => {
				const { line, character } = n.range.start;
				return bytesBefore(text, document.offsetAt(new vscode.Position(line, character)));
			});
		this.#send({ type: 'sounding', places, measure: now?.measure ?? 0 });
	}

	async save(): Promise<void> {
		if (!this.#music?.pieces?.length || !this.#document) {
			void vscode.window.showInformationMessage('Open the result of a piece first, then save it.');
			return;
		}
		const document = this.#document;
		const music = this.#music;
		let kind = { ending: 'svg', filter: 'SVG image' };
		let make = async () => draw(music, { forFile: true });
		if (this.#drawn >= 0) {
			kind = { ending: 'html', filter: 'Sheet music to print in a browser' };
			make = () => this.#compiler.printed(document, this.#view === 'hand');
		}
		const { uri } = document;
		let defaultUri: vscode.Uri | undefined;
		if (uri.scheme === 'file') {
			defaultUri = uri.with({
				path: `${uri.path.replace(/\.muse$/, '')}.${kind.ending}`,
			});
		}
		const target = await vscode.window.showSaveDialog({
			defaultUri,
			filters: { [kind.filter]: [kind.ending] },
		});
		if (!target) {
			return;
		}
		try {
			await vscode.workspace.fs.writeFile(target, new TextEncoder().encode(await make()));
		} catch (error) {
			void vscode.window.showErrorMessage(plain(`Muse cannot save it: ${error}`));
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
			this.#drawn = -1;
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
		if (!this.#panel || !newText) {
			return;
		}
		clearTimeout(this.#timer);
		this.#timer = setTimeout(() => void this.refresh(), typingPause);
	}

	#cursor(editor: vscode.TextEditor): void {
		if (!this.#panel) {
			return;
		}
		const { document, selection } = editor;
		const line = document.lineAt(selection.active.line);
		let text = '';
		if (document === this.#document) {
			text = document.getText();
		}
		this.#send({
			type: 'cursor',
			file: document.uri.fsPath,
			line: line.lineNumber + 1,
			from: bytesBefore(text, document.offsetAt(line.range.start)),
			to: bytesBefore(text, document.offsetAt(line.range.end)),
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
			switch (message.type) {
				case 'ready':
					for (const m of this.#shown) {
						void panel.webview.postMessage(m);
					}
					break;
				case 'view':
					this.setView(message.view);
					break;
				case 'open':
					void openLine(message.file, message.line);
					break;
				case 'note':
					void this.openNote(message.from, message.to);
					break;
			}
		});
		panel.webview.html = this.#page(panel.webview);
	}

	/** Selects the text of a printed note. */
	async openNote(from: number, to: number): Promise<void> {
		const document = this.#document;
		if (!document || this.#drawn !== document.version) {
			return; // the text changed, and new sheet music is on its way
		}
		const [start, end] = placeOf(document.getText(), from, to);
		const open = vscode.window.visibleTextEditors.find((e) => e.document === document);
		await vscode.window.showTextDocument(document, {
			viewColumn: open?.viewColumn ?? vscode.ViewColumn.One,
			selection: new vscode.Range(document.positionAt(start), document.positionAt(end)),
		});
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
<select id="view" aria-label="How to show the music">
<option value="hand">Handwritten</option>
<option value="score">Printed</option>
<option value="blocks">Blocks</option>
</select>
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
		void vscode.window.showWarningMessage(plain(`Muse cannot open ${file}.`));
	}
}

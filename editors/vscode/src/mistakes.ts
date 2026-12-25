// Shows mistakes in the text itself, as soon as a file is open: the message at the end of its
// line, and how many there are in the status bar.

import * as vscode from 'vscode';
import { count, type Found, texts } from './lines.ts';

const setting = 'showMistakesInText';

export class Mistakes implements vscode.Disposable {
	readonly #error = style('editorError.foreground');
	readonly #warning = style('editorWarning.foreground');
	readonly #status = vscode.window.createStatusBarItem(
		'musica.mistakes',
		vscode.StatusBarAlignment.Left
	);
	readonly #listeners: vscode.Disposable[];
	/** What each open text shows now, for tests. */
	readonly shown = new Map<string, Found[]>();

	constructor() {
		this.#status.name = 'Musica Mistakes';
		this.#status.command = {
			command: 'editor.action.marker.next',
			title: 'Go to the Next Mistake',
		};
		this.#status.tooltip = 'Go to the next mistake';
		const all = () => this.#showAll();
		this.#listeners = [
			vscode.languages.onDidChangeDiagnostics(all),
			vscode.window.onDidChangeVisibleTextEditors(all),
			vscode.window.onDidChangeActiveTextEditor(all),
			vscode.workspace.onDidChangeConfiguration((e) => {
				if (e.affectsConfiguration(`musica.${setting}`)) {
					all();
				}
			}),
		];
		all();
	}

	get status(): string {
		return this.#status.text;
	}

	#showAll(): void {
		this.shown.clear();
		for (const editor of vscode.window.visibleTextEditors) {
			if (editor.document.languageId === 'musica') {
				this.#show(editor);
			}
		}
		const active = vscode.window.activeTextEditor?.document;
		let text = '';
		if (active?.languageId === 'musica') {
			text = count(read(active));
		}
		this.#status.text = `$(warning) ${text}`;
		if (text) {
			this.#status.show();
		} else {
			this.#status.text = '';
			this.#status.hide();
		}
	}

	#show(editor: vscode.TextEditor): void {
		const { document } = editor;
		let lines: Found[] = [];
		if (vscode.workspace.getConfiguration('musica', document).get(setting, true)) {
			lines = texts(read(document));
		}
		this.shown.set(String(document.uri), lines);
		const paint = (error: boolean) =>
			lines
				.filter((l) => l.error === error && l.line < document.lineCount)
				.map((l) => ({
					range: document.lineAt(l.line).range,
					renderOptions: { after: { contentText: l.message } },
				}));
		editor.setDecorations(this.#error, paint(true));
		editor.setDecorations(this.#warning, paint(false));
	}

	dispose(): void {
		for (const d of [...this.#listeners, this.#error, this.#warning, this.#status]) {
			d.dispose();
		}
	}
}

function style(color: string): vscode.TextEditorDecorationType {
	return vscode.window.createTextEditorDecorationType({
		after: { color: new vscode.ThemeColor(color), margin: '0 0 0 2em', fontStyle: 'italic' },
		rangeBehavior: vscode.DecorationRangeBehavior.ClosedOpen,
	});
}

function read(document: vscode.TextDocument): Found[] {
	return vscode.languages
		.getDiagnostics(document.uri)
		.filter((d) => d.severity <= vscode.DiagnosticSeverity.Warning)
		.map((d) => ({
			line: d.range.start.line,
			error: d.severity === vscode.DiagnosticSeverity.Error,
			message: d.message,
		}));
}

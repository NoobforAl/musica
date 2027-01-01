// Counts the beats of the line with the cursor while someone writes: 3 of 4 beats. It stands
// quietly at the end of that line only.

import * as vscode from 'vscode';
import type { Mistakes } from './mistakes.ts';
import type { Server } from './server.ts';

const setting = 'showBeats';
/** So that fast typing does not ask for every letter. */
const pause = 40;

export class BeatsCounter implements vscode.Disposable {
	readonly #server: Server;
	readonly #mistakes: Mistakes;
	readonly #style = vscode.window.createTextEditorDecorationType({
		after: {
			color: new vscode.ThemeColor('editorCodeLens.foreground'),
			margin: '0 0 0 2em',
		},
		rangeBehavior: vscode.DecorationRangeBehavior.ClosedOpen,
	});
	readonly #listeners: vscode.Disposable[];
	#timer: NodeJS.Timeout | undefined;
	#turn = 0;
	#editor: vscode.TextEditor | undefined;
	/** What it shows now, for tests. */
	text = '';

	constructor(server: Server, mistakes: Mistakes) {
		this.#server = server;
		this.#mistakes = mistakes;
		const soon = () => this.#soon();
		this.#listeners = [
			vscode.window.onDidChangeTextEditorSelection(soon),
			vscode.window.onDidChangeActiveTextEditor(soon),
			// The server has read the text again, perhaps because another file changed.
			vscode.languages.onDidChangeDiagnostics(soon),
			server.onDidChange(soon),
			vscode.workspace.onDidChangeConfiguration((e) => {
				if (e.affectsConfiguration(`musica.${setting}`)) {
					soon();
				}
			}),
		];
	}

	#soon(): void {
		clearTimeout(this.#timer);
		this.#timer = setTimeout(() => void this.#count(), pause);
	}

	async #count(): Promise<void> {
		const turn = ++this.#turn;
		const editor = vscode.window.activeTextEditor;
		const document = editor?.document;
		if (
			!editor ||
			document?.languageId !== 'musica' ||
			!vscode.workspace.getConfiguration('musica', document).get(setting, true) ||
			!this.#server.running
		) {
			this.#clear();
			return;
		}
		const { active } = editor.selection;
		const { version } = document;
		const beats = await this.#server.beats(document, active).catch(() => null);
		if (turn !== this.#turn || version !== document.version) {
			return; // a newer question is on its way
		}
		if (!beats || editor !== vscode.window.activeTextEditor) {
			this.#clear();
			return;
		}
		if (this.#editor !== editor) {
			this.#clear();
		}
		this.#editor = editor;
		this.text = beats.text;
		this.#mistakes.countAt(document, active.line);
		editor.setDecorations(this.#style, [
			{
				range: document.lineAt(active.line).range,
				renderOptions: { after: { contentText: beats.text } },
			},
		]);
	}

	#clear(): void {
		this.text = '';
		this.#editor?.setDecorations(this.#style, []);
		this.#editor = undefined;
		this.#mistakes.countAt();
	}

	dispose(): void {
		clearTimeout(this.#timer);
		for (const l of this.#listeners) {
			l.dispose();
		}
		this.#style.dispose();
	}
}

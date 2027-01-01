// Changes notes that are written already: with keys, from a menu, and from the bar on the paper.
// The server works out the new text. Each change is one step for undo.

import * as vscode from 'vscode';
import { ask } from './export.ts';
import { plain } from './plain.ts';
import type { Changed, NoteAction, NoteInfo } from './protocol.ts';
import type { Server } from './server.ts';

/** What the menu says, with the command that has a key for it. */
const actions: {
	action: NoteAction;
	label: string;
	needs: 'pitch' | 'loud' | 'rest' | 'length';
}[] = [
	{ action: 'up', label: '$(arrow-up) One step higher in the key', needs: 'pitch' },
	{ action: 'down', label: '$(arrow-down) One step lower in the key', needs: 'pitch' },
	{ action: 'octaveUp', label: '$(fold-up) One octave higher', needs: 'pitch' },
	{ action: 'octaveDown', label: '$(fold-down) One octave lower', needs: 'pitch' },
	{ action: 'halfUp', label: '$(chevron-up) Half a step higher', needs: 'pitch' },
	{ action: 'halfDown', label: '$(chevron-down) Half a step lower', needs: 'pitch' },
	{ action: 'longer', label: '$(add) Longer', needs: 'length' },
	{ action: 'shorter', label: '$(remove) Shorter', needs: 'length' },
	{ action: 'louder', label: '$(unmute) Louder', needs: 'loud' },
	{ action: 'softer', label: '$(mute) Softer', needs: 'loud' },
	{ action: 'rest', label: '$(circle-slash) Make it a rest', needs: 'rest' },
];

/** The actions that the notes allow, and then their marks. */
export function possible(note: NoteInfo): { action: string; label: string }[] {
	const can = {
		pitch: note.pitch === '',
		loud: note.loud !== '',
		rest: note.rest,
		length: true,
	};
	return [
		...actions.filter((a) => can[a.needs]),
		...note.marks.map(({ mark, on }) => {
			let sign = '$(blank)';
			if (on) {
				sign = '$(check)';
			}
			return { action: mark, label: `${sign} ${mark}` };
		}),
	];
}

/** A change that was made. before is where the notes began in the old text. */
export interface Change extends Changed {
	document: vscode.TextDocument;
	before: number;
}

export class Changer implements vscode.Disposable {
	readonly #server: Server;
	readonly #changed = new vscode.EventEmitter<Change>();
	/** The same notes are at another place of the text now. */
	readonly onDidChange = this.#changed.event;
	/** Changes wait for each other, because a key can be held down. */
	#last: Promise<unknown> = Promise.resolve();

	constructor(server: Server) {
		this.#server = server;
	}

	/** Changes the notes at a place, and says where they are then. It is undefined if the change is
	 * not possible. The place is asked for when it is the turn of this change, and without one
	 * nothing happens: the notes are no longer chosen. */
	change(
		document: vscode.TextDocument,
		range: () => vscode.Range | undefined,
		action: string,
		measure?: number
	): Promise<Changed | undefined> {
		const next = this.#last.then(() => this.#change(document, range(), action, measure));
		this.#last = next.catch(() => undefined);
		return next;
	}

	async #change(
		document: vscode.TextDocument,
		range: vscode.Range | undefined,
		action: string,
		measure?: number
	): Promise<Changed | undefined> {
		this.said = '';
		if (!range || document.isClosed) {
			return;
		}
		const { version } = document;
		const before = document.offsetAt(range.start);
		try {
			const changed = await this.#server.change(document, range, action, measure);
			if (document.version !== version || !(await this.#server.edit(document, changed.edits))) {
				return;
			}
			this.#changed.fire({ document, before, ...changed });
			return changed;
		} catch (error) {
			this.#explain(error);
			return;
		}
	}

	/** Changes the notes that are selected in the text, and keeps them selected. */
	async selected(action: string, editor = vscode.window.activeTextEditor): Promise<void> {
		if (editor?.document.languageId !== 'musica') {
			return;
		}
		let empty = true;
		const changed = await this.change(
			editor.document,
			() => {
				empty = editor.selection.isEmpty;
				return editor.selection;
			},
			action
		);
		if (changed) {
			const { start, end } = changed.range;
			const first = new vscode.Position(start.line, start.character);
			let last = new vscode.Position(end.line, end.character);
			if (empty) {
				last = first;
			}
			editor.selection = new vscode.Selection(first, last);
		}
	}

	/** Shows all that can be done with the selected notes. */
	async choose(): Promise<void> {
		const editor = vscode.window.activeTextEditor;
		if (editor?.document.languageId !== 'musica') {
			return;
		}
		try {
			const note = await this.#server.note(editor.document, editor.selection);
			const title = [note.title, note.hint].filter(Boolean).join('  ·  ');
			const chosen = await ask.pick(possible(note), plain(title));
			if (chosen) {
				await this.selected(chosen.action, editor); // also if another file is in front now
			}
		} catch (error) {
			this.#explain(error);
		}
	}

	/** Says quietly why something is not possible: with a key, it can happen often. */
	#explain(error: unknown): void {
		let text = String(error);
		if (error instanceof Error) {
			text = error.message;
		}
		vscode.window.setStatusBarMessage(`$(info) ${plain(text)}`, 8000);
		this.said = text;
	}

	/** The last explanation, for tests. */
	said = '';

	dispose(): void {
		this.#changed.dispose();
	}
}

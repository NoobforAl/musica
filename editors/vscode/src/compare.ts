// Shows what is different between two sound files, as `musica compare` does.

import * as vscode from 'vscode';
import { ask } from './export.ts';
import { plain } from './plain.ts';
import { type Program, run } from './program.ts';

const filters = { Sound: ['wav', 'mp3', 'flac', 'ogg', 'opus', 'm4a'] };

export class Comparer implements vscode.Disposable {
	#output: vscode.OutputChannel | undefined;

	/** Asks for two files and shows the result, which it also returns. */
	async run(program: Program | string): Promise<string | undefined> {
		if (typeof program === 'string') {
			void vscode.window.showErrorMessage(plain(program));
			return;
		}
		const [before] = (await ask.open('Choose the First Sound', filters)) ?? [];
		const [after] = (before && (await ask.open('Choose the Second Sound', filters))) ?? [];
		if (!before || !after) {
			return;
		}
		const stop = new AbortController();
		const { code, stdout, stderr } = await vscode.window.withProgress(
			{
				location: vscode.ProgressLocation.Notification,
				title: 'Musica: listening to both files',
				cancellable: true,
			},
			(_, cancel) => {
				cancel.onCancellationRequested(() => stop.abort());
				return run(program.command, ['compare', before.fsPath, after.fsPath], stop.signal);
			}
		);
		if (stop.signal.aborted) {
			return;
		}
		if (code !== 0) {
			void vscode.window.showErrorMessage(plain(stderr.trim() || 'Musica could not compare them.'));
			return;
		}
		// The program says what to write in a terminal. Here there is a page for it.
		const text = stdout.replace('musica models get judge', 'open Musica: Downloads, Models');
		this.#output ??= vscode.window.createOutputChannel('Musica: Two Sounds');
		this.#output.replace(`Before: ${before.fsPath}\nAfter:  ${after.fsPath}\n\n${text}`);
		this.#output.show();
		return text;
	}

	dispose(): void {
		this.#output?.dispose();
	}
}

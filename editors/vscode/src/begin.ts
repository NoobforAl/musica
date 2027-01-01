// Two ways to begin: with a file from another program, and with a folder for a new project.

import * as path from 'node:path';
import * as vscode from 'vscode';
import { ask } from './export.ts';
import { plain } from './plain.ts';
import type { Player } from './player.ts';
import { type Program, run } from './program.ts';
import type { Server } from './server.ts';

const notes = ['musicxml', 'mxl', 'xml', 'mid', 'midi'];
const sound = ['wav', 'mp3', 'flac', 'ogg', 'opus', 'm4a', 'aac', 'aif', 'aiff', 'mp4', 'mov'];
const filters = {
	'Music from other programs': [...notes, ...sound],
	'Sheet music and MIDI': notes,
	Recordings: sound,
};

/** Reads a file and writes a new piece beside it. It returns the address of the piece. */
export async function importMusic(server: Server, player: Player): Promise<vscode.Uri | undefined> {
	const [file] = (await ask.open('Import', filters)) ?? [];
	if (!file) {
		return;
	}
	const wish = { file: file.toString(), tempo: '', meter: '' };
	if (sound.includes(path.posix.extname(file.path).slice(1).toLowerCase())) {
		const tempo = await ask.text(
			'Import a recording (1 of 2): the tempo, if you know it',
			'Quarter notes a minute, such as 96. Or press Enter.',
			(text) => {
				if (text.trim() && !(Number(text) >= 20 && Number(text) <= 400)) {
					return 'Write a number from 20 to 400, or nothing.';
				}
				return;
			}
		);
		if (tempo === undefined) {
			return;
		}
		const meter = await ask.text(
			'Import a recording (2 of 2): the meter, if you know it',
			'Such as 3/4. Or press Enter.',
			(text) => {
				if (text.trim() && !/^\d+\/\d+$/.test(text.trim())) {
					return 'Write it like 3/4, or nothing.';
				}
				return;
			}
		);
		if (meter === undefined) {
			return;
		}
		wish.tempo = tempo.trim();
		wish.meter = meter.trim();
	}
	try {
		const made = await vscode.window.withProgress(
			{
				location: vscode.ProgressLocation.Notification,
				title: plain(`Musica: reading ${path.posix.basename(file.path)}`),
				cancellable: true,
			},
			(_, cancel) => server.importMusic(wish, cancel)
		);
		const piece = server.uri(made.file);
		const text = `Wrote ${path.posix.basename(piece.path)}. ${made.notes.join(' ')}`;
		void vscode.window.showInformationMessage(plain(text.trim()));
		return piece;
	} catch (error) {
		player.explain(error);
		return;
	}
}

/** Makes a folder ready for a new project, as `musica init` does. */
export async function newProject(program: Program | string): Promise<vscode.Uri | undefined> {
	if (typeof program === 'string') {
		void vscode.window.showErrorMessage(plain(program));
		return;
	}
	const folder = await ask.folder('Make the Project Here');
	if (!folder) {
		return;
	}
	const { code, stderr } = await run(program.command, ['init', folder.fsPath]);
	if (code !== 0) {
		void vscode.window.showErrorMessage(plain(stderr.trim() || 'Musica could not write there.'));
		return;
	}
	if (!vscode.workspace.getWorkspaceFolder(folder)) {
		const open = 'Open the Folder';
		void vscode.window
			.showInformationMessage(plain(`Your project is in ${folder.fsPath}.`), open)
			.then((answer) => {
				if (answer === open) {
					void vscode.commands.executeCommand('vscode.openFolder', folder);
				}
			});
	}
	return vscode.Uri.joinPath(folder, 'song.muse');
}

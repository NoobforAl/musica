// Saves the music: as sheet music on paper, or as sound.

import * as path from 'node:path';
import * as vscode from 'vscode';
import { plain } from './plain.ts';
import type { Player } from './player.ts';
import type { ResultPanel } from './result/panel.ts';
import { pdf } from './result/pdf.ts';
import { sizeOf } from './result/sheet.ts';
import type { Server } from './server.ts';

export type Kind = 'png' | 'pdf' | 'svg' | 'html' | 'sound';

const kinds: (vscode.QuickPickItem & { as: Kind })[] = [
	{ as: 'png', label: '$(file-media) PNG Image', description: 'one picture for each page' },
	{ as: 'pdf', label: '$(file-pdf) PDF', description: 'all pages in one file' },
	{ as: 'svg', label: '$(symbol-color) SVG Image', description: 'sharp at any size' },
	{ as: 'html', label: '$(globe) Web Page', description: 'to open and print in a browser' },
	{ as: 'sound', label: '$(unmute) Sound', description: 'wav, mp3, flac, ogg, opus or m4a' },
];

const paperFilters: Record<Exclude<Kind, 'sound'>, Record<string, string[]>> = {
	png: { 'PNG image': ['png'] },
	pdf: { PDF: ['pdf'] },
	svg: { 'SVG image': ['svg'] },
	html: { 'Web page': ['html'] },
};
const soundFilters = {
	'WAV, best quality': ['wav'],
	'MP3, small': ['mp3'],
	'FLAC, best quality and smaller': ['flac'],
	'Ogg Vorbis': ['ogg'],
	Opus: ['opus'],
	'M4A (AAC)': ['m4a'],
};

const sounds = [
	{
		label: 'As Written',
		description: 'the loudness that you hear in Musica',
		streaming: false,
		players: false,
	},
	{
		label: 'As Loud as on Streaming Services',
		description: '-14 LUFS',
		streaming: true,
		players: false,
	},
	{
		label: 'One File for Each Player',
		description: 'WAV files for another program, and all together',
		streaming: false,
		players: true,
	},
];

/** The questions to the user. Tests answer them instead. */
export const ask = {
	pick: <T extends vscode.QuickPickItem>(items: T[], title: string): Thenable<T | undefined> =>
		vscode.window.showQuickPick(items, { title }),
	file: (
		defaultUri: vscode.Uri | undefined,
		filters: Record<string, string[]>
	): Thenable<vscode.Uri | undefined> => vscode.window.showSaveDialog({ defaultUri, filters }),
	/** Chooses a folder. The dialog can also make a new one. */
	folder: async (title: string): Promise<vscode.Uri | undefined> => {
		const options = { title, openLabel: title, canSelectFolders: true, canSelectFiles: false };
		return (await vscode.window.showOpenDialog(options))?.[0];
	},
	/** Chooses files that exist, or also folders. */
	open: (
		title: string,
		filters: Record<string, string[]>,
		folders = false
	): Thenable<vscode.Uri[] | undefined> =>
		vscode.window.showOpenDialog({
			title,
			openLabel: title,
			filters,
			canSelectFolders: folders,
			canSelectFiles: true,
		}),
	text: (title: string, placeHolder: string, wrong: (text: string) => string | undefined) =>
		vscode.window.showInputBox({ title, placeHolder, validateInput: wrong }),
	/** A question that must be answered. Closing it gives nothing. */
	choose: (text: string, detail: string, ...answers: string[]): Thenable<string | undefined> =>
		vscode.window.showWarningMessage(text, { modal: true, detail }, ...answers),
	/** News that can wait. */
	tell: (text: string, ...answers: string[]): Thenable<string | undefined> =>
		vscode.window.showInformationMessage(text, ...answers),
	error: (text: string, ...answers: string[]): Thenable<string | undefined> =>
		vscode.window.showErrorMessage(text, ...answers),
};

export class Exporter {
	readonly #server: Server;
	readonly #panel: ResultPanel;
	readonly #player: Player;

	constructor(server: Server, panel: ResultPanel, player: Player) {
		this.#server = server;
		this.#panel = panel;
		this.#player = player;
	}

	/** Asks what to save, and saves it. It returns the files. */
	async start(document: vscode.TextDocument, chosen?: Kind): Promise<vscode.Uri[]> {
		const kind = chosen ?? (await ask.pick(kinds, 'Export the music as'))?.as;
		if (!kind) {
			return [];
		}
		try {
			if (kind === 'sound') {
				return await this.#sound(document);
			}
			const files = await this.#paper(document, kind);
			let more = '';
			if (files.length > 1) {
				more = ` and ${files.length - 1} more`;
			}
			void this.#tell(files, more);
			return files;
		} catch (error) {
			this.#player.explain(error);
			return [];
		}
	}

	async #tell([first]: vscode.Uri[], more: string): Promise<void> {
		if (!first) {
			return;
		}
		const text = `Saved ${path.posix.basename(first.path)}${more}`;
		const show = 'Show in Folder';
		const buttons: string[] = [];
		if (first.scheme === 'file') {
			buttons.push(show);
		}
		if ((await vscode.window.showInformationMessage(plain(text), ...buttons)) === show) {
			await vscode.commands.executeCommand('revealFileInOS', first);
		}
	}

	// ---- Paper ----

	async #paper(document: vscode.TextDocument, kind: Exclude<Kind, 'sound'>): Promise<vscode.Uri[]> {
		const hand = await this.#hand();
		if (hand === undefined) {
			return [];
		}
		const drawn = await progress('Musica: drawing the pages', () =>
			this.#server.printed(document, hand, this.#panel.playerOf(document))
		);
		if (!drawn?.page || (kind !== 'html' && !drawn.pages?.length)) {
			throw new Error(
				'This musica is too old to export sheet music. Use the one that comes with it.'
			);
		}
		const target = await ask.file(near(document, kind), paperFilters[kind]);
		if (!target) {
			return [];
		}
		const pages = drawn.pages ?? [];
		if (kind === 'html') {
			return write([[target, drawn.page]]);
		}
		if (kind === 'pdf') {
			const sheets = await this.#paint(pages);
			const title = path.posix.basename(document.uri.path).replace(/\.muse$/, '');
			return write([[target, pdf(title, sheets)]]);
		}
		const files = names(target, pages.length);
		if (files.length > 1 && !(await mayReplace(files))) {
			return [];
		}
		let contents: (string | Uint8Array)[] = pages;
		if (kind === 'png') {
			contents = (await this.#paint(pages)).map((s) => s.png);
		}
		return write(files.map((file, i) => [file, contents[i] ?? '']));
	}

	/** Whether the page looks written by hand: as in the panel, or as the user chooses. */
	async #hand(): Promise<boolean | undefined> {
		if (this.#panel.view !== 'blocks') {
			return this.#panel.view === 'hand';
		}
		const items = [
			{ label: 'Handwritten', description: 'like a page written with a pen', hand: true },
			{ label: 'Printed', description: 'like a printed book', hand: false },
		];
		return (await ask.pick(items, 'Which paper?'))?.hand;
	}

	/** Paints the pages one after the other, because each needs much memory. */
	#paint(pages: string[]) {
		return progress('Musica: painting page', async (report) => {
			const out: { png: Uint8Array; width: number; height: number }[] = [];
			for (const page of pages) {
				report.report({ message: `${out.length + 1} of ${pages.length}` });
				const { width, height, points } = sizeOf(page);
				const png = await this.#panel.paint(page, points.width, points.height);
				out.push({ png, width, height });
			}
			return out;
		});
	}

	// ---- Sound ----

	async #sound(document: vscode.TextDocument): Promise<vscode.Uri[]> {
		let ready = await this.#server.soundReady(document);
		if (!ready) {
			throw new Error('This musica is too old to export sound. Use the one that comes with it.');
		}
		if (ready.engine) {
			const settings = 'Open Settings';
			const text = `To export sound you need the audio engine, musica-engine. ${ready.engine}`;
			if ((await ask.error(plain(text), settings)) === settings) {
				await vscode.commands.executeCommand('workbench.action.openSettings', 'musica.path');
			}
			return [];
		}
		if (ready.missing) {
			const { instruments, size } = ready.missing;
			const download = `Download (${size})`;
			const simple = 'Use Simple Sounds';
			const answer = await ask.choose(
				'Some instruments have no recordings on this computer yet.',
				`${instruments}\n\nRecorded instruments sound much better than the simple sounds.`,
				download,
				simple
			);
			if (!answer || (answer === download && !(await this.#player.download(document)))) {
				return [];
			}
			ready = await this.#server.soundReady(document); // the text may have changed
		}
		let [piece = ''] = ready.pieces;
		if (ready.pieces.length > 1) {
			const items = ready.pieces.map((label) => ({ label }));
			piece = (await ask.pick(items, 'Which piece?'))?.label ?? '';
			if (!piece) {
				return [];
			}
		}
		const how = await ask.pick(sounds, 'Which sound?');
		if (!how) {
			return [];
		}
		const target = await ask.file(near(document, 'wav'), soundFilters);
		if (!target) {
			return [];
		}
		const { streaming, players } = how;
		const wish = { file: String(target), piece, streaming, players, replace: false };
		const save = () =>
			progress(
				'Musica: saving the sound',
				(_, cancel) => this.#server.saveSound(document, wish, cancel),
				true
			);
		let saved = await save();
		if (saved.exist) {
			if (!(await agreed(saved.exist))) {
				return [];
			}
			wish.replace = true;
			saved = await save();
		}
		for (const warning of saved.warnings) {
			void vscode.window.showWarningMessage(plain(warning));
		}
		if (saved.tooLoud) {
			void vscode.window.showWarningMessage(
				'The loudest moments were too loud, so Musica turned them down. For more life, write a softer loudness there, such as f in place of ff, or a lower volume.'
			);
		}
		let more = '';
		if (saved.players) {
			more = ` and ${saved.players} for single players`;
		}
		if (saved.loudness) {
			more += `. Loudness: ${saved.loudness}`;
		}
		void this.#tell([target], more);
		return [target];
	}
}

function progress<T>(
	title: string,
	work: (
		report: vscode.Progress<{ message?: string }>,
		cancel: vscode.CancellationToken
	) => Promise<T>,
	cancellable = false
): Thenable<T> {
	const location = vscode.ProgressLocation.Notification;
	return vscode.window.withProgress({ location, title, cancellable }, work);
}

/** The name of the text with another ending. A text that was never saved has no folder. */
function near(document: vscode.TextDocument, ending: string): vscode.Uri | undefined {
	const { uri } = document;
	if (uri.scheme !== 'file') {
		return undefined;
	}
	return uri.with({ path: `${uri.path.replace(/\.muse$/, '')}.${ending}` });
}

/** Several pages get a number each: song-1.png, song-2.png. */
function names(target: vscode.Uri, count: number): vscode.Uri[] {
	if (count === 1) {
		return [target];
	}
	const ending = path.posix.extname(target.path);
	const start = target.path.slice(0, target.path.length - ending.length);
	return Array.from({ length: count }, (_, i) =>
		target.with({ path: `${start}-${i + 1}${ending}` })
	);
}

/** The dialog asked only about the name without a number. */
async function mayReplace(files: vscode.Uri[]): Promise<boolean> {
	const known: string[] = [];
	for (const file of files) {
		try {
			await vscode.workspace.fs.stat(file);
			known.push(path.posix.basename(file.path));
		} catch {
			// It does not exist yet.
		}
	}
	return known.length === 0 || agreed(known);
}

async function agreed(known: string[]): Promise<boolean> {
	const replace = 'Replace';
	const text = 'Replace the files that exist already?';
	return (await ask.choose(text, known.join('\n'), replace)) === replace;
}

async function write(files: [vscode.Uri, string | Uint8Array][]): Promise<vscode.Uri[]> {
	for (const [file, data] of files) {
		let bytes = data as Uint8Array;
		if (typeof data === 'string') {
			bytes = new TextEncoder().encode(data);
		}
		await vscode.workspace.fs.writeFile(file, bytes);
	}
	return files.map(([file]) => file);
}

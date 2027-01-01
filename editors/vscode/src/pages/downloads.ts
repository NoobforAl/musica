// The page Musica: Downloads: recorded instruments, models, and packages from other people.
// Nothing is downloaded before the user presses a button here.

import * as path from 'node:path';
import * as vscode from 'vscode';
import { ask } from '../export.ts';
import { plain } from '../plain.ts';
import type { Player } from '../player.ts';
import type { AddedPackage } from '../protocol.ts';
import type { Queue } from '../queue.ts';
import type { Server } from '../server.ts';
import type { DownloadsState, FromDownloads, Tab, ToDownloads } from './messages.ts';
import { Page } from './page.ts';

const body = `<header>
<h1>Downloads</h1>
<p class="quiet">Nothing is downloaded before you press a button.</p>
<div class="bar">
<span class="group" role="tablist" aria-label="What to show">
<button role="tab" id="tab-instruments" aria-controls="list" data-tab="instruments">Instruments</button>
<button role="tab" id="tab-models" aria-controls="list" data-tab="models">Models</button>
<button role="tab" id="tab-packages" aria-controls="list" data-tab="packages">Packages</button>
</span>
<input id="search" type="search" placeholder="Search" aria-label="Search">
</div>
<ul id="jobs" aria-label="What is being done"></ul>
</header>
<p id="news" role="status" hidden></p>
<main id="list" role="tabpanel"></main>`;

export class Downloads implements vscode.Disposable {
	readonly #server: Server;
	readonly #player: Player;
	readonly #queue: Queue;
	readonly #page: Page<ToDownloads, FromDownloads>;
	readonly #listeners: vscode.Disposable[];
	#document: vscode.TextDocument | undefined;
	/** The piece that the page shows. After a switch to another file, that is the old one until the
	 * answers for the new one are there. What the user presses belongs to this one. */
	#shown: vscode.TextDocument | undefined;
	#tab: Tab = 'instruments';
	#news: string | undefined;
	#turn = 0;
	/** What the page shows, also for tests. */
	state: DownloadsState | undefined;

	constructor(extension: vscode.Uri, server: Server, player: Player, queue: Queue) {
		this.#server = server;
		this.#player = player;
		this.#queue = queue;
		this.#page = new Page(extension, {
			id: 'musica.downloads',
			title: 'Musica: Downloads',
			script: 'downloads.js',
			body,
		});
		this.#listeners = [
			this.#page,
			this.#page.onMessage((m) => void this.answer(m)),
			queue.onDidChange(() => this.#page.send({ type: 'jobs', jobs: queue.jobs })),
			server.onDidChange(() => void this.refresh()),
			vscode.workspace.onDidGrantWorkspaceTrust(() => void this.refresh()),
			vscode.workspace.onDidSaveTextDocument(({ uri }) => {
				if (uri.path.endsWith('/muse.toml') || uri.toString() === this.#document?.uri.toString()) {
					void this.refresh();
				}
			}),
			vscode.window.onDidChangeActiveTextEditor((editor) => {
				const document = editor?.document;
				if (document?.languageId === 'musica' && document !== this.#document) {
					this.#document = document;
					void this.refresh();
				}
			}),
		];
	}

	/** Opens the page. The packages are those of this piece. */
	async show(document: vscode.TextDocument | undefined, tab?: Tab): Promise<void> {
		this.#document = document ?? this.#document;
		this.#tab = tab ?? this.#tab;
		this.#news = undefined;
		this.#page.show();
		if (tab) {
			this.#page.send({ type: 'tab', tab });
		}
		await this.refresh();
	}

	/** Asks the server again. Of several answers, only the newest counts. */
	async refresh(): Promise<void> {
		if (!this.#page.open) {
			return;
		}
		const turn = ++this.#turn;
		const state: DownloadsState = {
			models: [],
			packages: [],
			trusted: vscode.workspace.isTrusted,
		};
		try {
			[state.sounds, state.models] = await Promise.all([
				this.#server.instruments(),
				this.#server.models(),
			]);
		} catch (error) {
			this.#news = (error as Error).message;
		}
		const document = this.#document;
		await this.#ofPiece(state, document);
		if (this.#news) {
			state.news = this.#news;
		}
		if (turn === this.#turn) {
			this.state = state;
			this.#shown = document;
			this.#page.send({ type: 'state', state });
		}
	}

	async #ofPiece(state: DownloadsState, document?: vscode.TextDocument): Promise<void> {
		if (!document || document.isClosed) {
			state.noPackages = 'Packages belong to a piece. Open a .muse file to see them here.';
			return;
		}
		state.piece = path.posix.basename(document.uri.path);
		try {
			state.packages = await this.#server.packages(document);
		} catch (error) {
			state.noPackages = (error as Error).message;
		}
		try {
			const { missing } = await this.#server.soundReady(document);
			if (missing) {
				state.needs = missing;
			}
		} catch {
			// There are mistakes in the piece, so nobody knows what it needs.
		}
	}

	/** Does what the user pressed. */
	async answer(m: FromDownloads): Promise<void> {
		switch (m.type) {
			case 'ready':
				this.#page.send({ type: 'tab', tab: this.#tab });
				this.#page.send({ type: 'jobs', jobs: this.#queue.jobs });
				await this.refresh();
				break;
			case 'stop':
				this.#queue.stop(m.id);
				break;
			case 'compare':
				await vscode.commands.executeCommand('musica.compareSounds');
				break;
			case 'get':
				await this.#get(m.name, m.large);
				break;
			case 'remove':
				await this.#remove(m.name);
				break;
			case 'update':
				await this.#do(
					'Checking your instruments',
					(cancel) => this.#server.updateInstruments(cancel),
					({ changed }) => {
						if (changed > 0) {
							return `Instruments with new recordings: ${changed}.`;
						}
						return 'All your instruments are up to date.';
					}
				);
				break;
			case 'clean': {
				const where = this.state?.sounds?.folder ?? '';
				const detail = `Musica does not know them: they are from older versions, or you put them there yourself. They are in ${where}`;
				if (await sure('Delete the files that no instrument uses?', detail)) {
					await this.#do(
						'Deleting old files',
						() => this.#server.removeUnused(),
						() => 'The old files are gone.'
					);
				}
				break;
			}
			case 'getModel':
				await this.#do(
					`Model ${m.name}`,
					(cancel) => this.#server.getModel(m.name, cancel),
					() => `The model ${m.name} is ready.`
				);
				break;
			case 'removeModel':
				if (await sure(`Delete the model ${m.name}?`, 'You can download it again.')) {
					await this.#do(
						`Deleting ${m.name}`,
						() => this.#server.removeModel(m.name),
						() => `The model ${m.name} is deleted.`
					);
				}
				break;
			default:
				await this.#withPiece(m);
		}
	}

	async #get(name: string, large: boolean): Promise<void> {
		let title = name;
		if (large) {
			title += ', large';
		}
		const names: [string[], string[]] = [[name], []];
		if (large) {
			names.reverse();
		}
		await this.#do(
			title,
			(cancel) => this.#server.getInstruments(...names, cancel),
			() => `${title}: ready.`
		);
	}

	async #remove(name: string): Promise<void> {
		const one = this.state?.sounds?.instruments.find((i) => i.name === name);
		let detail = 'Your pieces will use a simple sound for it. You can download it again.';
		if (one?.together.length) {
			detail = `${one.together.join(', ')} use the same recordings, so they go too. ${detail}`;
		}
		if (await sure(`Delete the recordings of ${name}?`, detail)) {
			await this.#do(
				`Deleting ${name}`,
				() => this.#server.removeInstruments([name]),
				() => `The recordings of ${name} are deleted.`
			);
		}
	}

	/** What belongs to the piece, and to its folder. */
	async #withPiece(m: FromDownloads): Promise<void> {
		const document = this.#shown;
		if (!document) {
			return;
		}
		const piece = path.posix.basename(document.uri.path);
		if (m.type === 'needed') {
			await this.#do(
				`What ${piece} needs`,
				(cancel) => this.#server.getSounds(document, cancel),
				() => `The instruments of ${piece} are ready. Play it again.`
			);
			return;
		}
		if (!vscode.workspace.isTrusted) {
			return; // the page shows no buttons for this
		}
		if (m.type === 'use') {
			if (await this.#server.usePackage(document, m.use)) {
				await vscode.window.showTextDocument(document, { viewColumn: vscode.ViewColumn.One });
			} else {
				this.#news = `This piece uses "${m.use}" already.`;
				await this.refresh();
			}
			return;
		}
		await saveSettings(document);
		switch (m.type) {
			case 'add':
				await this.#add(document, m.what);
				break;
			case 'choose': {
				const what = await chooseFolder(document);
				if (what) {
					await this.#add(document, what);
				}
				break;
			}
			case 'newer': {
				const project = this.state?.packages.find((p) => p.name === m.name)?.project;
				if (project) {
					await this.#add(document, project);
				}
				break;
			}
			case 'fetch':
				await this.#do(
					'Packages',
					(cancel) => this.#server.fetchPackages(document, cancel),
					() => 'All packages are ready.'
				);
				break;
			case 'removePackage': {
				const detail = `Its folder packages/${m.name} is deleted, and its line in muse.toml.`;
				if (await sure(`Remove ${m.name} from ${piece}?`, detail, 'Remove')) {
					await this.#do(
						`Removing ${m.name}`,
						() => this.#server.removePackage(document, m.name),
						() => `${m.name} is removed.`
					);
				}
				break;
			}
			default:
		}
	}

	async #add(document: vscode.TextDocument, what: string): Promise<void> {
		await this.#do(what, (cancel) => this.#server.addPackage(document, what, cancel), told);
	}

	/** Waits for its turn, does the work, and says how it ended. */
	async #do<T>(
		title: string,
		work: (cancel: vscode.CancellationToken) => Promise<T>,
		good: (done: T) => string
	): Promise<void> {
		this.#news = undefined;
		try {
			this.#news = good(await this.#queue.run(title, work));
		} catch (error) {
			this.#player.explain(error);
		}
		await this.refresh();
	}

	dispose(): void {
		for (const l of this.#listeners) {
			l.dispose();
		}
	}
}

/** What came with a package. */
function told({ name, version, credits, before, same, moved, left }: AddedPackage): string {
	if (same) {
		return `${name} ${version} is the newest version already.`;
	}
	let text = `${name} ${version} by ${credits.authors.join(', ')}, ${credits.licence}, is ready.`;
	if (before === version) {
		text += ' Take care: it has the same version as before, but other contents.';
	} else if (before) {
		text += ` It replaces version ${before}.`;
	}
	if (moved) {
		text += ' Take care: it comes from another place than before.';
	}
	if (left > 0) {
		text += ` ${left} files were left out, because they are not music, sound or text.`;
	}
	return text;
}

async function sure(question: string, detail: string, yes = 'Delete'): Promise<boolean> {
	return (await ask.choose(plain(question), detail, yes)) === yes;
}

/** Musica writes into the muse.toml on the disk, so changes in the editor must be there first. */
async function saveSettings(document: vscode.TextDocument): Promise<void> {
	const file = vscode.Uri.joinPath(document.uri, '..', 'muse.toml').toString();
	await vscode.workspace.textDocuments.find((d) => d.isDirty && d.uri.toString() === file)?.save();
}

/** A folder or a zip file, counted from the piece, so that it also works on another computer. */
async function chooseFolder(document: vscode.TextDocument): Promise<string | undefined> {
	const [chosen] = (await ask.open('Add the Package', { 'Zip file': ['zip'] }, true)) ?? [];
	if (!chosen) {
		return;
	}
	return path.relative(path.dirname(document.uri.fsPath), chosen.fsPath).replaceAll('\\', '/');
}

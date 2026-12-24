import * as vscode from 'vscode';
import { Player } from './player.ts';
import { findProgram, type Program } from './program.ts';
import type { ScoreResult } from './protocol.ts';
import { type Compiled, type Compiler, ResultPanel } from './result/panel.ts';
import { Server } from './server.ts';

/** Joins the parts: one program, one server, one player and one result panel. */
class Muse implements vscode.Disposable, Compiler {
	readonly #context: vscode.ExtensionContext;
	readonly #log = vscode.window.createOutputChannel('Muse', { log: true });
	readonly #status = vscode.languages.createLanguageStatusItem('muse', { language: 'muse' });
	readonly server = new Server(this.#log);
	readonly player = new Player(this.server, this.#log);
	readonly panel: ResultPanel;
	#program: Program | string = 'Muse is starting.';
	#starting: Promise<void> = Promise.resolve();

	constructor(context: vscode.ExtensionContext) {
		this.#context = context;
		this.panel = new ResultPanel(context.extensionUri, this);
		this.#status.name = 'Muse';
		this.server.onDidChange(() => this.#showStatus());
		this.server.onPlayback((p) => this.panel.follow(p));
	}

	/** Finds the program and starts the server, one start at a time. */
	restart(): Promise<void> {
		this.#starting = this.#starting.then(() => this.#start());
		return this.#starting;
	}

	async #start(): Promise<void> {
		await this.server.stop();
		this.#program = await findProgram(this.#context);
		if (typeof this.#program === 'string') {
			this.#log.warn(this.#program);
		} else {
			this.#log.info(`Using ${this.#program.command}, version ${this.#program.version}`);
			try {
				await this.server.start(this.#program);
			} catch (error) {
				this.#log.error(`The language server did not start: ${error}`);
			}
		}
		this.#showStatus();
		await this.panel.refresh();
	}

	async compile(document: vscode.TextDocument): Promise<Compiled> {
		if (typeof this.#program === 'string') {
			return { problem: this.#program };
		}
		try {
			const music = await this.server.music(document);
			if (music) {
				return { music };
			}
			return { problem: 'There are mistakes in the music. They are underlined in the text.' };
		} catch (error) {
			this.#log.error(`The language server gave no music: ${error}`);
			return {
				problem: 'The language server stopped while reading this file. See Muse: Show Log.',
			};
		}
	}

	async score(
		document: vscode.TextDocument,
		hand: boolean
	): Promise<ScoreResult | { problem: string }> {
		try {
			// A muse from before sheet music gives no answer.
			return (
				(await this.server.score(document, hand)) ?? {
					problem: 'This muse cannot draw sheet music.',
				}
			);
		} catch (error) {
			return { problem: (error as Error).message };
		}
	}

	printed(document: vscode.TextDocument, hand: boolean): Promise<string> {
		return this.server.printed(document, hand);
	}

	showLog(): void {
		this.#log.show();
	}

	#showStatus(): void {
		const program = this.#program;
		this.#status.command = { command: 'muse.showLog', title: 'Show Log' };
		this.#status.severity = vscode.LanguageStatusSeverity.Information;
		if (typeof program === 'string') {
			this.#status.text = 'Muse program not found';
			this.#status.detail = program;
			this.#status.severity = vscode.LanguageStatusSeverity.Warning;
			this.#status.command = {
				command: 'workbench.action.openSettings',
				title: 'Settings',
				arguments: ['muse.path'],
			};
			return;
		}
		this.#status.text = `Muse ${program.version}`;
		if (this.server.running) {
			this.#status.detail = 'Checking while you type';
		} else {
			this.#status.detail = 'The language server stopped';
			this.#status.severity = vscode.LanguageStatusSeverity.Warning;
			this.#status.command = { command: 'muse.restartServer', title: 'Restart' };
		}
	}

	dispose(): void {
		this.panel.dispose();
		this.player.dispose();
		this.server.dispose();
		this.#status.dispose();
		this.#log.dispose();
	}
}

export async function activate(context: vscode.ExtensionContext): Promise<Muse> {
	const muse = new Muse(context);
	context.subscriptions.push(
		muse,
		vscode.commands.registerCommand('muse.showResult', async () => {
			const document = vscode.window.activeTextEditor?.document;
			if (document?.languageId === 'muse') {
				await muse.panel.show(document);
			} else {
				void vscode.window.showInformationMessage('Open a .muse file first.');
			}
		}),
		vscode.commands.registerCommand('muse.play', () => muse.player.play(false)),
		vscode.commands.registerCommand('muse.playFromCursor', () => muse.player.play(true)),
		vscode.commands.registerCommand('muse.stop', () => muse.player.stop()),
		vscode.commands.registerCommand('muse.saveResult', () => muse.panel.save()),
		vscode.commands.registerCommand('muse.restartServer', () => muse.restart()),
		vscode.commands.registerCommand('muse.showLog', () => muse.showLog()),
		vscode.workspace.onDidChangeConfiguration((e) => {
			if (e.affectsConfiguration('muse.path')) {
				void muse.restart();
			}
		}),
		// A path set by the folder counts from now on.
		vscode.workspace.onDidGrantWorkspaceTrust(() => void muse.restart())
	);
	await muse.restart();
	return muse; // used by the tests in tests/editor
}

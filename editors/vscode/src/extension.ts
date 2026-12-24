import * as path from 'node:path';
import * as vscode from 'vscode';
import { findProgram, type Program, run } from './program.ts';
import type { Music } from './result/music.ts';
import { type Compiled, type Compiler, ResultPanel } from './result/panel.ts';
import { Server } from './server.ts';

/** Joins the parts: one program, one server and one result panel. */
class Muse implements vscode.Disposable, Compiler {
	readonly #context: vscode.ExtensionContext;
	readonly #log = vscode.window.createOutputChannel('Muse', { log: true });
	readonly #status = vscode.languages.createLanguageStatusItem('muse', { language: 'muse' });
	readonly server = new Server(this.#log);
	readonly panel: ResultPanel;
	#program: Program | string = 'Muse is starting.';
	#starting: Promise<void> = Promise.resolve();

	constructor(context: vscode.ExtensionContext) {
		this.#context = context;
		this.panel = new ResultPanel(context.extensionUri, this);
		this.#status.name = 'Muse';
		this.server.onDidChange(() => this.#showStatus());
	}

	get live(): boolean {
		return this.server.givesMusic;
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
				if (this.#program.hasServer) {
					await this.server.start(this.#program);
				}
			} catch (error) {
				this.#log.error(`The language server did not start: ${error}`);
			}
		}
		this.#showStatus();
		await this.panel.refresh();
	}

	async compile(document: vscode.TextDocument): Promise<Compiled> {
		if (this.live) {
			try {
				const music = await this.server.music(document.uri);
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
		if (typeof this.#program === 'string') {
			return { problem: this.#program };
		}
		if (document.uri.scheme !== 'file') {
			return { problem: 'Save the file first to see the result.' };
		}
		const file = document.uri.fsPath;
		const output = await run(this.#program.command, ['ir', file], path.dirname(file));
		if (output.code === 0) {
			try {
				return { music: JSON.parse(output.stdout) as Music };
			} catch (error) {
				this.#log.error(`muse ir did not write JSON: ${error}`);
			}
		}
		if (output.code === 1) {
			return { problem: output.stderr.trim() };
		}
		this.#log.error(`muse ir failed (${output.code}): ${output.stderr}`);
		return {
			problem: 'This copy of Muse cannot show results. It may be too old. See Muse: Show Log.',
		};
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
		} else if (program.hasServer) {
			this.#status.detail = 'The language server stopped';
			this.#status.severity = vscode.LanguageStatusSeverity.Warning;
			this.#status.command = { command: 'muse.restartServer', title: 'Restart' };
		} else {
			this.#status.detail = 'This version cannot check while you type yet';
		}
	}

	dispose(): void {
		this.panel.dispose();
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

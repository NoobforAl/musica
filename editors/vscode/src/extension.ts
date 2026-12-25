import * as vscode from 'vscode';
import { DeepCheck } from './deep.ts';
import { ask, Exporter, type Kind } from './export.ts';
import { Mistakes } from './mistakes.ts';
import { Player } from './player.ts';
import { findProgram, type Program } from './program.ts';
import type { ScoreResult } from './protocol.ts';
import type { Layout } from './result/messages.ts';
import { type Compiled, type Compiler, ResultPanel } from './result/panel.ts';
import { Server } from './server.ts';

/** Joins the parts: one program, one server, one player and one result panel. */
class Muse implements vscode.Disposable, Compiler {
	readonly #context: vscode.ExtensionContext;
	readonly #log = vscode.window.createOutputChannel('Muse', { log: true });
	readonly #status = vscode.languages.createLanguageStatusItem('muse', { language: 'muse' });
	readonly server = new Server(this.#log);
	readonly player = new Player(this.server, this.#log);
	readonly mistakes = new Mistakes();
	readonly panel: ResultPanel;
	readonly exporter: Exporter;
	readonly deep: DeepCheck;
	/** The questions while exporting, so that tests can answer them. */
	readonly ask = ask;
	#program: Program | string = 'Muse is starting.';
	#starting: Promise<void> = Promise.resolve();

	constructor(context: vscode.ExtensionContext) {
		this.#context = context;
		this.panel = new ResultPanel(context.extensionUri, context.globalState, this);
		this.exporter = new Exporter(this.server, this.panel, this.player);
		this.deep = new DeepCheck(this.server, this.panel, this.player);
		this.panel.onPress((button) => {
			if (button === 'export') {
				void this.export();
			} else if (button === 'play') {
				void this.play(false);
			} else {
				void this.player.stop();
			}
		});
		const hear = () => {
			const { percent, muted } = this.panel.volume;
			// Ears hear 50% of the wave as only a little softer, so the slider moves in a curve.
			this.server.volume = Number(!muted) * (percent / 100) ** 2;
		};
		hear();
		this.panel.onVolume(hear);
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
			return { problem: this.#program, mistakes: false };
		}
		try {
			const music = await this.server.music(document);
			if (music) {
				return { music };
			}
			return {
				problem: 'There are mistakes in the music. Correct them to see it here.',
				mistakes: true,
			};
		} catch (error) {
			this.#log.error(`The language server gave no music: ${error}`);
			return {
				problem: 'The language server stopped while reading this file. See Muse: Show Log.',
				mistakes: false,
			};
		}
	}

	async score(
		document: vscode.TextDocument,
		hand: boolean,
		player?: string
	): Promise<ScoreResult | { problem: string }> {
		try {
			// A muse from before sheet music gives no answer.
			return (
				(await this.server.score(document, hand, player)) ?? {
					problem: 'This muse cannot draw sheet music.',
				}
			);
		} catch (error) {
			return { problem: (error as Error).message };
		}
	}

	/** The piece in front of the user: the active text, or the one in the panel. */
	#current(): vscode.TextDocument | undefined {
		const active = vscode.window.activeTextEditor?.document;
		if (active?.languageId === 'muse') {
			return active;
		}
		if (this.panel.document) {
			return this.panel.document;
		}
		void vscode.window.showInformationMessage('Open a .muse file first.');
		return undefined;
	}

	/** Shows the text, the music or both. Without a layout, the one that was used last. */
	async show(layout?: Layout): Promise<void> {
		const document = this.#current();
		if (!document) {
			return;
		}
		if (layout) {
			await this.panel.arrange(layout, document);
		} else {
			await this.panel.show(document);
		}
	}

	async play(fromCursor: boolean): Promise<void> {
		const document = this.#current();
		if (document) {
			const editor = vscode.window.visibleTextEditors.find((e) => e.document === document);
			const at = editor?.selection.active ?? new vscode.Position(0, 0);
			await this.player.play(document, at, fromCursor);
		}
	}

	/** Opens a small piece to try things with. It is not a file until the user saves it. */
	async newPiece(): Promise<void> {
		const file = vscode.Uri.joinPath(this.#context.extensionUri, 'media', 'start', 'first.muse');
		const content = new TextDecoder().decode(await vscode.workspace.fs.readFile(file));
		const document = await vscode.workspace.openTextDocument({ language: 'muse', content });
		await vscode.window.showTextDocument(document, { preview: false });
		await this.panel.arrange('both', document);
	}

	async export(kind?: Kind): Promise<vscode.Uri[]> {
		const document = this.#current();
		if (!document) {
			return [];
		}
		return this.exporter.start(document, kind);
	}

	/** Judges how the music is built. Without a style, the user chooses one. */
	async check(style?: string): Promise<void> {
		const document = this.#current();
		if (document) {
			await this.deep.run(document, style);
		}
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
		this.mistakes.dispose();
		this.deep.dispose();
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
		vscode.commands.registerCommand('muse.newPiece', () => muse.newPiece()),
		vscode.commands.registerCommand('muse.showResult', () => muse.show()),
		vscode.commands.registerCommand('muse.viewCode', () => muse.show('code')),
		vscode.commands.registerCommand('muse.viewBoth', () => muse.show('both')),
		vscode.commands.registerCommand('muse.viewPaper', () => muse.show('paper')),
		vscode.commands.registerCommand('muse.export', () => muse.export()),
		// The name from before there were several kinds of files.
		vscode.commands.registerCommand('muse.saveResult', () => muse.export()),
		vscode.commands.registerCommand('muse.deepCheck', () => muse.check()),
		vscode.commands.registerCommand('muse.play', () => muse.play(false)),
		vscode.commands.registerCommand('muse.playFromCursor', () => muse.play(true)),
		vscode.commands.registerCommand('muse.stop', () => muse.player.stop()),
		vscode.commands.registerCommand('muse.getInstruments', () => muse.player.chooseInstruments()),
		vscode.commands.registerCommand('muse.updateInstruments', () =>
			muse.player.updateInstruments()
		),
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

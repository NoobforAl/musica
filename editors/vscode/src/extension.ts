import * as path from 'node:path';
import * as vscode from 'vscode';
import { BeatsCounter } from './beats.ts';
import { importMusic, newProject } from './begin.ts';
import { Changer } from './change.ts';
import { Comparer } from './compare.ts';
import { DeepCheck } from './deep.ts';
import { ask, Exporter, type Kind } from './export.ts';
import { missingPackages } from './missing.ts';
import { Mistakes } from './mistakes.ts';
import { Downloads } from './pages/downloads.ts';
import type { Tab } from './pages/messages.ts';
import { SettingsPage, turnOffWarnings } from './pages/settings.ts';
import { plain } from './plain.ts';
import { Player } from './player.ts';
import { findProgram, type Program } from './program.ts';
import type { NoteAction, NoteInfo, ScoreResult } from './protocol.ts';
import { Queue } from './queue.ts';
import type { Layout } from './result/messages.ts';
import { type Compiled, type Compiler, ResultPanel } from './result/panel.ts';
import { Server } from './server.ts';
import { readTime } from './time.ts';

/** The commands that change the selected notes, as in package.json. */
const noteCommands: Record<string, NoteAction> = {
	stepUp: 'up',
	stepDown: 'down',
	octaveUp: 'octaveUp',
	octaveDown: 'octaveDown',
	longer: 'longer',
	shorter: 'shorter',
};

/** Joins the parts: one program, one server, one player and one result panel. */
class Musica implements vscode.Disposable, Compiler {
	readonly #context: vscode.ExtensionContext;
	readonly #log = vscode.window.createOutputChannel('Musica', { log: true });
	readonly #status = vscode.languages.createLanguageStatusItem('musica', { language: 'musica' });
	readonly server = new Server(this.#log);
	readonly queue = new Queue(this.server);
	readonly player = new Player(this.server, this.#log, this.queue);
	readonly mistakes = new Mistakes();
	readonly changer = new Changer(this.server);
	readonly beats = new BeatsCounter(this.server, this.mistakes);
	readonly panel: ResultPanel;
	readonly exporter: Exporter;
	readonly deep: DeepCheck;
	readonly downloads: Downloads;
	readonly settings: SettingsPage;
	readonly #comparer = new Comparer();
	/** The questions while exporting, so that tests can answer them. */
	readonly ask = ask;
	#program: Program | string = 'Musica is starting.';
	#starting: Promise<void> = Promise.resolve();

	constructor(context: vscode.ExtensionContext) {
		this.#context = context;
		this.panel = new ResultPanel(context.extensionUri, context.globalState, this);
		this.exporter = new Exporter(this.server, this.panel, this.player);
		this.deep = new DeepCheck(this.server, this.panel, this.player);
		this.downloads = new Downloads(context.extensionUri, this.server, this.player, this.queue);
		this.settings = new SettingsPage(context.extensionUri, this.server);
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
		this.panel.onSeek((seconds) => this.player.seek(seconds));
		this.panel.onChange((action) => void this.changeChosen(action));
		this.changer.onDidChange(({ document, before, from, to }) =>
			this.panel.moveChosen(document, before, [from, to])
		);
		this.#status.name = 'Musica';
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
				problem: 'The language server stopped while reading this file. See Musica: Show Log.',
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
			// A musica from before sheet music gives no answer.
			return (
				(await this.server.score(document, hand, player)) ?? {
					problem: 'This musica cannot draw sheet music.',
				}
			);
		} catch (error) {
			return { problem: (error as Error).message };
		}
	}

	/** The piece in front of the user: the active text, or the one in the panel. */
	#piece(): vscode.TextDocument | undefined {
		return this.panel.front;
	}

	/** The same, and a message if there is none. */
	#current(): vscode.TextDocument | undefined {
		const piece = this.#piece();
		if (piece) {
			return piece;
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

	/** Opens the music to the right of the code, or closes it again. */
	async preview(): Promise<void> {
		let next: Layout = 'both';
		if (this.panel.layout === 'both') {
			next = 'code';
		}
		await this.show(next);
	}

	async play(fromCursor: boolean): Promise<void> {
		const document = this.#current();
		if (document) {
			const editor = vscode.window.visibleTextEditors.find((e) => e.document === document);
			const at = editor?.selection.active ?? new vscode.Position(0, 0);
			await this.player.play(document, at, fromCursor);
		}
	}

	/** Asks for a time, and plays from there. */
	async goToTime(): Promise<void> {
		const answer = await ask.text(
			'Play from which time?',
			'Minutes and seconds, such as 0:10, or only seconds, such as 75.',
			(text) => {
				if (readTime(text) === undefined) {
					return 'Write a time such as 0:10 or 75.';
				}
				return;
			}
		);
		const seconds = readTime(answer ?? '');
		if (seconds === undefined) {
			return;
		}
		if (this.player.now) {
			this.player.seek(seconds);
			return;
		}
		const document = this.#current();
		if (document) {
			await this.player.play(document, new vscode.Position(0, 0), false, { seconds });
		}
	}

	/** Plays one composition or one pattern, from the link above it. */
	async playPart(uri: string, kind: 'piece' | 'pattern', name: string): Promise<void> {
		const document = await vscode.workspace.openTextDocument(this.server.uri(uri));
		await this.player.play(document, new vscode.Position(0, 0), false, { [kind]: name });
	}

	/** Writes a new measure after the one with the cursor, with a line for each player. */
	async nextMeasure(): Promise<void> {
		const editor = vscode.window.activeTextEditor;
		if (editor?.document.languageId !== 'musica') {
			return;
		}
		const { document, selection } = editor;
		const { version } = document;
		try {
			const { position, text } = await this.server.nextMeasure(document, selection.active);
			// The user may be in another file by now, and nobody would see the new measure.
			const seen = vscode.window.visibleTextEditors.includes(editor);
			if (seen && document.version === version) {
				const at = new vscode.Position(position.line, position.character);
				await editor.insertSnippet(new vscode.SnippetString(text), at);
			}
		} catch (error) {
			this.player.explain(error);
		}
	}

	async importMusic(): Promise<void> {
		const before = this.panel.front;
		const piece = await importMusic(this.server, this.player);
		if (!piece) {
			return;
		}
		const open = 'Open';
		// A recording takes minutes. Whoever works on another piece by now stays there.
		if (this.panel.front !== before) {
			const text = `${path.posix.basename(piece.path)} is ready.`;
			if ((await ask.tell(plain(text), open)) !== open) {
				return;
			}
		}
		await this.#open(piece);
	}

	async newProject(): Promise<void> {
		await this.#open(await newProject(this.#program));
	}

	note(document: vscode.TextDocument, at: vscode.Range, measure: number): Promise<NoteInfo> {
		return this.server.note(document, at, measure);
	}

	/** Changes the note that was clicked on the paper. Its text stays selected. */
	async changeChosen(action: string): Promise<void> {
		const chosen = this.panel.chosen;
		if (!chosen) {
			return;
		}
		const { id, document, measure } = chosen;
		const place = () => {
			const now = this.panel.chosen; // it can be a note of another file by now
			if (now?.id !== id) {
				return;
			}
			return new vscode.Range(document.positionAt(now.from), document.positionAt(now.to));
		};
		const changed = await this.changer.change(document, place, action, measure);
		if (changed) {
			const editor = vscode.window.visibleTextEditors.find((e) => e.document === document);
			const { start, end } = changed.range;
			if (editor) {
				editor.selection = new vscode.Selection(
					start.line,
					start.character,
					end.line,
					end.character
				);
			}
		} else {
			this.panel.explain(this.changer.said);
		}
	}

	/** Opens a piece with its notes beside it. */
	async #open(piece: vscode.Uri | undefined): Promise<void> {
		if (piece) {
			const document = await vscode.workspace.openTextDocument(piece);
			await vscode.window.showTextDocument(document, { preview: false });
			await this.panel.arrange('both', document);
		}
	}

	/** Opens a small piece to try things with. It is not a file until the user saves it. */
	async newPiece(): Promise<void> {
		const file = vscode.Uri.joinPath(this.#context.extensionUri, 'media', 'start', 'first.muse');
		const content = new TextDecoder().decode(await vscode.workspace.fs.readFile(file));
		const document = await vscode.workspace.openTextDocument({ language: 'musica', content });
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

	/** Opens the page with everything that can be downloaded. */
	async showSettings(): Promise<void> {
		await this.settings.show(this.#piece());
	}

	/** Turns a warning off in the project of a file. */
	async turnOff(uri: unknown, code: unknown): Promise<void> {
		if (uri instanceof vscode.Uri && typeof code === 'string') {
			await this.settings.turnOff(await vscode.workspace.openTextDocument(uri), code);
		}
	}

	async showDownloads(tab?: Tab): Promise<void> {
		await this.downloads.show(this.#piece(), tab);
	}

	compareSounds(): Promise<string | undefined> {
		return this.#comparer.run(this.#program);
	}

	showLog(): void {
		this.#log.show();
	}

	#showStatus(): void {
		const program = this.#program;
		this.#status.command = { command: 'musica.showLog', title: 'Show Log' };
		this.#status.severity = vscode.LanguageStatusSeverity.Information;
		if (typeof program === 'string') {
			this.#status.text = 'Musica program not found';
			this.#status.detail = program;
			this.#status.severity = vscode.LanguageStatusSeverity.Warning;
			this.#status.command = {
				command: 'workbench.action.openSettings',
				title: 'Settings',
				arguments: ['musica.path'],
			};
			return;
		}
		this.#status.text = `Musica ${program.version}`;
		if (this.server.running) {
			this.#status.detail = 'Checking while you type';
		} else {
			this.#status.detail = 'The language server stopped';
			this.#status.severity = vscode.LanguageStatusSeverity.Warning;
			this.#status.command = { command: 'musica.restartServer', title: 'Restart' };
		}
	}

	dispose(): void {
		this.beats.dispose();
		this.changer.dispose();
		this.mistakes.dispose();
		this.deep.dispose();
		this.downloads.dispose();
		this.settings.dispose();
		this.#comparer.dispose();
		this.panel.dispose();
		this.player.dispose();
		this.queue.dispose();
		this.server.dispose();
		this.#status.dispose();
		this.#log.dispose();
	}
}

export async function activate(context: vscode.ExtensionContext): Promise<Musica> {
	const musica = new Musica(context);
	context.subscriptions.push(
		musica,
		vscode.commands.registerCommand('musica.newPiece', () => musica.newPiece()),
		vscode.commands.registerCommand('musica.preview', () => musica.preview()),
		// The name from before there was one button for it.
		vscode.commands.registerCommand('musica.showResult', () => musica.show()),
		vscode.commands.registerCommand('musica.viewCode', () => musica.show('code')),
		vscode.commands.registerCommand('musica.viewBoth', () => musica.show('both')),
		vscode.commands.registerCommand('musica.viewPaper', () => musica.show('paper')),
		vscode.commands.registerCommand('musica.export', () => musica.export()),
		// The name from before there were several kinds of files.
		vscode.commands.registerCommand('musica.saveResult', () => musica.export()),
		vscode.commands.registerCommand('musica.deepCheck', () => musica.check()),
		vscode.commands.registerCommand('musica.play', () => musica.play(false)),
		vscode.commands.registerCommand('musica.playFromCursor', () => musica.play(true)),
		vscode.commands.registerCommand('musica.playPart', (uri, kind, name) =>
			musica.playPart(uri, kind, name)
		),
		vscode.commands.registerCommand('musica.changeNotes', () => musica.changer.choose()),
		...Object.entries(noteCommands).map(([name, action]) =>
			vscode.commands.registerCommand(`musica.note.${name}`, () => musica.changer.selected(action))
		),
		vscode.commands.registerCommand('musica.nextMeasure', () => musica.nextMeasure()),
		vscode.commands.registerCommand('musica.importMusic', () => musica.importMusic()),
		vscode.commands.registerCommand('musica.newProject', () => musica.newProject()),
		vscode.commands.registerCommand('musica.stop', () => musica.player.stop()),
		vscode.commands.registerCommand('musica.back', () => musica.player.skip(-5)),
		vscode.commands.registerCommand('musica.forward', () => musica.player.skip(5)),
		vscode.commands.registerCommand('musica.goToTime', () => musica.goToTime()),
		vscode.commands.registerCommand('musica.getInstruments', (tab?: unknown) => {
			// A menu gives the address of the file here.
			let wanted: Tab | undefined;
			if (tab === 'instruments' || tab === 'models' || tab === 'packages') {
				wanted = tab;
			}
			return musica.showDownloads(wanted);
		}),
		vscode.commands.registerCommand('musica.settings', () => musica.showSettings()),
		vscode.commands.registerCommand('musica.turnOff', (uri, code) => musica.turnOff(uri, code)),
		vscode.languages.registerCodeActionsProvider('musica', turnOffWarnings, {
			providedCodeActionKinds: [vscode.CodeActionKind.QuickFix],
		}),
		vscode.commands.registerCommand('musica.compareSounds', () => musica.compareSounds()),
		vscode.languages.registerCodeActionsProvider('musica', missingPackages, {
			providedCodeActionKinds: [vscode.CodeActionKind.QuickFix],
		}),
		vscode.commands.registerCommand('musica.updateInstruments', () =>
			musica.player.updateInstruments()
		),
		vscode.commands.registerCommand('musica.restartServer', () => musica.restart()),
		vscode.commands.registerCommand('musica.showLog', () => musica.showLog()),
		vscode.workspace.onDidChangeConfiguration((e) => {
			if (e.affectsConfiguration('musica.path')) {
				void musica.restart();
			}
		}),
		// A path set by the folder counts from now on.
		vscode.workspace.onDidGrantWorkspaceTrust(() => void musica.restart())
	);
	await musica.restart();
	return musica; // used by the tests in tests/editor
}

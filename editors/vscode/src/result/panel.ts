// The panel beside the text that shows the result, and follows the file being edited.

import { randomBytes } from 'node:crypto';
import * as path from 'node:path';
import * as vscode from 'vscode';
import { plain } from '../plain.ts';
import type { NoteInfo, Playback, ScoreResult } from '../protocol.ts';
import { bytesBefore, placeOf } from './bytes.ts';
import { type Deep, offsetIn } from './deep.ts';
import { draw } from './draw.ts';
import type { FromPage, Layout, Problem, ToPage, View, Volume } from './messages.ts';
import type { Music } from './music.ts';
import { page } from './page.ts';
import { marks, mover, notesOf, split } from './problems.ts';

/** What compiling a file gave: the music, or what to tell the user instead. */
export type Compiled = { music: Music } | { problem: string; mistakes: boolean };

export interface Compiler {
	compile(document: vscode.TextDocument): Promise<Compiled>;
	/** Sheet music, or why there is none. */
	score(
		document: vscode.TextDocument,
		hand: boolean,
		player?: string
	): Promise<ScoreResult | { problem: string }>;
	/** What a note is, and what can be done with it. */
	note(document: vscode.TextDocument, at: vscode.Range, measure: number): Promise<NoteInfo>;
}

/** A note that was clicked on the paper, with its place in the text of now. */
export interface Chosen {
	/** Stays the same while this note is changed. */
	id: number;
	document: vscode.TextDocument;
	from: number;
	to: number;
	measure: number;
	version: number;
}

const typingPause = 250; // milliseconds
const paintingTime = 60_000;
const settlingSteps = 100; // of 20 milliseconds

export class ResultPanel implements vscode.Disposable {
	static readonly viewType = 'musica.result';
	readonly #compiler: Compiler;
	readonly #extension: vscode.Uri;
	readonly #listeners: vscode.Disposable[];
	#panel: vscode.WebviewPanel | undefined;
	#document: vscode.TextDocument | undefined;
	#timer: NodeJS.Timeout | undefined;
	#turn = 0;
	#music: Music | undefined;
	#view: View;
	/** The text that the sheet music shows, and the places of its notes. */
	#drawn: { text: string; notes: { from: number; to: number }[] } | undefined;
	/** The page in the panel is there and listens. A hidden panel has none. */
	#ready = false;
	readonly #waiting = new Set<() => void>();
	readonly #painting = new Map<number, (m: FromPage & { type: 'painted' }) => void>();
	#paintings = 0;
	#layout: Layout = 'code';
	/** Who is shown alone in each file, if the user chose. */
	readonly #players = new Map<string, string>();
	#arranging: Promise<void> = Promise.resolve();
	readonly #remember: vscode.Memento;
	readonly #pressed = new vscode.EventEmitter<'export' | 'play' | 'stop'>();
	/** Someone pressed a button in the panel whose work is done elsewhere. */
	readonly onPress = this.#pressed.event;
	readonly #jump = new vscode.EventEmitter<number>();
	/** The user wants to hear the music from this second. */
	readonly onSeek = this.#jump.event;
	readonly #loudness = new vscode.EventEmitter<Volume>();
	/** The user made the music that is heard louder or softer. */
	readonly onVolume = this.#loudness.event;
	#volume: Volume;
	/** The last deep check of each file. */
	readonly #deep = new Map<string, Deep>();
	readonly #check = new vscode.EventEmitter<string | undefined>();
	/** The user wants a deep check in this style, or, without one, no longer sees the result. */
	readonly onCheck = this.#check.event;
	readonly #change = new vscode.EventEmitter<string>();
	/** A button in the bar beside the chosen note. */
	readonly onChange = this.#change.event;
	#chosen: Chosen | undefined;
	#choices = 0;
	/** What the page shows, sent again when the page is loaded again. */
	#shown: ToPage[] = [];

	constructor(extension: vscode.Uri, remember: vscode.Memento, compiler: Compiler) {
		this.#extension = extension;
		this.#remember = remember;
		this.#view = remember.get<View>('view', 'hand');
		this.#volume = { percent: remember.get('volume', 100), muted: false };
		this.#compiler = compiler;
		this.#listeners = [
			vscode.workspace.onDidChangeTextDocument((e) => {
				if (e.document === this.#document) {
					this.#edited(e.contentChanges.length > 0);
				}
			}),
			// A saved file can be one that the shown file uses.
			vscode.workspace.onDidSaveTextDocument((d) => {
				if (d.languageId === 'musica') {
					void this.refresh();
				}
			}),
			vscode.window.onDidChangeActiveTextEditor((editor) => {
				if (this.#panel && editor?.document.languageId === 'musica') {
					void this.#follow(editor.document);
				}
			}),
			vscode.window.onDidChangeTextEditorSelection((e) => {
				if (e.textEditor.document.languageId === 'musica') {
					this.#cursor(e.textEditor);
				}
				const byHand =
					e.kind === vscode.TextEditorSelectionChangeKind.Mouse ||
					e.kind === vscode.TextEditorSelectionChangeKind.Keyboard;
				if (byHand && e.textEditor.document === this.#chosen?.document) {
					this.unchoose(); // the user goes on in the text
				}
			}),
			vscode.languages.onDidChangeDiagnostics((e) => {
				if (e.uris.some((u) => u.toString() === this.#document?.uri.toString())) {
					this.#problems();
				}
			}),
			vscode.window.onDidChangeVisibleTextEditors(() => this.#look()),
		];
	}

	/** What the page shows now, for tests. */
	get shown(): readonly ToPage[] {
		return this.#shown;
	}

	get document(): vscode.TextDocument | undefined {
		return this.#document;
	}

	/** The piece in front of the user: the active text, or the one in the panel. */
	get front(): vscode.TextDocument | undefined {
		const active = vscode.window.activeTextEditor?.document;
		if (active?.languageId === 'musica') {
			return active;
		}
		return this.#document;
	}

	/** Also if the file was closed and opened again. */
	#shows(document: vscode.TextDocument): boolean {
		return this.#panel !== undefined && this.#document?.uri.toString() === document.uri.toString();
	}

	/** The note with the bar beside it, and where it is now. */
	get chosen(): Chosen | undefined {
		return this.#chosen;
	}

	/** The chosen note has a new text. The paper follows at once. */
	moveChosen(
		document: vscode.TextDocument,
		before: number,
		range: [from: number, to: number]
	): void {
		if (this.#chosen?.document === document) {
			if (this.#chosen.from !== before) {
				this.unchoose(); // it was another note, so the places are wrong now
				return;
			}
			const [from, to] = placeOf(document.getText(), ...range);
			this.#chosen = { ...this.#chosen, from, to, version: document.version };
			void this.refresh();
		}
	}

	/** Says in the bar why a change was not possible. */
	explain(text: string): void {
		const shown = this.#shown.find((m) => m.type === 'chosen');
		if (text && shown?.chosen) {
			void this.#panel?.webview.postMessage({
				type: 'chosen',
				chosen: shown.chosen,
				why: text,
			} satisfies ToPage);
		}
	}

	unchoose(): void {
		if (this.#chosen) {
			this.#chosen = undefined;
			this.#send({ type: 'chosen' });
		}
	}

	/** Shows the bar beside the chosen note, if the paper shows the text of now. */
	async #showChosen(): Promise<void> {
		const chosen = this.#chosen;
		if (!chosen) {
			return;
		}
		const { document, from, to, measure, version } = chosen;
		if (document !== this.#document || version !== document.version) {
			this.unchoose(); // someone wrote in the text
			return;
		}
		const text = document.getText();
		const range = new vscode.Range(document.positionAt(from), document.positionAt(to));
		try {
			const note = await this.#compiler.note(document, range, measure);
			if (chosen === this.#chosen && this.#drawn?.text === text) {
				const shown = { from: bytesBefore(text, from), measure, note };
				this.#send({ type: 'chosen', chosen: shown });
			}
		} catch {
			this.unchoose();
		}
	}

	get view(): View {
		return this.#view;
	}

	get volume(): Volume {
		return this.#volume;
	}

	/** The page has moved its slider already, so it is not told again: that could be late. */
	#setVolume({ percent, muted }: Volume): void {
		this.#volume = { percent, muted };
		void this.#remember.update('volume', percent);
		this.#keep({ type: 'volume', percent, muted });
		this.#loudness.fire(this.#volume);
	}

	get layout(): Layout {
		return this.#layout;
	}

	/** Shows the music in the layout that was used last. */
	show(document: vscode.TextDocument): Promise<void> {
		return this.arrange(this.#remember.get<Layout>('layout', 'both'), document);
	}

	/** Shows the text, the music, or both. One change waits for the one before. */
	arrange(layout: Layout, of?: vscode.TextDocument): Promise<void> {
		const next = this.#arranging.then(() => this.#arrange(layout, of));
		this.#arranging = next.catch(() => undefined);
		return next;
	}

	async #arrange(layout: Layout, of?: vscode.TextDocument): Promise<void> {
		let document = of ?? this.#document;
		if (!document) {
			return;
		}
		if (document.isClosed) {
			document = await vscode.workspace.openTextDocument(document.uri);
		}
		const column = this.#columnOf(document);
		if (layout !== 'code') {
			void this.#remember.update('layout', layout);
		}
		if (layout === 'code') {
			this.#panel?.dispose();
			await this.#settled();
		}
		if (layout === 'paper') {
			// The paper would take the place of a tab that is only a preview, and close the file.
			if (this.#tabOf(document)?.isPreview !== false) {
				await vscode.window.showTextDocument(document, { viewColumn: column, preview: false });
			}
			await this.#place(column, false);
		} else {
			await vscode.window.showTextDocument(document, { viewColumn: column });
		}
		if (layout === 'both') {
			await this.#place(column + 1, true);
		}
		if (layout !== 'code') {
			// The user may be in the next file already.
			const active = vscode.window.activeTextEditor?.document;
			if (active?.languageId === 'musica') {
				document = active;
			}
			await this.#follow(document);
		}
		this.#look();
	}

	/** Where the text is, also when something covers it. */
	#columnOf(document: vscode.TextDocument): vscode.ViewColumn {
		return this.#tabOf(document)?.group.viewColumn ?? vscode.ViewColumn.One;
	}

	#tabOf(document: vscode.TextDocument): vscode.Tab | undefined {
		const uri = document.uri.toString();
		return vscode.window.tabGroups.all
			.flatMap((g) => g.tabs)
			.find((t) => t.input instanceof vscode.TabInputText && t.input.uri.toString() === uri);
	}

	/** Waits until the tab of the panel is in this column, or gone. VS Code moves tabs a moment
	 * later, and a change before that could end in the wrong place. */
	async #settled(column?: vscode.ViewColumn): Promise<void> {
		const now = () =>
			vscode.window.tabGroups.all.find((g) =>
				g.tabs.some(
					({ input }) =>
						input instanceof vscode.TabInputWebview && input.viewType.endsWith(ResultPanel.viewType)
				)
			)?.viewColumn;
		for (let i = 0; i < settlingSteps && now() !== column; i++) {
			await new Promise((resolve) => setTimeout(resolve, 20));
		}
	}

	async #place(column: vscode.ViewColumn, preserveFocus: boolean): Promise<void> {
		if (this.#panel) {
			this.#panel.reveal(column, preserveFocus);
		} else {
			this.#open(column, preserveFocus);
		}
		await this.#settled(column);
	}

	/** Finds out what is on the screen, because the user can also move and close tabs. */
	#look(): void {
		let layout: Layout = 'code';
		if (this.#panel?.visible) {
			layout = 'paper';
			const uri = this.#document?.uri.toString();
			if (vscode.window.visibleTextEditors.some((e) => e.document.uri.toString() === uri)) {
				layout = 'both';
			}
		}
		this.#layout = layout;
		void vscode.commands.executeCommand('setContext', 'musica.layout', layout);
		if (this.#panel) {
			this.#send({ type: 'layout', layout });
		}
	}

	setView(view: View): void {
		this.#view = view;
		void this.#remember.update('view', view);
		this.#send({ type: 'view', view });
		void this.refresh();
	}

	/** Who the user wants to see alone in this file. Empty means all, and undefined that Musica
	 * decides. */
	playerOf(document: vscode.TextDocument): string | undefined {
		return this.#players.get(document.uri.toString());
	}

	/** Shows one player alone, with how the music is played, or all players. */
	setPlayer(player: string): void {
		if (this.#document) {
			this.#players.set(this.#document.uri.toString(), player);
			void this.refresh();
		}
	}

	/** Shows the result of a deep check below the paper, or none. */
	setDeep(document: vscode.TextDocument, deep: Deep | undefined): void {
		const key = document.uri.toString();
		if (deep) {
			this.#deep.set(key, deep);
		} else {
			this.#deep.delete(key);
		}
		if (this.#shows(document)) {
			this.#showDeep(true);
		}
	}

	/** The music has changed, so the result is an old one. */
	ageDeep(document: vscode.TextDocument): void {
		const deep = this.#deep.get(document.uri.toString());
		if (deep && !deep.view.old) {
			deep.view.old = true;
			if (this.#shows(document)) {
				this.#showDeep(false);
			}
		}
	}

	#showDeep(fresh: boolean): void {
		const deep = this.#deep.get(this.#document?.uri.toString() ?? '')?.view;
		const message: ToPage = { type: 'deep', fresh: false };
		if (deep) {
			message.deep = deep;
		}
		this.#send({ ...message, fresh });
		this.#keep(message); // a page that is loaded again stays where it is
	}

	/** Goes to a place in the result of the deep check, also if the text changed since. */
	async openDeep(index: number): Promise<void> {
		const document = this.#document;
		const deep = this.#deep.get(document?.uri.toString() ?? '');
		const place = deep?.places[index];
		if (!document || !deep || !place) {
			return;
		}
		const { start, end } = place.range;
		const uri = vscode.Uri.parse(place.uri);
		if (uri.toString() === document.uri.toString()) {
			const move = mover(deep.text, document.getText());
			await this.#select(...move(offsetIn(deep.text, start), offsetIn(deep.text, end)));
			return;
		}
		try {
			await vscode.window.showTextDocument(uri, {
				viewColumn: this.#columnOf(document),
				selection: new vscode.Range(start.line, start.character, end.line, end.character),
			});
		} catch {
			void vscode.window.showWarningMessage(plain(`Musica cannot open ${uri.fsPath}.`));
		}
	}

	async refresh(): Promise<void> {
		clearTimeout(this.#timer);
		if (this.#panel && this.#document?.isClosed) {
			this.#document = await vscode.workspace.openTextDocument(this.#document.uri);
		}
		const document = this.#document;
		if (!this.#panel || !document) {
			return;
		}
		const turn = ++this.#turn;
		this.#send({ type: 'busy', busy: true });
		try {
			await this.#draw(document, turn);
		} finally {
			if (turn === this.#turn) {
				this.#send({ type: 'busy', busy: false });
			}
		}
	}

	async #draw(document: vscode.TextDocument, turn: number): Promise<void> {
		const compiled = await this.#compiler.compile(document);
		// A newer request, another file or a closed panel makes this answer useless.
		if (turn !== this.#turn || !this.#panel) {
			return;
		}
		if ('problem' in compiled) {
			let text = compiled.problem;
			if (compiled.mistakes && this.#music) {
				text = 'This is the music from before the mistakes.';
			}
			this.#send({ type: 'problem', text, again: !compiled.mistakes });
			this.#problems();
			return;
		}
		this.#music = compiled.music;
		if (this.#view === 'blocks' || !this.#music.pieces?.length) {
			this.#blocks();
		} else {
			await this.#score(document, turn);
			if (turn !== this.#turn || !this.#panel) {
				return;
			}
		}
		this.#problems();
		this.#look();
		const editor = vscode.window.visibleTextEditors.find((e) => e.document === document);
		if (editor) {
			this.#cursor(editor);
		}
	}

	async #score(document: vscode.TextDocument, turn: number): Promise<void> {
		const text = document.getText();
		const hand = this.#view === 'hand';
		const score = await this.#compiler.score(document, hand, this.playerOf(document));
		if (turn !== this.#turn || !this.#panel) {
			return;
		}
		if ('problem' in score) {
			this.#send({ type: 'problem', text: score.problem, again: true });
			return;
		}
		this.#drawn = { text, notes: notesOf(score.pages) };
		this.#forget();
		this.#send({
			type: 'score',
			pages: score.pages,
			hand,
			note: score.notes.join(' '),
			players: score.players ?? [],
			player: score.player ?? '',
			parts: score.parts ?? [],
		});
		void this.#showChosen();
	}

	/** Shows the notes as blocks. */
	#blocks(): void {
		let svg = '';
		let note = 'This file has no composition, so there is nothing to show.';
		if (this.#music?.pieces?.length) {
			svg = draw(this.#music);
			note = '';
		}
		this.#drawn = undefined;
		this.#forget();
		this.#send({ type: 'picture', svg, note });
	}

	/** Shows the same mistakes and warnings as the text. */
	#problems(): void {
		const document = this.#document;
		if (!this.#panel || !document) {
			return;
		}
		const list = vscode.languages
			.getDiagnostics(document.uri)
			.filter((d) => d.severity <= vscode.DiagnosticSeverity.Warning)
			.map((d): Problem => {
				let severity: Problem['severity'] = 'warning';
				if (d.severity === vscode.DiagnosticSeverity.Error) {
					severity = 'error';
				}
				return {
					severity,
					line: d.range.start.line + 1,
					...split(d.message),
					from: document.offsetAt(d.range.start),
					to: document.offsetAt(d.range.end),
				};
			})
			.sort((a, b) => a.severity.localeCompare(b.severity) || a.from - b.from);
		let found: ReturnType<typeof marks> = [];
		if (this.#drawn) {
			found = marks(this.#drawn.notes, this.#drawn.text, document.getText(), list);
		}
		this.#send({ type: 'problems', list, marks: found });
	}

	/** Marks the printed notes that sound now. */
	follow(now: Playback | undefined): void {
		if (!now || now.state === 'stopped') {
			this.#send({ type: 'playing' });
		} else {
			const { measure = 0, seconds, length = 0 } = now;
			this.#send({ type: 'playing', now: { measure, seconds, length } });
		}
		const document = this.#document;
		if (!this.#panel || !document || this.#drawn?.text !== document.getText()) {
			return;
		}
		const uri = document.uri.toString();
		const text = document.getText();
		const places = (now?.notes ?? [])
			.filter((n) => vscode.Uri.parse(n.uri).toString() === uri)
			.map((n) => {
				const { line, character } = n.range.start;
				return bytesBefore(text, document.offsetAt(new vscode.Position(line, character)));
			});
		this.#send({ type: 'sounding', places, measure: now?.measure ?? 0, in: now?.in ?? 0 });
	}

	/** Paints an SVG picture as a PNG file. Only a page in a visible panel can do that. */
	async paint(svg: string, width: number, height: number): Promise<Uint8Array> {
		if (!this.#panel) {
			this.#open(vscode.ViewColumn.Beside, true);
		} else if (!this.#panel.visible) {
			this.#panel.reveal(undefined, true);
		}
		await this.#within(
			new Promise<void>((resolve) => {
				if (this.#ready) {
					resolve();
				} else {
					this.#waiting.add(resolve);
				}
			})
		);
		const id = ++this.#paintings;
		const answer = new Promise<FromPage & { type: 'painted' }>((resolve) => {
			this.#painting.set(id, resolve);
		});
		try {
			void this.#panel?.webview.postMessage({
				type: 'paint',
				id,
				svg,
				width,
				height,
			} satisfies ToPage);
			const { png, problem } = await this.#within(answer);
			if (!png) {
				throw new Error(problem ?? 'The page could not be painted.');
			}
			return new Uint8Array(png);
		} finally {
			this.#painting.delete(id);
		}
	}

	/** Gives up when the page does not answer, for example because the user closed it. */
	async #within<T>(work: Promise<T>): Promise<T> {
		let timer: NodeJS.Timeout | undefined;
		let closed: vscode.Disposable | undefined;
		const late = new Promise<never>((_, reject) => {
			const text = 'The page was closed before it was painted. Try again.';
			timer = setTimeout(() => reject(new Error('Painting the page took too long.')), paintingTime);
			closed = this.#panel?.onDidDispose(() => reject(new Error(text)));
		});
		try {
			return await Promise.race([work, late]);
		} finally {
			clearTimeout(timer);
			closed?.dispose();
		}
	}

	dispose(): void {
		clearTimeout(this.#timer);
		this.#panel?.dispose();
		this.#pressed.dispose();
		this.#loudness.dispose();
		this.#check.dispose();
		this.#change.dispose();
		for (const l of this.#listeners) {
			l.dispose();
		}
	}

	async #follow(document: vscode.TextDocument): Promise<void> {
		if (document !== this.#document) {
			this.unchoose();
			this.#document = document;
			this.#music = undefined;
			this.#drawn = undefined;
			this.#forget();
			this.#send({ type: 'picture', svg: '', note: '' });
			this.#showDeep(false);
			if (this.#panel) {
				this.#panel.title = `Music: ${path.posix.basename(document.uri.path)}`;
			}
		}
		await this.refresh();
	}

	/** VS Code also calls this without new text, when the file becomes unsaved. */
	#edited(newText: boolean): void {
		if (!this.#panel || !newText) {
			return;
		}
		clearTimeout(this.#timer);
		this.#timer = setTimeout(() => void this.refresh(), typingPause);
	}

	#cursor(editor: vscode.TextEditor): void {
		if (!this.#panel) {
			return;
		}
		const { document, selection } = editor;
		const line = document.lineAt(selection.active.line);
		let text = '';
		if (document === this.#document) {
			text = document.getText();
		}
		this.#send({
			type: 'cursor',
			file: document.uri.fsPath,
			line: line.lineNumber + 1,
			from: bytesBefore(text, document.offsetAt(line.range.start)),
			to: bytesBefore(text, document.offsetAt(line.range.end)),
		});
	}

	/** Forgets what the page said about older music. */
	#forget(): void {
		this.#shown = this.#shown.filter((m) =>
			['view', 'layout', 'busy', 'playing', 'volume', 'deep'].includes(m.type)
		);
	}

	#keep(message: ToPage): void {
		this.#shown = [...this.#shown.filter((m) => m.type !== message.type), message];
	}

	#send(message: ToPage): void {
		this.#keep(message);
		void this.#panel?.webview.postMessage(message);
	}

	#open(column: vscode.ViewColumn, preserveFocus: boolean): void {
		const files = ['dist', 'media'].map((f) => vscode.Uri.joinPath(this.#extension, f));
		const panel = vscode.window.createWebviewPanel(
			ResultPanel.viewType,
			'Music',
			{ viewColumn: column, preserveFocus },
			{ enableScripts: true, localResourceRoots: files }
		);
		this.#panel = panel;
		const icon = vscode.Uri.joinPath(this.#extension, 'images', 'file.svg');
		panel.iconPath = { light: icon, dark: icon };
		this.#send({ type: 'view', view: this.#view });
		this.#send({ type: 'volume', ...this.#volume });
		panel.onDidDispose(() => {
			this.#panel = undefined;
			this.#chosen = undefined;
			this.#ready = false;
			this.#document = undefined;
			this.#music = undefined;
			this.#drawn = undefined;
			this.#shown = [];
			this.#look();
		});
		panel.onDidChangeViewState(() => {
			if (!panel.visible) {
				this.#ready = false; // VS Code throws the page away, and loads it again later
			}
			this.#look();
		});
		panel.webview.onDidReceiveMessage((message: FromPage) => {
			switch (message.type) {
				case 'ready':
					for (const m of this.#shown) {
						void panel.webview.postMessage(m);
					}
					this.#ready = true;
					for (const go of this.#waiting) {
						go();
					}
					this.#waiting.clear();
					break;
				case 'layout':
					void this.arrange(message.layout);
					break;
				case 'export':
				case 'play':
				case 'stop':
					this.#pressed.fire(message.type);
					break;
				case 'seek':
					this.#jump.fire(message.seconds);
					break;
				case 'volume':
					this.#setVolume(message);
					break;
				case 'check':
					this.#check.fire(message.style);
					break;
				case 'closeDeep':
					this.#check.fire(undefined);
					break;
				case 'deepPlace':
					void this.openDeep(message.place);
					break;
				case 'again':
					void this.refresh();
					break;
				case 'painted':
					this.#painting.get(message.id)?.(message);
					break;
				case 'place':
					void this.#select(message.from, message.to);
					break;
				case 'view':
					this.setView(message.view);
					break;
				case 'player':
					this.setPlayer(message.player);
					break;
				case 'open':
					void openLine(message.file, message.line);
					break;
				case 'note':
					void this.choose(message.from, message.to, message.measure);
					break;
				case 'change':
					this.#change.fire(message.action);
					break;
				case 'unchoose':
					this.unchoose();
					break;
			}
		});
		panel.webview.html = this.#page(panel.webview);
	}

	/** Selects the text of a printed note, also if the text changed since. */
	async openNote(from: number, to: number): Promise<void> {
		const place = this.#placeNow(from, to);
		if (place) {
			await this.#select(...place);
		}
	}

	#placeNow(from: number, to: number): [number, number] | undefined {
		if (this.#document && this.#drawn) {
			const { text } = this.#drawn;
			return mover(text, this.#document.getText())(...placeOf(text, from, to));
		}
		return;
	}

	/** Goes to the text of a note, and shows the bar beside it. */
	async choose(from: number, to: number, measure: number): Promise<void> {
		const document = this.#document;
		const place = this.#placeNow(from, to);
		if (document && place) {
			const { version } = document;
			const id = ++this.#choices;
			await this.#select(...place);
			if (id !== this.#choices || document !== this.#document) {
				return; // the user chose another note, or went to another file
			}
			const [start, end] = place;
			this.#chosen = { id, document, from: start, to: end, measure, version };
			await this.#showChosen();
		}
	}

	async #select(from: number, to: number): Promise<void> {
		const document = this.#document;
		if (document) {
			if (this.#layout === 'paper') {
				await this.arrange('both'); // the text would cover the paper that was clicked
			}
			await vscode.window.showTextDocument(document, {
				viewColumn: this.#columnOf(document),
				selection: new vscode.Range(document.positionAt(from), document.positionAt(to)),
			});
		}
	}

	#page(webview: vscode.Webview): string {
		const url = (...parts: string[]) =>
			webview.asWebviewUri(vscode.Uri.joinPath(this.#extension, ...parts));
		return page({
			styles: ['base.css', 'result.css', 'instrument.css'].map((f) => url('media', f).toString()),
			script: url('dist', 'view.js').toString(),
			source: webview.cspSource,
			nonce: randomBytes(16).toString('base64'),
		});
	}
}

async function openLine(file: string, line: number): Promise<void> {
	const uri = vscode.Uri.file(file);
	const open = vscode.window.visibleTextEditors.find((e) => e.document.uri.fsPath === uri.fsPath);
	const at = new vscode.Range(line - 1, 0, line - 1, 0);
	try {
		await vscode.window.showTextDocument(uri, {
			viewColumn: open?.viewColumn ?? vscode.ViewColumn.One,
			selection: at,
		});
	} catch {
		void vscode.window.showWarningMessage(plain(`Musica cannot open ${file}.`));
	}
}

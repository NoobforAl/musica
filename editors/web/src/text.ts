// The place where people write: CodeMirror, with the help of Musica.

import {
	autocompletion,
	type Completion,
	type CompletionContext,
	type CompletionResult,
	closeBrackets,
	closeBracketsKeymap,
	completionKeymap,
} from '@codemirror/autocomplete';
import { defaultKeymap, history, historyKeymap, indentWithTab } from '@codemirror/commands';
import { bracketMatching, indentService, indentUnit } from '@codemirror/language';
import { type Diagnostic, lintGutter, setDiagnostics } from '@codemirror/lint';
import { highlightSelectionMatches, search, searchKeymap } from '@codemirror/search';
import {
	EditorState,
	type Extension,
	StateEffect,
	type StateEffectType,
	StateField,
	type Text,
} from '@codemirror/state';
import {
	Decoration,
	type DecorationSet,
	drawSelection,
	EditorView,
	highlightActiveLine,
	highlightActiveLineGutter,
	hoverTooltip,
	keymap,
	lineNumbers,
} from '@codemirror/view';
import { rich } from './explain.ts';
import type { Word } from './messages.ts';
import type { Edit, Fix, Mistake, Musica, Position, Range } from './musica.ts';
import { address } from './musica.ts';

/** Where a position of Musica is in the text. It may be from a moment ago, so it is kept inside. */
export function offset(doc: Text, at: Position): number {
	if (at.line >= doc.lines) {
		return doc.length;
	}
	const line = doc.line(at.line + 1);
	return Math.min(line.from + at.character, line.to);
}

export function position(doc: Text, at: number): Position {
	const line = doc.lineAt(at);
	return { line: line.number - 1, character: at - line.from };
}

const changes = (doc: Text, edits: Edit[]) =>
	edits.map(({ range, newText }) => ({
		from: offset(doc, range.start),
		to: offset(doc, range.end),
		insert: newText,
	}));

/** Marks that follow their words while someone writes, until new ones come. */
function marks(): { field: Extension; set: StateEffectType<DecorationSet> } {
	const set = StateEffect.define<DecorationSet>();
	const field = StateField.define<DecorationSet>({
		create: () => Decoration.none,
		update(before, { changes: changed, effects }) {
			let now = before.map(changed);
			for (const effect of effects) {
				if (effect.is(set)) {
					now = effect.value;
				}
			}
			return now;
		},
		provide: (f) => EditorView.decorations.from(f),
	});
	return { field, set };
}

const colours = marks();
const heard = marks();
const sounds = Decoration.mark({ class: 'sounds' });
const classes = new Map<string, Decoration>();

function colour(name: string): Decoration {
	let found = classes.get(name);
	if (!found) {
		found = Decoration.mark({ class: `m-${name}` });
		classes.set(name, found);
	}
	return found;
}

export interface Wishes {
	parent: HTMLElement;
	musica: Musica;
	/** The name of the file that is open. */
	name(): string;
	/** Leads to the page that explains a message. */
	explain(code: string): string;
	changed(text: string): void;
	play(): void;
	/** The user clicked a word with Ctrl, to hear the music from there. */
	hearFrom(at: number): void;
}

export class TextEditor {
	readonly view: EditorView;
	readonly #wishes: Wishes;
	readonly #extensions: Extension[];
	#version = 0;

	constructor(wishes: Wishes) {
		this.#wishes = wishes;
		this.#extensions = [
			lineNumbers(),
			lintGutter(),
			history(),
			drawSelection(),
			highlightActiveLine(),
			highlightActiveLineGutter(),
			highlightSelectionMatches(),
			bracketMatching(),
			closeBrackets(),
			search({ top: true }),
			EditorView.lineWrapping,
			indentUnit.of('    '),
			EditorState.tabSize.of(4),
			indentService.of(indent),
			autocompletion({ override: [(context) => this.#suggest(context)], icons: false }),
			hoverTooltip((_view, at) => this.#explain(at)),
			colours.field,
			heard.field,
			EditorView.contentAttributes.of({ 'aria-label': 'The music as text', spellcheck: 'false' }),
			EditorView.updateListener.of(({ docChanged, state }) => {
				if (docChanged) {
					this.#version++;
					wishes.changed(state.doc.toString());
					void this.#colour();
				}
			}),
			EditorView.domEventHandlers({
				mousedown: (event, view) => {
					if (!event.ctrlKey && !event.metaKey) {
						return false;
					}
					const at = view.posAtCoords({ x: event.clientX, y: event.clientY });
					if (at === null) {
						return false;
					}
					wishes.hearFrom(at);
					return true;
				},
			}),
			keymap.of([
				{
					key: 'Mod-Enter',
					run: () => {
						wishes.play();
						return true;
					},
				},
				{
					key: 'Shift-Alt-f',
					run: () => {
						void this.tidy();
						return true;
					},
				},
				...closeBracketsKeymap,
				...completionKeymap,
				...searchKeymap,
				...historyKeymap,
				...defaultKeymap,
				indentWithTab,
			]),
		];
		this.view = new EditorView({ parent: wishes.parent });
	}

	get text(): string {
		return this.view.state.doc.toString();
	}

	/** Goes up with each change. */
	get version(): number {
		return this.#version;
	}

	/** Shows another file, with a new history. */
	show(text: string): void {
		this.#version++;
		this.view.setState(EditorState.create({ doc: text, extensions: this.#extensions }));
		void this.#colour();
	}

	/** Goes to a place and shows it in the middle. */
	go(at: number): void {
		const to = Math.min(at, this.view.state.doc.length);
		const effects = EditorView.scrollIntoView(to, { y: 'center' });
		this.view.dispatch({ selection: { anchor: to }, effects });
		this.view.focus();
	}

	/** Lights up the words that sound. */
	light(places: { from: number; to: number }[], follow: boolean): void {
		const length = this.view.state.doc.length;
		const ranges = places
			.filter(({ from, to }) => from < to && to <= length)
			.map(({ from, to }) => sounds.range(from, to));
		const effects: StateEffect<unknown>[] = [heard.set.of(Decoration.set(ranges, true))];
		const [first] = places;
		if (follow && first && this.#hidden(first.from)) {
			effects.push(EditorView.scrollIntoView(Math.min(first.from, length), { y: 'center' }));
		}
		this.view.dispatch({ effects });
	}

	#hidden(at: number): boolean {
		const place = this.view.coordsAtPos(Math.min(at, this.view.state.doc.length));
		const box = this.view.scrollDOM.getBoundingClientRect();
		return !place || place.top < box.top || place.bottom > box.bottom;
	}

	async #colour(): Promise<void> {
		const version = this.#version;
		const words: Word[] = await this.#wishes.musica.words(this.text);
		if (version === this.#version) {
			const ranges = words.map((word) => colour(word.class).range(word.from, word.to));
			this.view.dispatch({ effects: colours.set.of(Decoration.set(ranges, true)) });
		}
	}

	/** Underlines mistakes. Each has its help, a way to correct it, and a link to read more. */
	async mistakes(mistakes: Mistake[]): Promise<void> {
		const version = this.#version;
		const { doc } = this.view.state;
		let fixes: Fix[] = [];
		if (mistakes.length > 0) {
			const all: Range = { start: position(doc, 0), end: position(doc, doc.length) };
			fixes = await this.#wishes.musica.fixes(this.#wishes.name(), mistakes, all);
		}
		if (version !== this.#version) {
			return; // new ones are on the way
		}
		const shown = mistakes.map((mistake): Diagnostic => {
			const own = fixes.filter((fix) => fix.diagnostics?.some((d) => same(d, mistake)));
			let severity: Diagnostic['severity'] = 'warning';
			if (mistake.severity === 1) {
				severity = 'error';
			}
			return {
				from: offset(doc, mistake.range.start),
				to: offset(doc, mistake.range.end),
				severity,
				message: mistake.message,
				renderMessage: () => this.#message(mistake),
				actions: own.map((fix) => ({ name: fix.title, apply: () => this.#fix(fix) })),
			};
		});
		this.view.dispatch(setDiagnostics(this.view.state, shown));
	}

	#message({ message, data, code }: Mistake): Node {
		const out = document.createElement('div');
		out.append(...paragraphs(message));
		if (data?.help && !message.includes(data.help)) {
			out.append(...paragraphs(data.help));
		}
		if (code && /^[A-Z]\d{3}$/.test(code)) {
			const link = document.createElement('a');
			link.href = this.#wishes.explain(code);
			link.target = '_blank';
			link.textContent = `More about ${code}`;
			out.append(link);
		}
		return out;
	}

	#fix(fix: Fix): void {
		const edits = fix.edit?.changes[address(this.#wishes.name())];
		if (edits) {
			this.view.dispatch({ changes: changes(this.view.state.doc, edits), userEvent: 'input' });
			this.view.focus();
		}
	}

	/** Puts the text in order, as musica fmt does. */
	async tidy(): Promise<void> {
		const version = this.#version;
		const edits = await this.#wishes.musica.tidy(this.#wishes.name());
		if (version === this.#version && edits.length > 0) {
			this.view.dispatch({ changes: changes(this.view.state.doc, edits), userEvent: 'format' });
		}
	}

	async #suggest(context: CompletionContext): Promise<CompletionResult | null> {
		const { state, pos, explicit } = context;
		const word = context.matchBefore(/[\p{L}\p{N}_#]+$/u);
		if (!word && !explicit && !/[."]$/.test(state.sliceDoc(pos - 1, pos))) {
			return null;
		}
		const items = await this.#wishes.musica.suggest(this.#wishes.name(), position(state.doc, pos));
		const [first] = items;
		if (!first || context.aborted) {
			return null;
		}
		let from = word?.from ?? pos;
		if (first.textEdit) {
			from = offset(state.doc, first.textEdit.range.start);
		}
		const options = items.map((item): Completion => {
			const text = item.textEdit?.newText ?? item.label;
			const more = item.additionalTextEdits ?? [];
			const option: Completion = {
				label: item.label,
				apply: (view, _option, start, end) => {
					const own = { from: start, to: end, insert: text };
					const all = view.state.changes([own, ...changes(view.state.doc, more)]);
					view.dispatch({
						changes: all,
						selection: { anchor: all.mapPos(end, 1) },
						userEvent: 'input.complete',
					});
				},
			};
			if (item.detail) {
				option.detail = item.detail;
			}
			if (item.sortText) {
				option.sortText = item.sortText;
			}
			if (item.documentation) {
				const docs = item.documentation;
				option.info = () => rich(docs);
			}
			return option;
		});
		return { from, options, validFor: /^[\p{L}\p{N}_#]*$/u };
	}

	async #explain(
		at: number
	): Promise<{ pos: number; end: number; create(): { dom: HTMLElement } } | null> {
		const { doc } = this.view.state;
		const found = await this.#wishes.musica.explain(this.#wishes.name(), position(doc, at));
		if (!found || doc !== this.view.state.doc) {
			return null;
		}
		return {
			pos: offset(doc, found.range.start),
			end: offset(doc, found.range.end),
			create: () => {
				const dom = rich(found.contents.value);
				dom.classList.add('explained');
				return { dom };
			},
		};
	}
}

const same = (a: Mistake, b: Mistake) =>
	a.code === b.code &&
	a.message === b.message &&
	a.range.start.line === b.range.start.line &&
	a.range.start.character === b.range.start.character;

function paragraphs(text: string): HTMLElement[] {
	return text
		.split('\n')
		.filter((line) => line.trim())
		.map((line) => {
			const p = document.createElement('p');
			p.textContent = line;
			return p;
		});
}

/** A new line stands under the last one, and further in after a {. */
function indent(context: { state: EditorState }, at: number): number {
	const line = context.state.doc.lineAt(at);
	// While Enter is pressed, the new line is still a part of the old one.
	let before = line;
	if (at === line.from && line.number > 1) {
		before = context.state.doc.line(line.number - 1);
	}
	const written = before.text.slice(0, Math.max(at - before.from, 0) || undefined);
	const deep = /^ */.exec(before.text)?.[0].length ?? 0;
	if (written.trimEnd().endsWith('{')) {
		return deep + 4;
	}
	return deep;
}

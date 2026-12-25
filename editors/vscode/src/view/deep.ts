// The result of a deep check, below the paper: six ratings, the tension curve and the findings.
// Texts from the music are only ever set as text. The curve escapes its own.

import type { DeepFinding, DeepPiece, DeepView, FromPage } from '../result/messages.ts';
import { drawTension, nearest } from '../result/tension.ts';

const svgNames = 'http://www.w3.org/2000/svg';
const element = (id: string) => document.getElementById(id) as HTMLElement;
const section = element('deep');
const style = element('style') as HTMLSelectElement;
const capital = (name: string) => name.charAt(0).toUpperCase() + name.slice(1);

/** What the tension is made of, in the words of the page. */
const parts = [
	['dissonance', 'Dissonance'],
	['key', 'Far from the key'],
	['height', 'High notes'],
	['density', 'Many notes'],
	['loudness', 'Loudness'],
	['chords', 'Changes of chord'],
	['rest', 'Rest after a phrase'],
] as const;

export interface DeepActions {
	send(message: FromPage): void;
	/** Shows a measure on the paper. note is the first byte of its first note. */
	toMeasure(measure: number, note: number): void;
}

/** A curve needs a few measures. */
const fewest = 4;

let redraw: (() => void)[] = [];
let width = 0;

function make<K extends keyof HTMLElementTagNameMap>(
	tag: K,
	name = '',
	...children: (Node | string)[]
): HTMLElementTagNameMap[K] {
	const made = document.createElement(tag);
	if (name) {
		made.className = name;
	}
	made.append(...children);
	return made;
}

export function listenToDeep(actions: DeepActions): void {
	const check = () => actions.send({ type: 'check', style: style.value });
	style.addEventListener('change', check);
	element('recheck').addEventListener('click', check);
	element('close').addEventListener('click', () => actions.send({ type: 'closeDeep' }));
	element('judged').addEventListener('click', () => section.scrollIntoView({ behavior: 'smooth' }));
	new ResizeObserver(() => {
		const now = element('result').clientWidth;
		if (now !== width) {
			width = now;
			for (const again of redraw) {
				again();
			}
		}
	}).observe(section);
}

export function showDeep(deep: DeepView | undefined, fresh: boolean, actions: DeepActions): void {
	section.hidden = !deep;
	element('judged').hidden = !deep;
	redraw = [];
	const result = element('result');
	if (!deep) {
		result.replaceChildren();
		return;
	}
	style.replaceChildren(
		...deep.styles.map(({ name, about }) => {
			const option = new Option(capital(name), name);
			option.title = about;
			return option;
		})
	);
	style.value = deep.style;
	element('old').hidden = !deep.old;
	section.classList.toggle('old', deep.old);
	width = result.clientWidth;
	result.replaceChildren(
		...deep.pieces.flatMap((p) => showPiece(p, deep.pieces.length > 1, actions)),
		...showFindings(deep.findings, actions)
	);
	if (fresh) {
		section.scrollIntoView();
	}
}

function showPiece(piece: DeepPiece, several: boolean, actions: DeepActions): HTMLElement[] {
	const out: HTMLElement[] = [];
	if (several) {
		out.push(make('h3', 'piece', piece.piece));
	}
	const some = piece.ratings.some((r) => r.value !== null);
	const ratings = make('ul', 'ratings');
	for (const { subject, value, about } of piece.ratings) {
		const row = make('li', '', make('span', 'subject', capital(subject)));
		if (value === null) {
			row.append(
				make('span', 'value', '–'),
				make('span', 'about', `Not enough music to say: ${about}`)
			);
			row.className = 'none';
		} else {
			const fill = make('i');
			fill.style.width = `${value}%`;
			const bar = make('span', 'meter', fill);
			bar.setAttribute('aria-hidden', 'true');
			row.append(make('span', 'value', String(value)), bar, make('span', 'about', about));
		}
		ratings.append(row);
	}
	if (some) {
		out.push(
			ratings,
			make(
				'p',
				'hint',
				'0 to 100 says how usual the music is for the style. It does not say how good it is.'
			)
		);
	}
	if (!some) {
		out.push(make('p', 'hint', 'This piece is too short for ratings.'));
	}
	if (piece.tension.length >= fewest) {
		out.push(...showTension(piece, actions));
	}
	for (const limit of piece.limits) {
		out.push(make('p', 'hint', limit));
	}
	return out;
}

function showTension(piece: DeepPiece, actions: DeepActions): HTMLElement[] {
	const { tension } = piece;
	const curve = make('div', 'curve');
	const picture = make('div', 'plot');
	const tip = make('div', 'tip');
	tip.hidden = true;
	curve.append(picture, tip);
	curve.tabIndex = 0;
	curve.setAttribute('role', 'slider');
	curve.setAttribute('aria-label', `Tension over the measures of ${piece.piece}`);
	curve.setAttribute('aria-valuemin', '1');
	curve.setAttribute('aria-valuemax', String(tension.length));
	let points: { x: number; y: number }[] = [];
	let at = 0;
	const cursor = document.createElementNS(svgNames, 'g');
	cursor.classList.add('cursor');
	const name = () => {
		const { measure, total } = tension[at] as DeepPiece['tension'][number];
		curve.setAttribute('aria-valuenow', String(at + 1));
		curve.setAttribute('aria-valuetext', `Measure ${measure}, tension ${total.toFixed(2)}`);
	};
	const hide = () => {
		tip.hidden = true;
		cursor.replaceChildren();
	};
	const point = (index: number) => {
		at = Math.min(Math.max(index, 0), tension.length - 1);
		name();
		const now = tension[at] as DeepPiece['tension'][number];
		const { x, y } = points[at] as { x: number; y: number };
		const line = document.createElementNS(svgNames, 'path');
		line.setAttribute('d', `M${x} 24V132`);
		const dot = document.createElementNS(svgNames, 'circle');
		dot.classList.add('dot');
		for (const [key, value] of Object.entries({ cx: x, cy: y, r: 5 })) {
			dot.setAttribute(key, String(value));
		}
		cursor.replaceChildren(line, dot);
		const list = make('dl');
		for (const [key, text] of parts) {
			if (key !== 'rest' || now.rest > 0) {
				list.append(make('dt', '', text), make('dd', '', now[key].toFixed(2)));
			}
		}
		tip.replaceChildren(
			make('strong', '', `Measure ${now.measure}: ${now.total.toFixed(2)}`),
			list
		);
		tip.hidden = false;
		// Beside the measure, where there is more room.
		let place = x + 14;
		if (x > curve.clientWidth / 2) {
			place = x - 14 - tip.offsetWidth;
		}
		tip.style.left = `${Math.max(0, place)}px`;
	};
	const go = () => {
		const now = tension[at];
		if (now?.place !== undefined) {
			actions.send({ type: 'deepPlace', place: now.place });
		}
		if (now) {
			actions.toMeasure(now.measure, now.note ?? -1);
		}
	};
	const paint = () => {
		const drawn = drawTension(piece, width);
		({ points } = drawn);
		picture.innerHTML = drawn.svg;
		picture.firstElementChild?.setAttribute('aria-hidden', 'true');
		picture.firstElementChild?.append(cursor);
		hide();
	};
	const under = (event: MouseEvent) =>
		nearest(points, event.clientX - picture.getBoundingClientRect().left);
	curve.addEventListener('pointermove', (event) => point(under(event)));
	curve.addEventListener('pointerleave', hide);
	curve.addEventListener('blur', hide);
	curve.addEventListener('focus', () => {
		if (curve.matches(':focus-visible')) {
			point(at);
		}
	});
	curve.addEventListener('click', (event) => {
		point(under(event));
		go();
	});
	curve.addEventListener('keydown', (event) => {
		const to: Record<string, number> = {
			ArrowLeft: at - 1,
			ArrowDown: at - 1,
			ArrowRight: at + 1,
			ArrowUp: at + 1,
			Home: 0,
			End: tension.length - 1,
		};
		const next = to[event.key];
		if (next !== undefined) {
			point(next);
		} else if (event.key === 'Enter') {
			go();
		} else {
			return;
		}
		event.preventDefault();
	});
	name();
	paint();
	redraw.push(paint);
	return [
		make('h3', '', 'Tension'),
		make(
			'p',
			'hint',
			'Click a measure to go there. It is a formula, not a measurement of feelings.'
		),
		curve,
		asTable(piece),
	];
}

/** The same numbers as text. They are written only when someone opens the table. */
function asTable({ tension }: DeepPiece): HTMLElement {
	const all = make('details', '', make('summary', '', 'As a table'));
	all.addEventListener(
		'toggle',
		() => {
			const row = (tag: 'th' | 'td', texts: string[]) =>
				make('tr', '', ...texts.map((t) => make(tag, '', t)));
			const head = make(
				'thead',
				'',
				row('th', ['Measure', 'Tension', ...parts.map(([, text]) => text)])
			);
			const body = make('tbody');
			for (const t of tension) {
				const numbers = [t.total, ...parts.map(([key]) => t[key])].map((n) => n.toFixed(2));
				body.append(row('td', [String(t.measure), ...numbers]));
			}
			all.append(make('div', 'table', make('table', '', head, body)));
		},
		{ once: true }
	);
	return all;
}

function showFindings(findings: DeepFinding[], actions: DeepActions): HTMLElement[] {
	const title = make('h3', '', 'What Musica noticed');
	if (findings.length === 0) {
		return [title, make('p', 'hint', 'Nothing special.')];
	}
	const link = (name: string, place: number | undefined, ...children: (Node | string)[]) => {
		const button = make('button', name, ...children);
		button.disabled = place === undefined;
		button.addEventListener('click', () => {
			if (place !== undefined) {
				actions.send({ type: 'deepPlace', place });
			}
		});
		return button;
	};
	const list = make('ul', 'findings');
	for (const f of findings) {
		const item = make(
			'li',
			'',
			link(
				'finding',
				f.place,
				make('span', '', f.text),
				make('span', 'line', `${f.code}, line ${f.line}`),
				make('span', 'help', f.help)
			)
		);
		if (f.also.length > 0) {
			item.append(make('div', 'also', ...f.also.map((a) => link('', a.place, a.text))));
		}
		list.append(item);
	}
	return [title, list];
}

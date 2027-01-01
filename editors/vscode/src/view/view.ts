// Runs inside the result panel.

import type { PlayerName } from '../protocol.ts';
import { describe, drawInstrument, stepAt, stepFromElsewhere } from '../result/instrument.ts';
import type { FromPage, Layout, Mark, Problem, ToPage, View } from '../result/messages.ts';
import type { Part } from '../result/part.ts';
import { clock } from '../time.ts';
import { ChangeBar } from './change.ts';
import { type DeepActions, listenToDeep, showDeep } from './deep.ts';

const vscode = acquireVsCodeApi<{ zoom: number; list?: boolean }>();
const send = (message: FromPage) => vscode.postMessage(message);
const element = (id: string) => document.getElementById(id) as HTMLElement;
const svgNames = 'http://www.w3.org/2000/svg';
const picture = element('picture');
const problem = element('problem');
const note = element('note');
const empty = element('empty');
const count = element('count');
const list = element('problems');

let zoom = vscode.getState()?.zoom ?? 1;
/** Whether the list of problems is open. Until the user chooses, it opens for mistakes. */
let listOpen = vscode.getState()?.list;
let cursor = { file: '', line: 0, from: 0, to: 0 };
/** The printed notes, with the place of their text. */
let printed: { g: SVGGElement; from: number; to: number; measure: number }[] = [];
let marked: Mark[] = [];

const remember = () => vscode.setState({ zoom, list: listOpen });

/** Paths from the program and from VS Code can differ in slashes and in the drive letter. */
const samePath = (a: string, b: string) => {
	const plain = (p: string) => p.replaceAll('\\', '/').replace(/^[a-z]:/i, (d) => d.toLowerCase());
	return plain(a) === plain(b);
};

function resize(): void {
	element('size').textContent = `${Math.round(100 * zoom)}%`;
	for (const svg of picture.querySelectorAll<SVGSVGElement>(':scope > svg')) {
		if (picture.classList.contains('score')) {
			// As wide as the panel, but no wider than a large sheet that is easy to read.
			svg.style.width = `calc(min(100%, 1400px) * ${zoom})`;
			continue;
		}
		svg.setAttribute('width', String(svg.viewBox.baseVal.width * zoom));
		svg.setAttribute('height', String(svg.viewBox.baseVal.height * zoom));
	}
}

function zoomBy(factor: number): void {
	const page = current;
	zoom = Math.min(4, Math.max(0.2, zoom * factor));
	remember();
	resize();
	turnTo(page);
	bar.place();
}

/** The sheets of the music, and the one that is in front of the reader, from 0. */
let sheets: SVGSVGElement[] = [];
let current = 0;

/** Gives every sheet the shape of A4 paper, also when the music ends earlier. */
function layPages(): void {
	sheets = [...picture.querySelectorAll<SVGSVGElement>(':scope > svg')];
	if (!picture.classList.contains('score')) {
		sheets = [];
	}
	for (const [i, svg] of sheets.entries()) {
		const { width, height } = svg.viewBox.baseVal;
		svg.setAttribute('preserveAspectRatio', 'xMidYMin meet');
		svg.style.aspectRatio = `${width} / ${Math.max(height, (width * 297) / 210)}`;
		svg.setAttribute('aria-label', `Page ${i + 1} of ${sheets.length}`);
	}
	element('pages').hidden = sheets.length < 2;
	showPage();
}

const barHeight = () => document.querySelector('header')?.offsetHeight ?? 0;

/** Finds the sheet that covers the middle of the panel, and shows its number. */
function showPage(): void {
	const middle = (barHeight() + window.innerHeight) / 2;
	const at = sheets.findIndex((s) => s.getBoundingClientRect().bottom > middle);
	current = at;
	if (at < 0) {
		current = Math.max(0, sheets.length - 1);
	}
	element('page').textContent = `${current + 1} / ${sheets.length}`;
	(element('before') as HTMLButtonElement).disabled = current === 0;
	(element('after') as HTMLButtonElement).disabled = current >= sheets.length - 1;
}

function turnTo(page: number, behavior: ScrollBehavior = 'instant'): void {
	const sheet = sheets[page];
	if (sheet) {
		const top = window.scrollY + sheet.getBoundingClientRect().top - barHeight() - 12;
		window.scrollTo({ top, behavior });
	}
}

const bar = new ChangeBar(send, () => [
	barHeight(),
	window.innerHeight - element('hands').offsetHeight,
]);

const fonts = new Set<string>();

/** Signs inside texts, such as the note of a tempo, come from a font in the picture. This page
 * allows no styles from there, so the font is loaded by itself. */
function loadFonts(): void {
	const form = /font-family: '(?<name>[^']+)'; src: url\(data:font\/woff2;base64,(?<data>[^)]+)\)/g;
	for (const style of picture.querySelectorAll('style')) {
		for (const { groups } of (style.textContent ?? '').matchAll(form)) {
			const { name = '', data = '' } = groups ?? {};
			if (!fonts.has(name)) {
				fonts.add(name);
				document.fonts.add(
					new FontFace(
						name,
						Uint8Array.from(atob(data), (c) => c.charCodeAt(0))
					)
				);
			}
		}
	}
}

/** Finds the notes in the sheet music. */
function findNotes(): void {
	printed = [];
	for (const g of picture.querySelectorAll<SVGGElement>('g.note')) {
		if (/^m\d+-\d+-\d+-\d+$/.test(g.id)) {
			const [from = 0, to = 0, measure = 0] = g.id.slice(1).split('-').map(Number);
			printed.push({ g, from, to, measure });
			g.classList.add('known');
		}
	}
}

/** How the chosen player plays, for each piece of the file, and the step that is shown. */
let parts: Part[] = [];
let shown = { part: 0, step: -1 };

const player = element('player') as HTMLSelectElement;

function showPlayers(players: PlayerName[], chosen: string): void {
	element('who').hidden = players.length === 0;
	let all = 'All players';
	if (players.length === 1) {
		all = 'Notes only';
	}
	player.replaceChildren(
		new Option(all, ''),
		...players.map(({ id, name }) => new Option(`${name}: how to play`, id))
	);
	player.value = chosen;
}

/** Shows what the hands do at a step, and marks its notes on the paper. */
function showStep(part: number, step: number): void {
	shown = { part, step };
	const music = parts[part];
	element('hands').hidden = !music;
	for (const n of printed) {
		n.g.classList.remove('step');
	}
	if (!music) {
		return;
	}
	// This picture is made here, and every text in it is escaped.
	element('instrument').innerHTML = drawInstrument(music, step);
	element('caption').textContent = describe(music, step);
	(element('back') as HTMLButtonElement).disabled = part === 0 && step <= 0;
	(element('next') as HTMLButtonElement).disabled =
		part === parts.length - 1 && step >= music.steps.length - 1;
	for (const g of notesOfStep(music, step)) {
		g.classList.add('step');
	}
}

/** The printed notes of a step. A pattern prints the same place of the text several times in a
 * measure, and then the notes from left to right are its steps in time. */
function notesOfStep(part: Part, step: number): SVGGElement[] {
	const now = part.steps[step];
	if (!now) {
		return [];
	}
	const out = new Set<SVGGElement>();
	for (const { from } of now.touches) {
		const all = printed.filter((n) => n.from === from && n.measure === now.measure);
		const times = part.steps.filter(
			(s) => s.measure === now.measure && s.touches.some((t) => t.from === from)
		);
		const columns: { x: number; notes: SVGGElement[] }[] = [];
		for (const { g } of all) {
			const { left, width } = (g.querySelector('.notehead') ?? g).getBoundingClientRect();
			const x = left + width / 2;
			const column = columns.find((c) => Math.abs(c.x - x) < width * 0.8);
			if (column) {
				column.notes.push(g);
			} else {
				columns.push({ x, notes: [g] });
			}
		}
		columns.sort((a, b) => a.x - b.x);
		let found = columns;
		if (columns.length === times.length) {
			found = columns.slice(times.indexOf(now), times.indexOf(now) + 1);
		}
		for (const g of found.flatMap((c) => c.notes)) {
			out.add(g);
		}
	}
	return [...out];
}

/** Takes new music, and stays at the same step if the player is the same. */
function keepStep(next: Part[]): void {
	const same = next[shown.part]?.player === parts[shown.part]?.player;
	parts = next;
	if (same) {
		showStep(shown.part, Math.min(shown.step, (parts[shown.part]?.steps.length ?? 0) - 1));
	} else {
		showStep(0, -1);
	}
}

/** Goes to the note before or after, also into the next piece of the file. */
function walk(by: 1 | -1): void {
	let { part, step } = shown;
	step += by;
	if (step >= (parts[part]?.steps.length ?? 0) && part < parts.length - 1) {
		[part, step] = [part + 1, 0];
	} else if (step < 0 && part > 0) {
		part--;
		step = (parts[part]?.steps.length ?? 0) - 1;
	}
	step = Math.min(Math.max(step, 0), (parts[part]?.steps.length ?? 0) - 1);
	showStep(part, step);
	const first = picture.querySelector('.note.step');
	if (first) {
		keepInSight(first);
	}
}

/** Shows the step that begins with one of these places of the text. now is how far the music is
 * into the measure, if it plays. */
function stepTo(places: number[], measure: number, now?: number): void {
	for (const [i, part] of parts.entries()) {
		const step = stepAt(part, places, measure, now);
		if (step >= 0) {
			showStep(i, step);
			return;
		}
	}
	const elsewhere = parts[shown.part];
	if (elsewhere && now !== undefined) {
		const step = stepFromElsewhere(elsewhere, measure, now);
		if (step >= 0 && step !== shown.step) {
			showStep(shown.part, step);
		}
	}
}

/** Shows the step of one printed note. */
function showClicked(place: { g: SVGGElement; from: number; measure: number }): void {
	for (const [i, part] of parts.entries()) {
		const step = part.steps.findIndex(
			(s, k) =>
				s.measure === place.measure &&
				s.touches.some((t) => t.from === place.from) &&
				notesOfStep(part, k).includes(place.g)
		);
		if (step >= 0) {
			showStep(i, step);
			return;
		}
	}
}

/** Follows the cursor in the text, unless a note of its line is shown already. */
function stepToCursor(): void {
	const here = printed.filter((n) => n.g.classList.contains('here'));
	const [first] = here;
	if (first && !here.some((n) => n.g.classList.contains('step'))) {
		stepTo([first.from], first.measure);
	}
}

/** Scrolls to a note that is outside the panel or behind the picture of the instrument. */
function keepInSight(printedNote: Element): void {
	const { top, bottom } = printedNote.getBoundingClientRect();
	const floor = window.innerHeight - element('hands').offsetHeight;
	if (top < barHeight() + 20 || bottom > floor - 20) {
		printedNote.scrollIntoView({ block: 'center', behavior: 'smooth' });
	}
}

function markSounding(places: number[], measure: number): void {
	const now = new Set(places);
	let first: SVGGElement | undefined;
	for (const n of printed) {
		let sounds = n.measure === measure && now.has(n.from);
		if (sounds && parts.length > 0) {
			sounds = n.g.classList.contains('step'); // which of the notes from this place it is
		}
		n.g.classList.toggle('sounding', sounds);
		if (sounds) {
			first ??= n.g;
		}
	}
	if (first) {
		keepInSight(first);
	}
}

/** Draws a ring around each note with a problem: a full one for a mistake, a dashed one for a
 * warning. */
function markProblems(): void {
	for (const old of picture.querySelectorAll('.ring, .why')) {
		old.remove();
	}
	const all = new Map(marked.map((m) => [`${m.from}-${m.to}`, m]));
	for (const n of printed) {
		const mark = all.get(`${n.from}-${n.to}`);
		n.g.classList.toggle('error', mark?.severity === 'error');
		n.g.classList.toggle('warning', mark?.severity === 'warning');
		if (!mark) {
			continue;
		}
		const why = document.createElementNS(svgNames, 'title');
		why.classList.add('why');
		why.textContent = mark.text;
		n.g.prepend(why);
		const head = n.g.querySelector<SVGGraphicsElement>('.notehead') ?? n.g;
		const { x, y, width, height } = head.getBBox();
		const ring = document.createElementNS(svgNames, 'ellipse');
		ring.classList.add('ring');
		const shape = {
			cx: x + width / 2,
			cy: y + height / 2,
			rx: width * 1.1 + 60,
			ry: height * 0.9 + 60,
		};
		for (const [name, value] of Object.entries(shape)) {
			ring.setAttribute(name, String(value));
		}
		n.g.append(ring);
	}
}

const several = (n: number, word: string) => {
	let ending = 's';
	if (n === 1) {
		ending = '';
	}
	return `${n} ${word}${ending}`;
};

function showProblems(problems: Problem[]): void {
	const errors = problems.filter((p) => p.severity === 'error').length;
	const warnings = problems.length - errors;
	const counts: string[] = [];
	if (errors > 0) {
		counts.push(several(errors, 'error'));
	}
	if (warnings > 0) {
		counts.push(several(warnings, 'warning'));
	}
	(count.querySelector('span') as HTMLElement).textContent = counts.join(', ');
	count.hidden = problems.length === 0;
	(count.firstElementChild as HTMLElement).className = `sign ${problems[0]?.severity}`;
	const open = problems.length > 0 && (listOpen ?? errors > 0);
	list.hidden = !open;
	count.setAttribute('aria-expanded', String(open));
	list.replaceChildren(
		...problems.map((p) => {
			const item = document.createElement('li');
			const button = document.createElement('button');
			const sign = document.createElement('i');
			sign.className = `sign ${p.severity}`;
			const line = document.createElement('span');
			line.className = 'line';
			line.textContent = `line ${p.line}`;
			const text = document.createElement('span');
			text.textContent = p.text;
			button.append(sign, text, line);
			if (p.help) {
				const help = document.createElement('span');
				help.className = 'help';
				help.textContent = p.help;
				button.append(help);
			}
			button.addEventListener('click', () => send({ type: 'place', from: p.from, to: p.to }));
			item.append(button);
			return item;
		})
	);
}

/** Paints a picture on white and gives back a PNG file. */
async function paint(svg: string, width: number, height: number): Promise<ArrayBuffer> {
	const address = URL.createObjectURL(new Blob([svg], { type: 'image/svg+xml' }));
	try {
		const image = new Image(width, height);
		image.src = address;
		await image.decode();
		const canvas = document.createElement('canvas');
		canvas.width = width;
		canvas.height = height;
		const context = canvas.getContext('2d', { alpha: false });
		if (!context) {
			throw new Error('There is not enough memory to paint the page.');
		}
		context.fillStyle = '#fff';
		context.fillRect(0, 0, width, height);
		context.drawImage(image, 0, 0, width, height);
		const png = await new Promise<Blob | null>((resolve) => {
			canvas.toBlob(resolve, 'image/png');
		});
		if (!png) {
			throw new Error('There is not enough memory to paint the page.');
		}
		return await png.arrayBuffer();
	} finally {
		URL.revokeObjectURL(address);
	}
}

function say(text: string): void {
	note.textContent = text;
	note.hidden = text === '';
}

function showEmpty(text: string, again = false): void {
	empty.hidden = text === '';
	(empty.querySelector('p') as HTMLElement).textContent = text;
	element('again').hidden = !again;
}

/** Above the last good page if there is one, or else in the middle of the empty panel. */
function showProblem(text: string, again: boolean): void {
	const alone = picture.childElementCount === 0;
	problem.hidden = alone;
	(problem.querySelector('span') as HTMLElement).textContent = text;
	if (alone) {
		showEmpty(text, again);
	}
}

/** The place in the music. The user can drag it. */
const where = element('where') as HTMLInputElement;
/** Until then, old news about the place is not shown: the user is moving it, or it just moved. */
let held = 0;

/** Goes to another time. */
function jump(to: number): void {
	const seconds = Math.min(Math.max(to, 0), Number(where.max));
	held = Date.now() + 250;
	where.value = String(seconds);
	showPlace();
	send({ type: 'seek', seconds });
}

/** Shows the time that the user is dragging to. */
function showPlace(): void {
	const [now, length] = [Number(where.value), Number(where.max)];
	element('now').textContent = `${clock(now)} / ${clock(length)}`;
	const line = element('progress').firstElementChild as HTMLElement;
	line.style.transform = `scaleX(${Math.min(1, now / Math.max(length, 0.1))})`;
}

function showPlaying(now?: { measure: number; seconds: number; length: number }): void {
	const playing = now !== undefined;
	document.body.classList.toggle('playing', playing);
	const button = element('play');
	let [name, key] = ['Play', 'F5'];
	if (playing) {
		[name, key] = ['Stop', 'Shift+F5'];
	}
	button.title = `${name} (${key})`;
	button.setAttribute('aria-label', name);
	const text = element('now');
	text.hidden = !playing;
	const line = element('progress').firstElementChild as HTMLElement;
	if (!playing) {
		line.style.transform = '';
	}
	element('jump').hidden = !playing;
	where.hidden = !playing;
	if (now && Date.now() > held) {
		where.max = String(now.length);
		where.value = String(now.seconds);
		where.setAttribute('aria-valuetext', `${clock(now.seconds)} of ${clock(now.length)}`);
		text.textContent = `Measure ${now.measure}  ·  ${clock(now.seconds)} / ${clock(now.length)}`;
		line.style.transform = `scaleX(${Math.min(1, now.seconds / Math.max(now.length, 0.1))})`;
	}
}

/** How loud the music is heard. */
const slider = element('volume') as HTMLInputElement;
let muted = false;

function showVolume(): void {
	const off = muted || slider.value === '0';
	document.body.classList.toggle('silent', off);
	slider.title = `Volume: ${slider.value}%. It does not change the music or saved files`;
	const button = element('mute');
	button.setAttribute('aria-pressed', String(off));
	button.title = 'Sound off';
	if (off) {
		button.title = 'Sound on';
	}
}

function changeVolume(): void {
	showVolume();
	send({ type: 'volume', percent: Number(slider.value), muted });
}

function showLayout(layout: Layout): void {
	for (const button of document.querySelectorAll<HTMLElement>('[data-layout]')) {
		button.setAttribute('aria-pressed', String(button.dataset.layout === layout));
	}
}

function markCursor(): void {
	for (const n of printed) {
		n.g.classList.toggle('here', n.from >= cursor.from && n.from < cursor.to);
	}
	for (const g of picture.querySelectorAll<SVGGElement>('.note[data-line]')) {
		const here =
			Number(g.dataset.line) === cursor.line && samePath(g.dataset.file ?? '', cursor.file);
		g.classList.toggle('here', here);
	}
}

const deepActions: DeepActions = {
	send,
	toMeasure(measure, from) {
		const first = printed.find((n) => n.measure === measure && n.from === from);
		first?.g.scrollIntoView({ block: 'center', behavior: 'smooth' });
	},
};

window.addEventListener('message', ({ data }: MessageEvent<ToPage>) => {
	switch (data.type) {
		case 'picture':
			// The extension made this picture and escaped every text in it.
			picture.innerHTML = data.svg;
			picture.classList.remove('old', 'score', 'hand');
			printed = [];
			bar.show(undefined, []);
			problem.hidden = true;
			say('');
			showEmpty('');
			if (data.svg) {
				say(data.note);
			} else {
				showEmpty(data.note);
			}
			resize();
			layPages();
			element('who').hidden = true;
			parts = [];
			showStep(0, -1);
			markCursor();
			break;
		case 'score':
			// Verovio made these pictures. It escapes every text, and this page allows no scripts.
			picture.innerHTML = data.pages.join('').replace(/<\?xml[^>]*\?>/g, '');
			picture.classList.remove('old');
			picture.classList.add('score');
			picture.classList.toggle('hand', data.hand);
			problem.hidden = true;
			say(data.note);
			showEmpty('');
			loadFonts();
			findNotes();
			resize();
			layPages();
			markProblems();
			markCursor();
			showPlayers(data.players, data.player);
			keepStep(data.parts);
			break;
		case 'chosen':
			bar.show(data.chosen, printed, data.why);
			break;
		case 'sounding':
			stepTo(data.places, data.measure, data.in);
			markSounding(data.places, data.measure);
			break;
		case 'problem':
			picture.classList.add('old');
			say('');
			showProblem(data.text, data.again);
			break;
		case 'playing':
			showPlaying(data.now);
			break;
		case 'volume':
			slider.value = String(data.percent);
			muted = data.muted;
			showVolume();
			break;
		case 'busy':
			document.body.classList.toggle('busy', data.busy);
			break;
		case 'view':
			choice.value = data.view;
			break;
		case 'problems':
			marked = data.marks;
			showProblems(data.list);
			markProblems();
			break;
		case 'layout':
			showLayout(data.layout);
			break;
		case 'paint':
			paint(data.svg, data.width, data.height).then(
				(png) => vscode.postMessage({ type: 'painted', id: data.id, png } satisfies FromPage),
				(error) => send({ type: 'painted', id: data.id, problem: String(error?.message ?? error) })
			);
			break;
		case 'deep':
			showDeep(data.deep, data.fresh, deepActions);
			break;
		case 'cursor':
			cursor = data;
			markCursor();
			stepToCursor();
			break;
	}
});

picture.addEventListener('click', (event) => {
	const clicked = (event.target as Element).closest<SVGGElement>('.note');
	const place = printed.find((n) => n.g === clicked);
	if (place) {
		showClicked(place);
		bar.click(place, printed);
		send({ type: 'note', from: place.from, to: place.to, measure: place.measure });
	} else if (clicked?.dataset.line) {
		send({
			type: 'open',
			file: clicked.dataset.file ?? '',
			line: Number(clicked.dataset.line),
		});
	} else {
		bar.show(undefined, []);
		send({ type: 'unchoose' });
	}
});
element('play').addEventListener('click', () => {
	if (document.body.classList.contains('playing')) {
		send({ type: 'stop' });
	} else {
		send({ type: 'play' });
	}
});
where.addEventListener('input', () => {
	held = Number.POSITIVE_INFINITY;
	showPlace();
});
where.addEventListener('change', () => jump(Number(where.value)));
where.addEventListener('keydown', (event) => {
	const by = { ArrowLeft: -5, ArrowDown: -5, ArrowRight: 5, ArrowUp: 5 }[event.key];
	if (by) {
		event.preventDefault();
		jump(Number(where.value) + by);
	}
});
element('backward').addEventListener('click', () => jump(Number(where.value) - 5));
element('forward').addEventListener('click', () => jump(Number(where.value) + 5));
slider.addEventListener('input', () => {
	muted = false;
	changeVolume();
});
element('mute').addEventListener('click', () => {
	if (slider.value === '0') {
		slider.value = '50'; // else the button would seem to do nothing
		muted = false;
	} else {
		muted = !muted;
	}
	changeVolume();
});
element('before').addEventListener('click', () => turnTo(current - 1, 'smooth'));
element('after').addEventListener('click', () => turnTo(current + 1, 'smooth'));
window.addEventListener('scroll', showPage, { passive: true });
window.addEventListener('resize', showPage);
element('size').addEventListener('click', () => zoomBy(1 / zoom));
window.addEventListener(
	'wheel',
	(event) => {
		if (event.ctrlKey) {
			event.preventDefault();
			zoomBy(1.1 ** -Math.sign(event.deltaY));
		}
	},
	{ passive: false }
);
element('smaller').addEventListener('click', () => zoomBy(1 / 1.25));
element('larger').addEventListener('click', () => zoomBy(1.25));

element('back').addEventListener('click', () => walk(-1));
element('next').addEventListener('click', () => walk(1));
player.addEventListener('change', () => send({ type: 'player', player: player.value }));

const choice = element('view') as HTMLSelectElement;
choice.addEventListener('change', () => {
	send({ type: 'view', view: choice.value as View });
});
for (const button of document.querySelectorAll<HTMLElement>('[data-layout]')) {
	button.addEventListener('click', () =>
		send({ type: 'layout', layout: button.dataset.layout as Layout })
	);
}
element('export').addEventListener('click', () => send({ type: 'export' }));
element('again').addEventListener('click', () => send({ type: 'again' }));
count.addEventListener('click', () => {
	listOpen = Boolean(list.hidden);
	remember();
	list.hidden = !listOpen;
	count.setAttribute('aria-expanded', String(listOpen));
});

listenToDeep(deepActions);
send({ type: 'ready' });

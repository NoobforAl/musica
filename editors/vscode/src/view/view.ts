// Runs inside the result panel.

import type { FromPage, Layout, Mark, Problem, ToPage, View } from '../result/messages.ts';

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

function markSounding(places: number[], measure: number): void {
	const now = new Set(places);
	let first: SVGGElement | undefined;
	for (const n of printed) {
		const sounds = n.measure === measure && now.has(n.from);
		n.g.classList.toggle('sounding', sounds);
		if (sounds) {
			first ??= n.g;
		}
	}
	if (first) {
		const { top, bottom } = first.getBoundingClientRect();
		if (top < 60 || bottom > window.innerHeight - 60) {
			first.scrollIntoView({ block: 'center', behavior: 'smooth' });
		}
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
	const parts: string[] = [];
	if (errors > 0) {
		parts.push(several(errors, 'error'));
	}
	if (warnings > 0) {
		parts.push(several(warnings, 'warning'));
	}
	(count.querySelector('span') as HTMLElement).textContent = parts.join(', ');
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

const clock = (seconds: number) =>
	`${Math.floor(seconds / 60)}:${String(Math.floor(seconds % 60)).padStart(2, '0')}`;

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
	line.style.transform = '';
	if (now) {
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

window.addEventListener('message', ({ data }: MessageEvent<ToPage>) => {
	switch (data.type) {
		case 'picture':
			// The extension made this picture and escaped every text in it.
			picture.innerHTML = data.svg;
			picture.classList.remove('old', 'score', 'hand');
			printed = [];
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
			break;
		case 'sounding':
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
		case 'cursor':
			cursor = data;
			markCursor();
			break;
	}
});

picture.addEventListener('click', (event) => {
	const clicked = (event.target as Element).closest<SVGGElement>('.note');
	const place = printed.find((n) => n.g === clicked);
	if (place) {
		send({ type: 'note', from: place.from, to: place.to });
	} else if (clicked?.dataset.line) {
		send({
			type: 'open',
			file: clicked.dataset.file ?? '',
			line: Number(clicked.dataset.line),
		});
	}
});
element('play').addEventListener('click', () => {
	if (document.body.classList.contains('playing')) {
		send({ type: 'stop' });
	} else {
		send({ type: 'play' });
	}
});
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

send({ type: 'ready' });

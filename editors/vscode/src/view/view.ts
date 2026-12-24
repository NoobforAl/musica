// Runs inside the result panel.

import type { FromPage, ToPage, View } from '../result/messages.ts';

const vscode = acquireVsCodeApi<{ zoom: number; view: View }>();
const send = (message: FromPage) => vscode.postMessage(message);
const element = (id: string) => document.getElementById(id) as HTMLElement;
const picture = element('picture');
const problem = element('problem');
const note = element('note');

let zoom = vscode.getState()?.zoom ?? 1;
let view: View = vscode.getState()?.view ?? 'hand';
let cursor = { file: '', line: 0, from: 0, to: 0 };
/** The printed notes, with the place of their text. */
let printed: { g: SVGGElement; from: number; to: number; measure: number }[] = [];

/** Paths from the program and from VS Code can differ in slashes and in the drive letter. */
const samePath = (a: string, b: string) => {
	const plain = (p: string) => p.replaceAll('\\', '/').replace(/^[a-z]:/i, (d) => d.toLowerCase());
	return plain(a) === plain(b);
};

function resize(): void {
	for (const svg of picture.querySelectorAll<SVGSVGElement>(':scope > svg')) {
		if (picture.classList.contains('score')) {
			svg.style.width = `${100 * zoom}%`; // of the panel
			continue;
		}
		svg.setAttribute('width', String(svg.viewBox.baseVal.width * zoom));
		svg.setAttribute('height', String(svg.viewBox.baseVal.height * zoom));
	}
}

function zoomBy(factor: number): void {
	zoom = Math.min(4, Math.max(0.2, zoom * factor));
	vscode.setState({ zoom, view });
	resize();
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
			note.textContent = data.note;
			resize();
			markCursor();
			break;
		case 'score':
			// Verovio made these pictures. It escapes every text, and this page allows no scripts.
			picture.innerHTML = data.pages.join('').replace(/<\?xml[^>]*\?>/g, '');
			picture.classList.remove('old');
			picture.classList.add('score');
			picture.classList.toggle('hand', data.hand);
			problem.hidden = true;
			note.textContent = data.note;
			findNotes();
			resize();
			markCursor();
			break;
		case 'sounding':
			markSounding(data.places, data.measure);
			break;
		case 'problem':
			picture.classList.add('old');
			problem.hidden = false;
			problem.textContent = data.text;
			note.textContent = '';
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
element('smaller').addEventListener('click', () => zoomBy(1 / 1.25));
element('larger').addEventListener('click', () => zoomBy(1.25));

const choice = element('view') as HTMLSelectElement;
choice.value = view;
choice.addEventListener('change', () => {
	view = choice.value as View;
	vscode.setState({ zoom, view });
	send({ type: 'view', view });
});

send({ type: 'ready' });
if (view !== 'hand') {
	send({ type: 'view', view });
}

// Runs inside the result panel.

import type { FromPage, ToPage } from '../result/messages.ts';

const vscode = acquireVsCodeApi<{ zoom: number }>();
const send = (message: FromPage) => vscode.postMessage(message);
const element = (id: string) => document.getElementById(id) as HTMLElement;
const picture = element('picture');
const problem = element('problem');
const note = element('note');

let zoom = vscode.getState()?.zoom ?? 1;
let cursor = { file: '', line: 0 };

/** Paths from the program and from VS Code can differ in slashes and in the drive letter. */
const samePath = (a: string, b: string) => {
	const plain = (p: string) => p.replaceAll('\\', '/').replace(/^[a-z]:/i, (d) => d.toLowerCase());
	return plain(a) === plain(b);
};

function resize(): void {
	const svg = picture.querySelector('svg');
	if (!svg) {
		return;
	}
	svg.setAttribute('width', String(svg.viewBox.baseVal.width * zoom));
	svg.setAttribute('height', String(svg.viewBox.baseVal.height * zoom));
}

function zoomBy(factor: number): void {
	zoom = Math.min(4, Math.max(0.2, zoom * factor));
	vscode.setState({ zoom });
	resize();
}

function markCursor(): void {
	for (const g of picture.querySelectorAll<SVGGElement>('.note')) {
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
			picture.classList.remove('old');
			problem.hidden = true;
			note.textContent = data.note;
			resize();
			markCursor();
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
	if (clicked) {
		send({
			type: 'open',
			file: clicked.dataset.file ?? '',
			line: Number(clicked.dataset.line),
		});
	}
});
element('smaller').addEventListener('click', () => zoomBy(1 / 1.25));
element('larger').addEventListener('click', () => zoomBy(1.25));

send({ type: 'ready' });

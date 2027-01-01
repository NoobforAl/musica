// The editor on the website: write music, see it on paper, and hear the notes.

import { freeName, type Kept, keep, largest, read, toName } from './files.ts';
import type { Piece, Sounding } from './messages.ts';
import { type Mistake, Musica, Paper } from './musica.ts';
import { pack, unpack } from './share.ts';
import { Player } from './sound.ts';
import { offset, TextEditor } from './text.ts';

/** From site/script.js: the slider and the button for how loud everything is. */
declare function loudness(bar: Element, audio: { volume: number; muted: boolean }): void;

interface Example {
	id: string;
	title: string;
	files: Record<string, string>;
}

const byId = <T extends HTMLElement>(id: string) => document.getElementById(id) as T;
const base = document.body.dataset.base ?? '';
const clock = (s: number) => `${Math.floor(s / 60)}:${String(Math.floor(s % 60)).padStart(2, '0')}`;

const examples = JSON.parse(byId('examples').textContent ?? '[]') as Example[];
const list = byId('files');
const problems = byId('problems');
const state = byId('state');
const paper = byId('paper');
const play = byId<HTMLButtonElement>('play');
const where = byId<HTMLInputElement>('where');
const time = byId('time');
const choose = byId<HTMLSelectElement>('piece');
const bar = byId('bar');

const musica = new Musica();
const verovio = new Paper();

// The files

const start = examples[0]?.files ?? { 'song.muse': '' };
const kept: Kept = read(localStorage) ?? { files: { ...start }, open: Object.keys(start)[0] ?? '' };

const say = (words: string) => {
	state.textContent = words;
};

function save(): void {
	if (!keep(localStorage, kept)) {
		say('This browser cannot keep your files. Download them before you leave.');
	}
}

let typed = 0;
const text = new TextEditor({
	parent: byId('text-editor'),
	musica,
	name: () => kept.open,
	explain: (code) => `${base}mistakes.html#${code}`,
	changed: (now) => {
		kept.files[kept.open] = now;
		musica.change(kept.open, now);
		clearTimeout(typed);
		typed = window.setTimeout(() => {
			save();
			void make();
		}, 300);
	},
	play: () => void toggle(),
	hearFrom: (at) => {
		const note = sounding.find((n) => n.to > at);
		if (note && made.version === text.version) {
			void begin(note.at);
		}
	},
});

function listFiles(): void {
	list.replaceChildren(
		...Object.keys(kept.files)
			.sort()
			.map((name) => {
				const item = document.createElement('li');
				const button = document.createElement('button');
				button.type = 'button';
				button.textContent = name;
				if (name === kept.open) {
					button.setAttribute('aria-current', 'true');
				}
				button.addEventListener('click', () => show(name));
				item.append(button);
				return item;
			})
	);
}

/** Opens a file. */
function show(name: string): void {
	player?.stop();
	stopped();
	kept.open = name;
	save();
	listFiles();
	showMistakes([]);
	text.show(kept.files[name] ?? '');
	chosen = '';
	paper.replaceChildren();
	byId('waits').hidden = true;
	marked = new Map();
	void make();
	// What was known about it before the last time.
	const known = mistakes.get(name);
	if (known) {
		showMistakes(known);
	}
}

/** Puts files beside the others. One with the same name and another text gets a new name. */
function bring(files: Record<string, string>): void {
	let first = '';
	for (const [wish, content] of Object.entries(files)) {
		let name = wish;
		if (kept.files[name] !== content) {
			name = freeName(kept.files, wish);
			kept.files[name] = content;
			musica.open(name, content);
		}
		first ||= name;
	}
	musica.files(kept.files);
	show(first);
}

byId('new').addEventListener('click', () => {
	const name = toName(prompt('The name of the new file:', freeName(kept.files, 'song')) ?? '');
	if (name) {
		bring({
			[freeName(kept.files, name)]:
				'composition "My Song" {\n    instrument Piano\n    meter 4/4\n\n    measure 1 {\n        C4 quarter  D4 quarter  E4 half\n    }\n}\n',
		});
		text.view.focus();
	}
});

byId('rename').addEventListener('click', () => {
	const before = kept.open;
	const typedName = prompt('The new name:', before);
	if (typedName === null || typedName.trim() === before) {
		return;
	}
	const name = toName(typedName);
	if (!name || kept.files[name] !== undefined) {
		alert(
			'Choose another name. It can have letters, numbers and -, and no other file may have it.'
		);
		return;
	}
	const content = kept.files[before] ?? '';
	delete kept.files[before];
	kept.files[name] = content;
	musica.close(before);
	musica.open(name, content);
	musica.files(kept.files);
	show(name);
});

byId('delete').addEventListener('click', () => {
	if (!confirm(`Delete ${kept.open}? It is only in this browser, so it cannot come back.`)) {
		return;
	}
	musica.close(kept.open);
	mistakes.delete(kept.open);
	delete kept.files[kept.open];
	const [next] = Object.keys(kept.files).sort();
	if (next === undefined) {
		bring(start);
	} else {
		musica.files(kept.files);
		show(next);
	}
});

const open = byId<HTMLSelectElement>('example');
open.append(...examples.map(({ id, title }) => new Option(title, id)));
open.addEventListener('change', () => {
	const example = examples.find(({ id }) => id === open.value);
	open.value = '';
	if (example) {
		bring(example.files);
	}
});

const own = byId<HTMLInputElement>('own');
byId('from-computer').addEventListener('click', () => own.click());
own.addEventListener('change', async () => {
	const files: Record<string, string> = {};
	for (const file of own.files ?? []) {
		const name = toName(file.name);
		if (name && file.size <= largest) {
			files[name] = (await file.text()).replaceAll('\r\n', '\n');
		} else {
			say(`${file.name} cannot be opened. Musica reads .muse files here.`);
		}
	}
	own.value = '';
	if (Object.keys(files).length > 0) {
		bring(files);
	}
});

// Mistakes

const mistakes = new Map<string, Mistake[]>();

musica.onMistakes = (name, found) => {
	mistakes.set(name, found);
	if (name === kept.open) {
		showMistakes(found);
	}
};

function showMistakes(found: Mistake[]): void {
	void text.mistakes(found);
	const errors = found.filter((m) => m.severity === 1);
	problems.replaceChildren(
		...[...errors, ...found.filter((m) => m.severity !== 1)].map((mistake) => {
			const item = document.createElement('li');
			const button = document.createElement('button');
			button.type = 'button';
			const line = document.createElement('b');
			line.textContent = `Line ${mistake.range.start.line + 1}`;
			if (mistake.severity === 1) {
				item.className = 'error';
			}
			button.append(line, ` ${mistake.message.split('\n')[0]}`);
			button.addEventListener('click', () =>
				text.go(offset(text.view.state.doc, mistake.range.start))
			);
			item.append(button);
			return item;
		})
	);
	problems.hidden = found.length === 0;
	byId('fine').hidden = found.length > 0 || !ready;
}

// From the text to the paper and the notes

let ready = false;
let chosen = '';
let made: { piece?: Piece; version: number } = { version: -1 };
let sounding: Sounding[] = [];
let marked = new Map<string, Element>();

/** How wide the paper is drawn: as many notes on a line as can be read at this size. */
const width = () => Math.round(Math.max(700, Math.min(1900, paper.clientWidth * 2.3)));

async function make(): Promise<void> {
	if (!ready) {
		return;
	}
	const { version } = text;
	const piece = await musica.piece(kept.files, kept.open, chosen);
	if (version !== text.version) {
		return;
	}
	paper.classList.toggle('old', piece.mistakes);
	if (piece.mistakes) {
		byId('waits').hidden = false;
		return;
	}
	byId('waits').hidden = true;
	say(piece.problem ?? '');
	if (piece.problem) {
		play.disabled = true;
		return;
	}
	made = { piece, version };
	listPieces(piece);
	play.disabled = piece.notes.length === 0;
	where.max = String(piece.seconds);
	if (!player?.playing) {
		showTime(Math.min(Number(where.value), piece.seconds));
	}
	sounding = await musica.sounding(''); // the words can light up before the paper is there
	const pages = await verovio.draw(piece.sheets, width());
	if (!pages || version !== text.version) {
		return;
	}
	const drawn = pages.map(picture);
	sounding = await musica.sounding(pages.join('\n'));
	paper.replaceChildren(...drawn);
	marked = new Map([...paper.querySelectorAll('[id]')].map((e) => [e.id, e]));
}

/** A picture from Verovio. It may hold words from a shared piece, so only drawings are let in. */
function picture(svg: string): Element {
	const { documentElement: drawn } = new DOMParser().parseFromString(svg, 'image/svg+xml');
	for (const e of drawn.querySelectorAll('script, foreignObject, a, image, desc')) {
		e.remove();
	}
	for (const e of drawn.querySelectorAll('*')) {
		for (const { name, value } of [...e.attributes]) {
			if (name.startsWith('on') || (name.endsWith('href') && !value.startsWith('#'))) {
				e.removeAttribute(name);
			}
		}
	}
	return document.importNode(drawn, true);
}

function listPieces({ pieces, main, chosen: now }: Piece): void {
	choose.hidden = pieces.length < 2;
	const names = pieces.map((name) => new Option(name, name));
	if (main) {
		names.unshift(new Option('Everything together', ''));
	}
	choose.replaceChildren(...names);
	choose.value = now;
}

choose.addEventListener('change', () => {
	player?.stop();
	stopped();
	chosen = choose.value;
	showTime(0);
	void make();
});

let wide = 0;
new ResizeObserver(() => {
	// Only when the lines would become much longer or shorter.
	if (Math.abs(width() - wide) > 120) {
		wide = width();
		void make();
	}
}).observe(paper);

// The sound

let player: Player | undefined;
const loud = { volume: 0.25, muted: false };

/** What site/script.js changes as if it were a sound on a page. */
const audio = {
	set volume(volume: number) {
		loud.volume = volume;
		useLoudness();
	},
	set muted(muted: boolean) {
		loud.muted = muted;
		useLoudness();
	},
};

function useLoudness(): void {
	if (player) {
		player.volume = loud.volume * Number(!loud.muted);
	}
}
loudness(bar, audio);

function showTime(now: number): void {
	where.value = String(now);
	const words = `${clock(now)} of ${clock(Number(where.max))}`;
	where.setAttribute('aria-valuetext', words);
	time.textContent = words;
}

const label = (words: string) => {
	const name = play.querySelector('span');
	if (name) {
		name.textContent = words;
	}
};

async function begin(from: number): Promise<void> {
	// The newest text is heard, also if someone is very quick.
	if (made.version !== text.version) {
		clearTimeout(typed);
		await make();
	}
	const { piece } = made;
	if (!piece || made.version !== text.version) {
		problems.querySelector('button')?.click();
		return;
	}
	if (!player) {
		player = new Player();
		player.onEnd = () => {
			stopped();
			showTime(0);
		};
		useLoudness();
	}
	await player.play(piece, from);
	label('Pause');
	bar.classList.add('playing');
	requestAnimationFrame(follow);
}

function stopped(): void {
	label('Play');
	bar.classList.remove('playing');
	lightUp([], false);
}

async function toggle(): Promise<void> {
	if (player?.playing) {
		const { now } = player;
		player.stop();
		stopped();
		showTime(now);
	} else if (!play.disabled) {
		await begin(Number(where.value));
	}
}

let lit: Sounding[] = [];
let litPaper: Element[] = [];

function lightUp(now: Sounding[], move: boolean): void {
	if (now.length === lit.length && now.every((n, i) => n === lit[i])) {
		return;
	}
	lit = now;
	for (const e of litPaper) {
		e.classList.remove('sounds');
	}
	litPaper = now.flatMap((n) => n.paper ?? []).flatMap((id) => marked.get(id) ?? []);
	for (const e of litPaper) {
		e.classList.add('sounds');
	}
	text.light(now, move);
	const [first] = litPaper;
	if (move && first) {
		const box = paper.getBoundingClientRect();
		const at = first.getBoundingClientRect();
		if (at.top < box.top || at.bottom > box.bottom) {
			paper.scrollBy({ top: at.top - box.top - box.height / 3, behavior: 'smooth' });
		}
	}
}

function follow(): void {
	if (!player?.playing) {
		return;
	}
	const { now } = player;
	if (document.activeElement !== where || !where.matches(':active')) {
		showTime(Math.min(now, Number(where.max)));
	}
	// After a change, the places of the old music are not right any more.
	if (made.version === text.version) {
		lightUp(
			sounding.filter((n) => n.at <= now && now < n.until),
			true
		);
	} else {
		lightUp([], false);
	}
	requestAnimationFrame(follow);
}

play.addEventListener('click', () => void toggle());
where.addEventListener('input', () => showTime(Number(where.value)));
where.addEventListener('change', () => {
	if (player?.playing) {
		void begin(Number(where.value));
	}
});
paper.addEventListener('click', ({ clientX: x, clientY: y }) => {
	// A note is thin, so a click close to it is enough.
	let nearest = { far: 12, id: '' };
	for (const e of paper.querySelectorAll('g.note')) {
		const { left, right, top, bottom } = e.getBoundingClientRect();
		const far = Math.hypot(Math.max(left - x, x - right, 0), Math.max(top - y, y - bottom, 0));
		if (far < nearest.far) {
			nearest = { far, id: e.id };
		}
	}
	const { id } = nearest;
	const note = sounding.find((n) => id && n.paper?.includes(id));
	if (note) {
		text.go(note.from);
		void begin(note.at);
	}
});

// Share and download

function download(name: string, content: BlobPart, type: string): void {
	const link = document.createElement('a');
	link.href = URL.createObjectURL(new Blob([content], { type }));
	link.download = name;
	link.click();
	setTimeout(() => URL.revokeObjectURL(link.href), 10_000);
}

const stem = () => (kept.open.split('/').at(-1) ?? 'song').replace(/\.muse$/, '');

async function exportAs(kind: 'midi' | 'musicxml', ending: string, type: string): Promise<void> {
	try {
		const bytes = await musica.file(kind, kept.files, kept.open, chosen);
		download(`${stem()}.${ending}`, bytes, type);
	} catch (error) {
		say(`The file was not made: ${(error as Error).message}.`);
	}
}

const actions: Record<string, () => void> = {
	tidy: () => void text.tidy(),
	'save-text': () => download(`${stem()}.muse`, text.text, 'text/plain'),
	'save-midi': () => void exportAs('midi', 'mid', 'audio/midi'),
	'save-musicxml': () =>
		void exportAs('musicxml', 'musicxml', 'application/vnd.recordare.musicxml+xml'),
	print: () => window.print(),
	share: () => void share(),
};
for (const [id, action] of Object.entries(actions)) {
	byId(id).addEventListener('click', () => {
		byId<HTMLDetailsElement>('download').open = false;
		action();
	});
}

async function share(): Promise<void> {
	const link = new URL(location.href);
	link.hash = `piece=${await pack(text.text)}`;
	if (link.href.length > 30_000) {
		say('This piece is too long for a link. Download the text and send the file.');
		return;
	}
	try {
		await navigator.clipboard.writeText(link.href);
		say('The link is copied. The whole piece is in it, so anyone with the link can open it.');
	} catch {
		prompt('Copy this link. The whole piece is in it:', link.href);
	}
}

/** Opens what the address asks for: an example, or a piece that someone shared. */
async function fromAddress(): Promise<void> {
	const wish = new URLSearchParams(location.hash.slice(1));
	const example = examples.find(({ id }) => id === wish.get('example'));
	const shared = wish.get('piece');
	const plain = wish.get('text');
	if (!example && !shared && plain === null) {
		return;
	}
	// Loading the page again must not bring it again.
	history.replaceState(null, '', location.pathname + location.search);
	if (example) {
		bring(example.files);
	} else if (shared) {
		try {
			bring({ 'shared.muse': await unpack(shared) });
		} catch {
			say('This link is not complete. Ask for it again.');
		}
	} else if (plain !== null && plain.length <= largest) {
		bring({ 'try.muse': plain });
	}
}

// The beginning

const broken = (problem: string) => {
	play.disabled = true;
	byId('loading').hidden = true;
	say(`${problem} Load the page again, or try another browser.`);
};
musica.onBroken = broken;
verovio.onBroken = broken;
musica.onLoading = (part) => {
	byId<HTMLProgressElement>('progress').value = part;
};
musica.onReady = () => {
	ready = true;
	byId('loading').hidden = true;
	byId('fine').hidden = (mistakes.get(kept.open) ?? []).length > 0;
	void make();
};

for (const [name, content] of Object.entries(kept.files)) {
	musica.open(name, content);
}
musica.files(kept.files);
byId('editor').hidden = false;
byId('missing').hidden = true;
show(kept.open);
void fromAddress();
addEventListener('hashchange', () => void fromAddress());

// Runs inside the page Musica: Downloads.

import type { DownloadsState, FromDownloads, Job, Tab, ToDownloads } from '../pages/messages.ts';
import type { Credits, Model, Package, Recorded } from '../protocol.ts';
import { button, link, make, redraw } from './make.ts';

const vscode = acquireVsCodeApi<{ tab: Tab }>();
const send = (message: FromDownloads) => vscode.postMessage(message);
const element = (id: string) => document.getElementById(id) as HTMLElement;
const search = element('search') as HTMLInputElement;
const list = element('list');
const tabs = [...document.querySelectorAll<HTMLButtonElement>('[data-tab]')];

let tab: Tab = vscode.getState()?.tab ?? 'instruments';
let state: DownloadsState | undefined;
/** What the user wrote into the field for a package. */
let address = '';

const words = () => search.value.toLowerCase().split(/\s+/).filter(Boolean);
const fits = (...texts: string[]) => {
	const text = texts.join(' ').toLowerCase();
	return words().every((w) => text.includes(w));
};

/** One thing of the list: what it is on the left, what one can do on the right. */
function row(title: string, mark: HTMLElement | undefined, about: Node[], actions: Node[]) {
	const name = make('h3', '', title);
	if (mark) {
		name.append(mark);
	}
	return make('li', '', make('div', 'what', name, ...about), make('div', 'actions', ...actions));
}

const quiet = (...children: (Node | string)[]) => make('p', 'quiet', ...children);
const badge = (text: string, kind = '') => make('span', `badge ${kind}`.trim(), text);
const spaced = (nodes: Node[]) => nodes.flatMap((n) => [n, document.createTextNode(' ')]);

function nothing(text: string): HTMLElement {
	return make('p', 'nothing', text);
}

// ---- Instruments ----

function instruments({ sounds, needs, piece }: DownloadsState): Node[] {
	if (!sounds) {
		return [nothing('Musica is not running.')];
	}
	const tools: Node[] = [];
	if (needs && piece) {
		tools.push(
			button(
				'needed',
				`Download What ${piece} Needs (${needs.size})`,
				() => send({ type: 'needed' }),
				{
					main: true,
					title: needs.instruments,
				}
			)
		);
	}
	tools.push(
		button('update', 'Check and Update', () => send({ type: 'update' }), {
			title: 'Repairs damaged recordings, and brings new ones for the instruments that you have',
		})
	);
	if (sounds.unused) {
		tools.push(
			button('clean', `Delete Old Files (${sounds.unused})`, () => send({ type: 'clean' }), {
				title: 'Left by older versions of Musica and by stopped downloads. Nothing needs them.',
			})
		);
	}
	const where = quiet(`${sounds.present} are on this computer.`);
	where.title = sounds.folder;
	const rows = sounds.instruments
		.filter((i) => !i.large && fits(i.name, i.from, i.author, i.licence))
		.map((i) =>
			instrument(
				i,
				sounds.instruments.find((l) => l.large && l.name === i.name)
			)
		);
	const out: Node[] = [make('div', 'tools', ...tools, where)];
	if (rows.length === 0) {
		out.push(nothing('No instrument has these words.'));
	}
	out.push(make('ul', 'rows', ...rows));
	return out;
}

function instrument(one: Recorded, large: Recorded | undefined): HTMLElement {
	const get = (i: Recorded, text: string) =>
		button(
			`get ${i.name} ${i.large}`,
			`${text} (${i.size})`,
			() => send({ type: 'get', name: i.name, large: i.large }),
			{ title: `${text}: ${i.name}` }
		);
	const actions: Node[] = [];
	let mark: HTMLElement | undefined;
	if (one.ready) {
		mark = badge('Ready', 'good');
	} else {
		actions.push(get(one, 'Download'));
	}
	if (large?.ready) {
		mark = badge('Ready, large', 'good');
	} else if (large) {
		const more = get(large, 'Large Version');
		more.title = `${one.name} with many more recordings, for the best sound`;
		actions.push(more);
	}
	if (one.begun || large?.ready) {
		actions.push(
			button(`remove ${one.name}`, 'Delete', () => send({ type: 'remove', name: one.name }), {
				title: `Delete the recordings of ${one.name}`,
			})
		);
	}
	const from = quiet(link(one.from, one.page), ` by ${one.author}. Licence: ${one.licence}`);
	from.title = one.changes ?? '';
	return row(one.name, mark, [from], actions);
}

// ---- Models ----

function models({ models: all }: DownloadsState): Node[] {
	const rows = all.filter((m) => fits(m.name, m.title, m.use, m.author)).map(model);
	const compare = button('compare', 'Compare Two Sounds', () => send({ type: 'compare' }), {
		title: 'Shows what is different between two sound files',
	});
	const why = quiet('A model is only for judging sound files. Writing and playing need none.');
	return [make('div', 'tools', compare, why), make('ul', 'rows', ...rows)];
}

function model(m: Model): HTMLElement {
	const actions: Node[] = [];
	const marks = {
		ready: badge('Ready', 'good'),
		damaged: badge('Damaged', 'bad'),
		begun: badge('Not complete'),
		missing: undefined,
	};
	const verbs = { ready: '', damaged: 'Repair', begun: 'Go On', missing: 'Download' };
	const verb = verbs[m.state];
	if (verb) {
		let size = m.size;
		if (m.state === 'damaged') {
			size = m.whole;
		}
		actions.push(
			button(`model ${m.name}`, `${verb} (${size})`, () => send({ type: 'getModel', name: m.name }))
		);
	}
	if (m.state !== 'missing') {
		actions.push(
			button(`no model ${m.name}`, 'Delete', () => send({ type: 'removeModel', name: m.name }))
		);
	}
	return row(
		m.title,
		marks[m.state],
		[
			make('p', '', m.use),
			quiet(`By ${m.author}. Licence: ${m.licence}. Size: ${m.whole}. `, link('Its page', m.page)),
		],
		actions
	);
}

// ---- Packages ----

function packages(s: DownloadsState): Node[] {
	if (s.noPackages) {
		return [nothing(s.noPackages)];
	}
	const out: Node[] = [];
	if (!s.trusted) {
		out.push(nothing('You do not trust this folder, so Musica gets no packages for it.'));
	}
	const field = make('input');
	field.type = 'text';
	field.id = 'address';
	field.dataset.key = 'address';
	field.placeholder = 'github.com/anna/oud';
	field.value = address;
	field.spellcheck = false;
	field.addEventListener('input', () => {
		address = field.value;
	});
	const label = make('label', '', 'Add a package');
	label.htmlFor = field.id;
	const add = make('button', 'main', 'Add');
	add.dataset.key = 'add';
	const form = make(
		'form',
		'add',
		label,
		make(
			'div',
			'',
			field,
			add,
			button('choose', 'From This Computer…', () => send({ type: 'choose' }))
		),
		quiet(
			'A project on GitHub gives its newest version. For another one, write github.com/anna/oud@v1.2.0. The address of a zip file works too. Musica takes only music, sound and text files, never programs.'
		)
	);
	for (const b of form.querySelectorAll('button')) {
		b.type = 'button';
	}
	add.type = 'submit';
	form.addEventListener('submit', (event) => {
		event.preventDefault();
		const what = address.trim();
		if (what) {
			address = '';
			field.value = '';
			send({ type: 'add', what });
		}
	});
	if (s.trusted) {
		out.push(form);
	}
	const gone = s.packages.filter((p) => p.state === 'missing' || p.asks);
	if (s.trusted && gone.length > 0) {
		out.push(
			make(
				'div',
				'tools',
				button('fetch', `Get Missing Packages (${gone.length})`, () => send({ type: 'fetch' }), {
					main: true,
				})
			)
		);
	}
	out.push(make('h2', '', `Packages of ${s.piece}`));
	const rows = s.packages
		.filter((p) => fits(p.name, p.credits?.about ?? '', ...(p.credits?.authors ?? [])))
		.map((p) => onePackage(p, s.trusted));
	if (rows.length === 0) {
		out.push(quiet('There are none here.'));
	}
	out.push(make('ul', 'rows', ...rows));
	return out;
}

function made(c: Credits): Node[] {
	const out: Node[] = [];
	if (c.about) {
		out.push(make('p', '', c.about));
	}
	const by = quiet(`By ${c.authors.join(', ')}. Licence: ${c.licence}`);
	if (c.page) {
		by.append('. ', link('Its page', c.page));
	}
	out.push(by);
	for (const r of c.recordings) {
		out.push(quiet(`Recordings in ${r.in} by `, link(r.author, r.page), `. Licence: ${r.licence}`));
	}
	return out;
}

function onePackage(p: Package, trusted: boolean): HTMLElement {
	const marks = {
		ready: badge('Ready', 'good'),
		missing: badge('Not here yet'),
		changed: badge('Changed on this computer', 'bad'),
	};
	let mark = marks[p.state];
	if (p.asks) {
		mark = badge(`muse.toml asks for ${p.asks}`);
	}
	const about: Node[] = [];
	if (p.credits) {
		about.push(...made(p.credits));
	}
	about.push(quiet(p.project || p.from || 'From this computer'));
	if (!trusted) {
		return row(`${p.name} ${p.version}`, mark, about, []);
	}
	if (p.use.length > 0) {
		const uses = p.use.map((use) =>
			button(`use ${use}`, `use "${use}"`, () => send({ type: 'use', use }), {
				title: 'Write this line into the piece',
			})
		);
		about.push(make('p', 'uses', 'Write into the piece: ', ...spaced(uses)));
	}
	const actions: Node[] = [];
	if (p.project) {
		actions.push(
			button(`newer ${p.name}`, 'Get Newest Version', () => send({ type: 'newer', name: p.name }))
		);
	}
	actions.push(
		button(`no ${p.name}`, 'Remove', () => send({ type: 'removePackage', name: p.name }))
	);
	return row(`${p.name} ${p.version}`, mark, about, actions);
}

// ---- The page ----

function draw(): void {
	for (const t of tabs) {
		const chosen = t.dataset.tab === tab;
		t.setAttribute('aria-selected', String(chosen));
		t.setAttribute('aria-pressed', String(chosen));
		t.tabIndex = Number(chosen) - 1;
	}
	list.setAttribute('aria-labelledby', `tab-${tab}`);
	element('news').textContent = state?.news ?? '';
	element('news').hidden = !state?.news;
	if (!state) {
		return;
	}
	const draws = { instruments, models, packages };
	redraw(list, ...draws[tab](state));
}

function choose(next: Tab): void {
	tab = next;
	vscode.setState({ tab });
	search.value = '';
	draw();
}

function jobs(all: Job[]): void {
	const rows = all.map((job) => {
		const bar = make('progress');
		bar.max = 100;
		let text = 'waiting';
		if (job.running) {
			text = 'working';
			if (job.percent !== undefined) {
				bar.value = job.percent;
				text = `${job.percent}%`;
			}
		} else {
			bar.value = 0;
		}
		bar.setAttribute('aria-label', job.title);
		return make(
			'li',
			'',
			make('span', 'title', job.title),
			bar,
			make('span', 'quiet', text),
			button(`stop ${job.id}`, 'Stop', () => send({ type: 'stop', id: job.id }), {
				title: 'What is here already stays, and the next download goes on from there',
			})
		);
	});
	redraw(element('jobs'), ...rows);
}

for (const [i, t] of tabs.entries()) {
	t.addEventListener('click', () => choose(t.dataset.tab as Tab));
	t.addEventListener('keydown', ({ key }) => {
		const step = Number(key === 'ArrowRight') - Number(key === 'ArrowLeft');
		const next = tabs[(i + step + tabs.length) % tabs.length];
		if (step !== 0 && next) {
			next.focus();
			choose(next.dataset.tab as Tab);
		}
	});
}
search.addEventListener('input', draw);
window.addEventListener('message', ({ data }: MessageEvent<ToDownloads>) => {
	switch (data.type) {
		case 'state':
			({ state } = data);
			draw();
			break;
		case 'jobs':
			jobs(data.jobs);
			break;
		case 'tab':
			choose(data.tab);
			break;
		default:
	}
});
draw();
send({ type: 'ready' });

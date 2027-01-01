// Runs inside the page Musica: Settings.

import type { FromSettings, SettingsState, ToSettings } from '../pages/messages.ts';
import type {
	PieceSettings,
	PlayerSettings,
	ProjectSettings,
	Settings,
	SettingWish,
} from '../protocol.ts';
import { button, make, redraw } from './make.ts';

const vscode = acquireVsCodeApi<unknown>();
const send = (message: FromSettings) => vscode.postMessage(message);
const element = (id: string) => document.getElementById(id) as HTMLElement;
const form = element('form');

const meters = ['4/4', '3/4', '2/4', '2/2', '6/8', '9/8', '12/8', '5/4', '7/8'];
const notes = ['C', 'G', 'D', 'A', 'E', 'B', 'F#', 'F', 'Bb', 'Eb', 'Ab', 'Db', 'Gb'];
const minors = ['A', 'E', 'B', 'F#', 'C#', 'G#', 'D#', 'D', 'G', 'C', 'F', 'Bb', 'Eb'];
const keys = [...notes.map((n) => `${n} major`), ...minors.map((n) => `${n} minor`)];
const licences = ['CC-BY-4.0', 'CC-BY-SA-4.0', 'CC-BY-NC-4.0', 'CC0-1.0', 'All rights reserved'];

const aboutRules: Record<string, string> = {
	playability: 'Can people play it?',
	arrangement: 'Do the instruments sound clear together?',
	theory: 'The rules of classical harmony',
};

type Value = SettingWish['value'];

/** A name for what stands beside it. */
function field(name: string, input: HTMLElement, hint = ''): HTMLLabelElement {
	const made = make('label', 'field', make('span', '', name), input);
	if (hint) {
		made.append(make('span', 'quiet', hint));
	}
	return made;
}

interface Input {
	value: string;
	/** What counts if the field is empty. */
	usual?: string;
	/** The id of a list to choose from. */
	list?: string;
	name?: string;
	number?: { min: number; max: number; whole?: boolean };
}

/** A field to write in. It tells its text when the user leaves it or presses Enter. */
function entry(key: string, { value, usual, list, name, number }: Input, tell: (v: Value) => void) {
	const made = make('input');
	made.type = 'text';
	if (number) {
		made.type = 'number';
		made.min = String(number.min);
		made.max = String(number.max);
		made.step = 'any';
		if (number.whole) {
			made.step = '1';
		}
	}
	made.value = value;
	made.dataset.key = key;
	made.dataset.drawn = value;
	made.placeholder = usual ?? '';
	made.spellcheck = false;
	if (list) {
		made.setAttribute('list', list);
	}
	if (name) {
		made.setAttribute('aria-label', name);
	}
	made.addEventListener('change', () => {
		if (!made.reportValidity()) {
			return;
		}
		if (!number) {
			tell(made.value.trim());
		} else if (made.value === '') {
			tell(null);
		} else {
			tell(Number(made.value));
		}
	});
	return made;
}

function select(
	key: string,
	value: string,
	options: [value: string, text: string][],
	tell: (v: string) => void
): HTMLSelectElement {
	const made = make('select');
	made.dataset.key = key;
	for (const [option, text] of options) {
		made.append(new Option(text, option, false, option === value));
	}
	made.addEventListener('change', () => tell(made.value));
	return made;
}

function choices(id: string, from: string[]): HTMLDataListElement {
	const made = make('datalist', '', ...from.map((x) => new Option(x, x)));
	made.id = id;
	return made;
}

const title = (text: string, ...more: Node[]) =>
	make('div', 'tools', make('h2', '', text), ...more);

// ---- The piece ----

function composition(x: PieceSettings, several: boolean): Node[] {
	const tell = (name: string) => (value: Value) =>
		send({ type: 'set', wish: { of: 'piece', name: x.name, field: name, value } });
	const key = (name: string) => `piece ${x.name} ${name}`;
	const fields = [
		field('Tempo', entry(key('tempo'), { value: x.tempo, usual: '120' }, tell('tempo'))),
		field(
			'Meter',
			entry(key('meter'), { value: x.meter, usual: '4/4', list: 'meters' }, tell('meter'))
		),
		field('Key', entry(key('key'), { value: x.key, usual: 'none', list: 'keys' }, tell('key'))),
	];
	if (x.instrument) {
		const made = entry(
			key('instrument'),
			{ value: x.instrument, list: 'instruments' },
			tell('instrument')
		);
		fields.push(field('Instrument', made));
	}
	const out: Node[] = [make('div', 'fields', ...fields)];
	if (several) {
		out.unshift(make('h3', '', x.name));
	}
	return out;
}

/** Where a player sits, in words. */
function side(pan: number): string {
	if (pan === 0) {
		return 'center';
	}
	if (pan < 0) {
		return `left ${-pan}%`;
	}
	return `right ${pan}%`;
}

function player(x: PlayerSettings): HTMLLIElement {
	const tell = (name: string) => (value: Value) =>
		send({
			type: 'set',
			wish: { of: 'player', group: x.of, name: x.name, field: name, value },
		});
	const key = (name: string) => `player ${x.of} ${x.name} ${name}`;
	const pan = make('input');
	pan.type = 'range';
	pan.min = '-100';
	pan.max = '100';
	pan.value = String(x.pan ?? 0);
	pan.dataset.key = key('pan');
	pan.dataset.drawn = pan.value;
	const where = make('span', 'quiet', side(x.pan ?? 0));
	pan.addEventListener('input', () => {
		where.textContent = side(Number(pan.value));
	});
	// The middle is usual, so nothing has to be written for it.
	pan.addEventListener('change', () => tell('pan')(Number(pan.value) || null));
	let volume = '';
	if (x.volume !== null) {
		volume = String(x.volume);
	}
	const heading = make('h3', '', x.name);
	if (x.of) {
		heading.append(make('span', 'badge', x.of));
	}
	return make(
		'li',
		'',
		heading,
		make(
			'div',
			'fields',
			field(
				'Instrument',
				entry(key('instrument'), { value: x.instrument, list: 'instruments' }, tell('instrument'))
			),
			field(
				'Name on the paper',
				entry(key('label'), { value: x.label, usual: x.instrument }, tell('label'))
			),
			field(
				'Volume in %',
				entry(
					key('volume'),
					{ value: volume, usual: x.volumeOf || '100', number: { min: 0, max: 100 } },
					tell('volume')
				)
			),
			make('label', 'field', make('span', '', 'Place: ', where), pan)
		)
	);
}

function newPlayer(): HTMLElement {
	const name = entry(
		'new player',
		{ value: '', usual: 'Such as Violin', list: 'instruments', name: 'Instrument of a new player' },
		() => undefined
	);
	const add = () => {
		const value = name.value.trim();
		if (value) {
			name.value = '';
			send({ type: 'set', wish: { of: 'newPlayer', value } });
		}
	};
	name.addEventListener('keydown', ({ key }) => {
		if (key === 'Enter') {
			add();
		}
	});
	return make('div', 'tools', name, button('add player', 'Add a Player', add));
}

function piece(name: string, { pieces, players, mainTempo }: Settings): Node[] {
	const out: Node[] = [
		title(
			name,
			button('code', 'Show the Text', () => send({ type: 'code' }))
		),
		...pieces.flatMap((x) => composition(x, pieces.length > 1)),
	];
	if (pieces.length === 0) {
		out.push(make('p', 'quiet', 'There is no composition in this file.'));
	}
	if (mainTempo) {
		const text = 'main has a tempo of its own. It counts when you play everything.';
		out.push(make('p', 'quiet', text));
	}
	out.push(make('h2', '', 'Players'));
	if (players.length === 0) {
		out.push(make('p', 'quiet', 'Nobody has a name yet. Add a player to write for several.'));
	} else {
		out.push(make('ul', 'rows', ...players.map(player)));
	}
	out.push(newPlayer());
	return out;
}

// ---- The project ----

const toProject = (name: string) => (value: Value) =>
	send({ type: 'set', wish: { of: 'project', field: name, value } });

function aboutProject(x: ProjectSettings): HTMLElement {
	const text = (key: string, value: string, more: { usual?: string; list?: string } = {}) =>
		entry(key, { value, ...more }, toProject(key));
	const authors = entry(
		'project.authors',
		{ value: x.authors.join(', '), usual: 'Your name' },
		(value) => toProject('project.authors')(String(value).split(','))
	);
	return make(
		'div',
		'fields',
		field('Name', text('project.name', x.name)),
		field('Version', text('project.version', x.version, { usual: '1.0.0' })),
		field('Authors', authors, 'With commas between them'),
		field('Licence', text('project.license', x.license, { usual: 'none', list: 'licences' }))
	);
}

function limits(x: ProjectSettings, { profiles, usualProfile }: Settings['choices']): HTMLElement {
	const now = profiles.find((p) => p.name === (x.profile || usualProfile));
	const limit = (key: 'piano' | 'frets' | 'breath', max: number) => {
		const full = `lint.limits.${key}`;
		const number = { min: 1, max, whole: key !== 'breath' };
		return entry(
			full,
			{ value: String(x[key] || ''), usual: String(now?.[key] ?? ''), number },
			toProject(full)
		);
	};
	const levels = profiles.map(({ name }): [string, string] => [name, name]);
	return make(
		'div',
		'fields',
		field(
			'The player is',
			select(
				'lint.profile',
				x.profile,
				[['', `as usual (${usualProfile})`], ...levels],
				toProject('lint.profile')
			)
		),
		field(
			'One hand on the piano',
			limit('piano', 24),
			'Half steps between thumb and little finger'
		),
		field('Left hand on the guitar', limit('frets', 12), 'Frets'),
		field('One breath', limit('breath', 120), 'Seconds')
	);
}

function rules(x: ProjectSettings, all: string[]): HTMLElement {
	let on = x.rules;
	if (on.length === 0) {
		on = ['playability'];
	}
	return make(
		'div',
		'checks',
		...all.map((name) => {
			const box = make('input');
			box.type = 'checkbox';
			box.checked = on.includes(name);
			box.disabled = box.checked && on.length === 1; // one of them always counts
			box.dataset.key = `rule ${name}`;
			box.addEventListener('change', () => {
				const next = all.filter(
					(r) => (r === name && box.checked) || (r !== name && on.includes(r))
				);
				toProject('lint.rules')(next);
			});
			return make('label', '', box, `${name}: `, make('span', 'quiet', aboutRules[name] ?? ''));
		})
	);
}

function changedWarnings({ severity }: ProjectSettings): Node[] {
	if (severity.length === 0) {
		const text = 'All are as usual. To turn one off, use the quick fix on it in the text.';
		return [make('p', 'quiet', text)];
	}
	const levels: [string, string][] = [
		['off', 'off'],
		['warning', 'warning'],
		['error', 'error'],
		['', 'as usual'],
	];
	const row = (x: (typeof severity)[number]) => {
		const key = `lint.severity.${x.code}`;
		const level = select(key, x.level, levels, toProject(key));
		level.setAttribute('aria-label', x.code);
		return make('li', '', make('div', 'what', `${x.code}: ${x.title}`), level);
	};
	return [make('ul', 'rows', ...severity.map(row))];
}

function project({ piece: name = '', file = 'muse.toml', settings }: SettingsState): Node[] {
	const x = settings?.project;
	if (!(settings && x)) {
		const text = 'Save the piece first. The settings of a project are in a file beside it.';
		return [title('The project'), make('p', 'quiet', text)];
	}
	const open = button('open', 'Open muse.toml', () => send({ type: 'open' }));
	if (x.problem) {
		const text = 'Please correct it there. Then you can change the settings here again.';
		return [title('The project', open), make('p', 'bad', x.problem), make('p', 'quiet', text)];
	}
	const out: Node[] = [];
	if (x.exists) {
		out.push(title('The project', open), make('p', 'quiet', `For all pieces beside ${file}`));
	} else {
		const first = name.replace(/\.muse$/, '');
		const begin = button('begin', 'Make muse.toml', () => toProject('project.name')(first), {
			main: true,
		});
		const text = 'These settings are in a file called muse.toml. The first change makes it.';
		out.push(title('The project', begin), make('p', 'quiet', text));
	}
	const { styles, rules: all } = settings.choices;
	const names = styles.map(({ name: s }): [string, string] => [s, s]);
	out.push(
		aboutProject(x),
		make('h2', '', 'Who should be able to play it'),
		limits(x, settings.choices),
		make('h2', '', 'What Musica looks at'),
		rules(x, all),
		make('h2', '', 'Style for the deep check'),
		make(
			'div',
			'fields',
			field(
				'Style',
				select(
					'deep.style',
					x.style,
					[['', 'as usual (general)'], ...names],
					toProject('deep.style')
				),
				styles.find((s) => s.name === (x.style || 'general'))?.about
			)
		),
		make('h2', '', 'Changed warnings'),
		...changedWarnings(x)
	);
	return out;
}

function draw(state: SettingsState): void {
	const news = element('news');
	news.textContent = state.news ?? '';
	news.hidden = !state.news;
	// What someone is writing now must not get lost when an answer arrives.
	const active = document.activeElement;
	let writing: HTMLInputElement | undefined;
	if (
		active instanceof HTMLInputElement &&
		form.contains(active) &&
		active.type !== 'checkbox' &&
		active.value !== (active.dataset.drawn ?? '')
	) {
		writing = active;
	}
	const { settings, piece: name } = state;
	if (!(settings && name)) {
		redraw(form, make('p', 'nothing', 'Open a .muse file to see its settings here.'));
		return;
	}
	redraw(
		form,
		choices('meters', meters),
		choices('keys', keys),
		choices('licences', licences),
		choices('instruments', settings.choices.instruments),
		...piece(name, settings),
		...project(state)
	);
	const now = document.activeElement;
	if (writing && now instanceof HTMLInputElement && now.dataset.key === writing.dataset.key) {
		now.value = writing.value;
	}
}

window.addEventListener('message', ({ data }: MessageEvent<ToSettings>) => draw(data.state));
send({ type: 'ready' });

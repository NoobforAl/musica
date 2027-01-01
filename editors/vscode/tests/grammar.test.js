// Colours are tested with the same two libraries that VS Code uses.
const { test } = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const oniguruma = require('vscode-oniguruma');
const { Registry, parseRawGrammar, INITIAL } = require('vscode-textmate');

const root = path.join(__dirname, '..', '..', '..');
const read = (...parts) => fs.readFileSync(path.join(...parts), 'utf8');
const grammarFile = path.join(__dirname, '..', 'syntaxes', 'musica.tmLanguage.json');
const grammarText = read(grammarFile);

const ready = (async () => {
	const wasm = fs.readFileSync(require.resolve('vscode-oniguruma/release/onig.wasm'));
	await oniguruma.loadWASM(wasm);
	const registry = new Registry({
		onigLib: Promise.resolve({
			createOnigScanner: (patterns) => new oniguruma.OnigScanner(patterns),
			createOnigString: (line) => new oniguruma.OnigString(line),
		}),
		loadGrammar: async () => parseRawGrammar(grammarText, grammarFile),
	});
	return registry.loadGrammar('source.muse');
})();

/** Returns [text, colour] for each piece of the text; the colour is "" for plain text. */
async function colours(source) {
	const grammar = await ready;
	const out = [];
	let state = INITIAL;
	for (const line of source.split(/\r?\n/)) {
		const result = grammar.tokenizeLine(line, state);
		state = result.ruleStack;
		for (const t of result.tokens) {
			const piece = line.slice(t.startIndex, t.endIndex);
			let scope = '';
			if (t.scopes.length > 1) {
				scope = t.scopes.at(-1).replace(/\.muse$/, '');
			}
			if (piece.trim()) {
				out.push([piece.trim(), scope]);
			}
		}
	}
	return out;
}

async function colourOf(word, before = '') {
	const found = (await colours(before + word)).filter(([piece]) => piece === word);
	return found.at(-1)?.[1] ?? '';
}

const control = 'keyword.control';
const setting = 'keyword.other';
const note = 'constant.other';
const length = 'support.type.length';
const choice = 'support.constant.property-value';
const loud = 'constant.character.escape.loudness';
const mark = 'support.function.mark';
const distance = 'constant.numeric.distance';
const number = 'constant.numeric';
const player = 'variable.other';
const text = 'string.quoted.double';
const comment = 'comment.line.double-slash';
const plain = '';

// Each entry is a text and the colours of some of its pieces, in order.
const cases = {
	mixing: [
		'use Cello as vc { bass down 20%  even 30%  room church 50% }\nroom hall\nat measure 1 to 4 vc. volume 30% to 90%\nvc. pan left 20%\nfade out 5\nbass',
		[
			['bass', setting],
			['down', choice],
			['even', setting],
			['room', setting],
			['church', choice],
			['room', setting],
			['hall', choice],
			['vc', player],
			['volume', setting],
			['pan', setting],
			['left', choice],
			['fade', setting],
			['out', choice],
			['bass', plain],
		],
	],
	'the pedal': [
		'pf. p pedal C3 half  pedal up  D3 half',
		[
			['pf', player],
			['p', loud],
			['pedal', loud],
			['C3', note],
			['half', length],
			['pedal up', loud],
			['D3', note],
			['half', length],
		],
	],
	'a line of notes': [
		'vi.D5 quarter.  F#5 q staccato // end',
		[
			['vi', player],
			['D5', note],
			['quarter.', length],
			['F#5', note],
			['q', length],
			['staccato', mark],
			['// end', comment],
		],
	],
	'each group has its own colour': [
		'mf D5 q staccato rest\nkey D minor',
		[
			['mf', loud],
			['D5', note],
			['q', length],
			['staccato', mark],
			['rest', note],
			['key', setting],
			['minor', choice],
		],
	],
	'Do Re Mi': [
		'Mi4 Sol#4 Sib3',
		[
			['Mi4', note],
			['Sol#4', note],
			['Sib3', note],
		],
	],
	'a player named like a length': [
		'q.D5 q. D5',
		[
			['q', player],
			['D5', note],
			['q.', length],
			['D5', note],
		],
	],
	'a double dot': [
		'D5 half.. E5',
		[
			['half..', length],
			['E5', note],
		],
	],
	'comment signs inside a text': [
		'address "https://a.b" f',
		[
			['address', setting],
			['"https://a.b"', text],
			['f', loud],
		],
	],
	'a text that is not closed': [
		'by "Mozart\nmeter 4/4',
		[
			['"Mozart', text],
			['meter', setting],
			['4', number],
		],
	],
	'words inside names': [
		'measures repeater tempo2 F4x Übung',
		[
			['measures', plain],
			['repeater', plain],
			['tempo2', plain],
			['F4x', plain],
			['Übung', plain],
		],
	],
	'accented player name': [
		'flöte.D5',
		[
			['flöte', player],
			['D5', note],
		],
	],
	'guitar chord': [
		'guitar.pluck Em7 6 5',
		[
			['pluck', setting],
			['Em7', note],
			['6', number],
		],
	],
	'a voice': [
		'use human(woman, high) as so',
		[
			['human', setting],
			['woman', choice],
			['high', choice],
			['as', setting],
			['so', plain],
		],
	],
	'an accepted warning': [
		'allow P201 "two players"',
		[
			['allow', setting],
			['P201', number],
			['"two players"', text],
		],
	],
	'a pattern with distances': [
		'root + perfectFifth eighth\nroot + m3',
		[
			['root', plain],
			['+', 'keyword.operator'],
			['perfectFifth', distance],
			['eighth', length],
			['m3', distance],
		],
	],
	'option words are names outside play': [
		'start.D5\nstrings sound range\nuse Violin as after',
		[
			['start', player],
			['strings', plain],
			['sound', plain],
			['range', plain],
			['after', plain],
		],
	],
	'play options end with the block': [
		'play Melody on Piano {\n start measure 3\n for 30 seconds cut\n fade in 3 seconds\n pan left 40%\n own tempo\n}\nstart left',
		[
			['play', control],
			['on', setting],
			['start', setting],
			['measure', control],
			['seconds', length],
			['cut', setting],
			['in', choice],
			['left', choice],
			['40%', number],
			['own', setting],
			['start', plain],
			['left', plain],
		],
	],
	'play without a block': [
		'main { play Hymn }\nstart',
		[
			['play', control],
			['Hymn', plain],
			['start', plain],
		],
	],
	'instrument with layers': [
		'instrument Big like Guitar {\n layer Cello { volume 90%  octave -1 }\n kind fretted\n written up octave\n strings E2 A2\n}\nstrings',
		[
			['instrument', control],
			['like', setting],
			['layer', control],
			['volume', setting],
			['octave', setting],
			['1', number],
			['kind', setting],
			['fretted', choice],
			['octave', distance],
			['strings', setting],
			['E2', note],
			['strings', plain],
		],
	],
	plugin: [
		'instrument Lead {\n plugin "Surge XT" { "Cutoff" 40% }\n range C2 to C7\n}\nuse Lead {\n effects { plugin "My Reverb" as wet { "Mix" 30% }  lowpass 300 Hz }\n}\nplugin',
		[
			['plugin', setting],
			['range', setting],
			['plugin', setting],
			['as', setting],
			['lowpass', setting],
			['plugin', plain],
		],
	],
	'instrument as a setting': [
		'composition A1x {\n instrument Piano\n range\n}',
		[
			['instrument', control],
			['Piano', plain],
			['range', plain],
		],
	],
	ensemble: [
		'ensemble Trio {\n Violin as vi { bass up 20% }\n}\nbass',
		[
			['ensemble', control],
			['Trio', 'entity.name.function'],
			['as', setting],
			['bass', setting],
			['up', choice],
			['bass', plain],
		],
	],
};

for (const [name, [source, expected]] of Object.entries(cases)) {
	test(`colours: ${name}`, async () => {
		const found = await colours(source);
		let from = 0;
		for (const [piece, colour] of expected) {
			const at = found.findIndex(
				([t, c], i) =>
					(i >= from && t.split(/\s+/).includes(piece) && c === colour) ||
					(i >= from && t === piece && c === colour)
			);
			assert.notEqual(
				at,
				-1,
				`${piece} should be "${colour}" in ${JSON.stringify(found.slice(from))}`
			);
			// Plain words side by side are one piece, so stay on it.
			from = at;
			if (found[at][0] === piece) {
				from = at + 1;
			}
		}
	});
}

// ---- The same words as the compiler ----

const wordsGo = read(root, 'internal', 'syntax', 'words.go');
const compilerWords = Object.fromEntries(
	[...wordsGo.matchAll(/(?<name>\w+)Words\s*=\s*set\("(?<list>[^"]*)"\)/g)].map(({ groups }) => [
		groups.name,
		groups.list.split(' '),
	])
);
const distances = [
	...read(root, 'internal', 'theory', 'pitch.go').matchAll(/"(?<distance>\w+)":\s*"[mMP]\d"/g),
].map((m) => m.groups.distance);

const drumsGo = read(root, 'internal', 'instrument', 'instrument.go').match(
	/drumKeys = [^}]*\}/
)[0];
const drums = [...drumsGo.matchAll(/"(?<drum>\w+)":/g)].map((m) => m.groups.drum);

// Words the compiler accepts only in one place, so words.go does not list them.
const placeWords =
	'left right center in out cut seconds ms measures like based woman man high middle low ' +
	'from fretted keyboard bowed wind drums singer none small hall church natural swing kHz second cent';

test('every compiler word has a colour, and only in its place', async () => {
	const { kind, option, make, setup, synth, synthValue, effect, effectValue, ...anywhere } =
		compilerWords;
	assert.ok(
		option && make && distances.length === 11,
		'words.go or pitch.go has a new layout; update this test'
	);
	for (const word of [...Object.values(anywhere).flat(), ...distances]) {
		assert.notEqual(await colourOf(word), plain, `${word} has no colour`);
	}
	for (const word of kind) {
		const found = await colours(`${word} idea = C4`);
		assert.deepEqual(found.slice(0, 2), [
			[word, control],
			['idea', 'variable.other.constant'],
		]);
	}
	const taken = new Set([...Object.values(anywhere).flat(), ...distances]);
	for (const [words, block] of [
		[option, 'play X {\n'],
		[make, 'instrument X {\n'],
		[setup, 'use X {\n'],
		[synth, 'instrument X {\nsynth {\n'],
		[synthValue, 'instrument X {\nsynth {\n'],
		[effect, 'use X {\neffects {\n'],
		[effectValue, 'play X {\neffects {\n'],
		[effect, 'main {\neffects {\n'],
		[effect, 'at measure 5 to 8 pad. '],
		[effectValue, 'at measure 5 pad. sweep '],
	]) {
		for (const word of words) {
			assert.notEqual(await colourOf(word, block), plain, `${word} has no colour in ${block}`);
			// A triangle is a wave, and also a drum.
			if (!taken.has(word) && !drums.includes(word)) {
				assert.equal(
					await colourOf(word),
					plain,
					`${word} can be a name, so it needs no colour here`
				);
			}
		}
	}
});

test('every drum has the colour of a note', async () => {
	assert.ok(drums.length > 30, 'instrument.go has a new layout; update this test');
	for (const drum of drums) {
		assert.equal(await colourOf(drum), await colourOf('rest'), drum);
	}
});

test('the grammar has no words that the compiler does not know', () => {
	const known = new Set([
		...Object.values(compilerWords).flat(),
		...distances,
		...drums.map((d) => d.replace(/\d/, '')),
		...placeWords.split(' '),
	]);
	// Notes, chord names and short distances are forms, not words.
	for (const form of 'Do Re Mi Fa Sol La Si bb aug dim maj sus whqest PTA'.split(' ')) {
		known.add(form);
	}
	const unknown = new Set();
	JSON.parse(grammarText, (key, value) => {
		if (key === 'match' || key === 'begin' || key === 'end') {
			for (const word of value.replace(/\\p\{\w+\}|\\./g, ' ').match(/[A-Za-z]{2,}/g) ?? []) {
				if (!known.has(word)) {
					unknown.add(word);
				}
			}
		}
		return value;
	});
	assert.deepEqual([...unknown], []);
});

// ---- The examples ----

// The names that a file gives to its own values.
function valuesOf(source) {
	const kinds = /^(?:note|notes|chord|rhythm|number)\s+(?<name>\w+)/gm;
	return [...source.matchAll(kinds)].map((m) => m.groups.name);
}

const examples = fs
	.readdirSync(path.join(root, 'examples'), { recursive: true })
	.filter((f) => f.endsWith('.muse'));

const allValues = examples.flatMap((file) => valuesOf(read(root, 'examples', file)));

for (const file of examples) {
	test(`example ${file.replaceAll('\\', '/')}: only names are left without a colour`, async () => {
		const source = read(root, 'examples', file);
		const names = new Set(allValues);
		for (const m of source.matchAll(/\bas\s+(?<name>\w+)/g)) {
			names.add(m.groups.name);
		}
		for (const m of source.matchAll(/\bpattern\s+\w+\((?<names>[^)]*)\)/g)) {
			for (const n of m.groups.names.split(/,\s*/)) {
				names.add(n);
			}
		}
		const left = (await colours(source))
			.filter(([, colour]) => colour === plain)
			.flatMap(([piece]) => piece.split(/\s+/))
			.filter((word) => !names.has(word) && !/^\p{Lu}\p{L}+$/u.test(word));
		assert.deepEqual(left, []);
	});
}

// These steps run inside VS Code, one after the other, in one window.
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vscode = require('vscode');

const examples = process.env.MUSICA_TEST_EXAMPLES;

let panel = () => [];

async function until(what, check) {
	for (let i = 0; i < 100; i++) {
		const found = await check();
		if (found) {
			return found;
		}
		await new Promise((resolve) => setTimeout(resolve, 100));
	}
	const short = (_, value) => {
		if (typeof value === 'string' && value.length > 300) {
			return `${value.slice(0, 300)}...`;
		}
		return value;
	};
	const shows = JSON.stringify(panel(), short).slice(0, 1500);
	throw new Error(`Waited too long for: ${what}. The panel shows: ${shows}`);
}

async function open(name) {
	const document = await vscode.workspace.openTextDocument(path.join(examples, name));
	return vscode.window.showTextDocument(document, vscode.ViewColumn.One);
}

const replace = (editor, text) =>
	editor.edit((e) => e.replace(new vscode.Range(0, 0, editor.document.lineCount, 0), text));

exports.run = async () => {
	fs.writeFileSync(
		path.join(examples, 'faster.muse'),
		'use Violin as vi\nuse Cello as vc\ncomposition Faster {\n    measure 1 {\n        vi. D5 whole\n        vc. C3 whole\n    }\n}\n'
	);
	const extension = vscode.extensions.getExtension('musicalang.musica-language');
	let musica;
	const shown = (type) => musica.panel.shown.find((m) => m.type === type);
	const mistakes = (editor) => vscode.languages.getDiagnostics(editor.document.uri);

	const steps = {
		'a .muse file is recognised and starts the extension': async () => {
			const editor = await open('02-nocturne.muse');
			assert.equal(editor.document.languageId, 'musica');
			musica = await extension.activate();
			panel = () => musica.panel.shown;
			const commands = await vscode.commands.getCommands(true);
			for (const { command } of extension.packageJSON.contributes.commands) {
				assert.ok(commands.includes(command), command);
			}
		},
		'the real musica: the result is sheet music': async () => {
			assert.equal(musica.server.running, true);
			await vscode.commands.executeCommand('musica.showResult');
			const { pages } = await until('the sheet music', () => shown('score'));
			assert.equal(shown('score').hand, true); // at first, a page written by hand
			assert.match(pages[0], /id="m\d+-\d+-1-\d+" class="note"/);
			assert.equal(shown('problem'), undefined);
			assert.equal(shown('picture'), undefined);
		},
		'a printed note leads to its text': async () => {
			const editor = vscode.window.visibleTextEditors[0];
			const text = editor.document.getText();
			const [, from, to] = /id="m(?<from>\d+)-(?<to>\d+)-1-\d+"/.exec(shown('score').pages[0]);
			await musica.panel.openNote(Number(from), Number(to));
			const selected = editor.document.getText(vscode.window.activeTextEditor.selection);
			assert.match(selected, /^[A-G]/);
			assert.ok(text.includes(selected));
		},
		'the notes can also be printed, or blocks': async () => {
			musica.panel.setView('score');
			await until('the printed page', () => /Nocturne/.test(shown('score')?.pages[0]));
			musica.panel.setView('blocks');
			await until('the picture', () => /Nocturne.*F5/s.test(shown('picture')?.svg));
			assert.equal(shown('score'), undefined);
		},
		'one button each for code, both and paper': async () => {
			const sees = async (layout) => {
				await vscode.commands.executeCommand(
					`musica.view${layout[0].toUpperCase()}${layout.slice(1)}`
				);
				await until(layout, () => musica.panel.layout === layout);
			};
			musica.panel.setView('hand');
			await sees('paper');
			assert.equal(vscode.window.visibleTextEditors.length, 0);
			const { pages } = await until('the page', () => shown('score'));
			const [, from, to] = /id="m(?<from>\d+)-(?<to>\d+)-1-\d+"/.exec(pages[0]);
			await musica.panel.openNote(Number(from), Number(to)); // the code comes beside the page
			await until('both', () => musica.panel.layout === 'both');
			assert.equal(vscode.window.activeTextEditor.viewColumn, vscode.ViewColumn.One);
			assert.match(
				vscode.window.activeTextEditor.document.getText(vscode.window.activeTextEditor.selection),
				/^[A-G]/
			);
			await sees('paper');
			await sees('both');
			assert.equal(vscode.window.visibleTextEditors.length, 1);
			await sees('code');
			await vscode.commands.executeCommand('musica.showResult'); // the layout from before
			await until('both again', () => musica.panel.layout === 'both' && shown('score'));
			// Someone who presses the buttons quickly.
			const { document } = vscode.window.activeTextEditor;
			await Promise.all(['paper', 'code', 'both', 'code', 'paper'].map((l) => musica.show(l)));
			await until('the paper', () => musica.panel.layout === 'paper');
			assert.equal(document.isClosed, false); // the text stays open behind it
			await sees('both');
		},
		'the preview has the code on the left and the notes on the right': async () => {
			const columnOfPaper = () =>
				vscode.window.tabGroups.all.find((g) =>
					g.tabs.some((t) => t.input instanceof vscode.TabInputWebview)
				)?.viewColumn;
			await musica.show('code');
			assert.equal(columnOfPaper(), undefined);
			await vscode.commands.executeCommand('musica.preview');
			await until('both', () => musica.panel.layout === 'both' && shown('score'));
			assert.equal(vscode.window.activeTextEditor.viewColumn, vscode.ViewColumn.One);
			assert.equal(columnOfPaper(), vscode.ViewColumn.Two);
			await vscode.commands.executeCommand('musica.preview');
			await until('only the code', () => musica.panel.layout === 'code');
			assert.equal(columnOfPaper(), undefined);
			await musica.show('paper');
			await vscode.commands.executeCommand('musica.preview'); // also when the paper hides the code
			await until('both again', () => musica.panel.layout === 'both');
			assert.equal(columnOfPaper(), vscode.ViewColumn.Two);
		},
		'one player alone, with how the music is played': async () => {
			musica.panel.setView('score');
			const all = await until('all players', () => shown('score'));
			assert.equal(all.players.length, 3);
			assert.equal(all.player, '');
			assert.equal(all.parts.length, 0);
			const piano = all.players.find((p) => /Piano/.test(p.name));
			musica.panel.setPlayer(piano.id);
			const hands = () => {
				const s = shown('score');
				return s?.parts[0]?.picture === 'keys' && s;
			};
			const { parts } = await until('the piano', hands);
			assert.ok(parts[0].steps.some((s) => s.touches.some((t) => t.finger > 0)));
			await open('10-guitar-fingers.muse'); // one player, so it is chosen already
			const guitar = await until('the guitar', () => {
				const s = shown('score');
				return s?.parts[0]?.picture === 'strings' && s;
			});
			assert.equal(guitar.parts[0].steps[0].touches[0].string, 5);
			await open('02-nocturne.muse');
			await until('the piano, as it was left', hands);
			musica.panel.setPlayer('');
			await until('all players again', () => shown('score')?.player === '');
		},
		'export makes note paper': async () => {
			const folder = path.join(examples, 'exported');
			fs.mkdirSync(folder);
			const asked = [];
			musica.ask.file = async (_, filters) => {
				const [[ending]] = Object.values(filters);
				return vscode.Uri.file(path.join(folder, `page.${ending}`));
			};
			musica.ask.choose = async (_, detail) => {
				asked.push(detail);
				return;
			};
			await open('07-requiem.muse');
			await until(
				'the requiem',
				() =>
					/Quantus|Dies/.test(shown('score')?.pages.join('') ?? '') ||
					shown('score')?.pages[0].length > 200000
			);
			const save = async (kind) =>
				(await musica.export(kind)).map((uri) => [
					path.basename(uri.fsPath),
					fs.readFileSync(uri.fsPath),
				]);
			// Two lines of the full score fit on a sheet.
			for (const [view, count] of [
				['hand', 2],
				['score', 2],
			]) {
				const names = Array.from({ length: count }, (_, i) => `page-${i + 1}.png`);
				musica.panel.setView(view);
				const png = await save('png');
				assert.deepEqual(
					png.map(([name]) => name),
					names
				);
				for (const [, data] of png) {
					assert.equal(data.readUInt32BE(16), 2480);
					assert.equal(data.readUInt32BE(20), 3508);
				}
				// The pages are there already, and the answer is no.
				const before = fs.readFileSync(path.join(folder, 'page-2.png'));
				assert.deepEqual(await musica.export('png'), []);
				assert.equal(asked.pop(), names.join('\n'));
				assert.deepEqual(fs.readFileSync(path.join(folder, 'page-2.png')), before);
				const [[, file]] = await save('pdf');
				assert.match(
					file.toString('latin1'),
					new RegExp(`^%PDF-1\\.4.*/Count ${count}>>.*%%EOF\n$`, 's')
				);
				const svg = await save('svg');
				assert.equal(svg.length, count);
				assert.match(svg[0][1].toString(), /<svg width="210mm" height="297mm"/);
				const [[, web]] = await save('html');
				assert.match(web.toString(), /^<!DOCTYPE html>/);
				if (process.env.MUSICA_TEST_KEEP) {
					fs.cpSync(folder, path.join(process.env.MUSICA_TEST_KEEP, view), { recursive: true });
				}
				for (const name of fs.readdirSync(folder)) {
					fs.rmSync(path.join(folder, name));
				}
			}
			assert.equal(asked.length, 0);
			musica.panel.setView('hand');
		},
		'export makes sound, or says what is missing': async () => {
			if (!process.env.MUSICA_ENGINE) {
				console.log('  (no engine, so no sound was saved)');
				return;
			}
			await open('02-nocturne.muse');
			let question = '';
			musica.ask.choose = async (_, detail, ...answers) => {
				question = detail;
				return answers.find((a) => /Simple/.test(a));
			};
			const target = path.join(examples, 'exported', 'my nocturne é.mp3');
			musica.ask.file = async () => vscode.Uri.file(target);
			let choices = [];
			let wanted = /As Written/;
			musica.ask.pick = async (items) => {
				choices = items;
				return items.find((i) => wanted.test(i.label));
			};
			const saved = await musica.export('sound');
			assert.equal(saved.length, 1);
			assert.equal(choices.length, 3);
			assert.match(question, /Violin/);
			assert.ok(fs.statSync(target).size > 20000);
			// One file for each player, and never over other files without a question.
			wanted = /Each Player/;
			const parts = () =>
				fs.readdirSync(path.dirname(target)).filter((f) => f.startsWith('my nocturne é - '));
			assert.equal((await musica.export('sound')).length, 1);
			assert.equal(parts().length, 3);
			const mine = path.join(path.dirname(target), parts()[0]);
			fs.writeFileSync(mine, 'mine');
			const simple = musica.ask.choose;
			musica.ask.choose = async (text, ...rest) => {
				if (/Replace/.test(text)) {
					question = rest[0];
					return;
				}
				return simple(text, ...rest);
			};
			assert.deepEqual(await musica.export('sound'), []);
			assert.match(question, /my nocturne é - /);
			assert.equal(fs.readFileSync(mine, 'utf8'), 'mine');
			let error = '';
			musica.ask.error = async (text) => {
				error = text;
			};
			fs.renameSync(target, `${target}.old`);
			const engine = process.env.MUSICA_ENGINE; // a copy that this test may move
			fs.renameSync(engine, `${engine}.away`);
			assert.deepEqual(await musica.export('sound'), []);
			assert.match(error, /To export sound you need the audio engine, musica-engine/);
			fs.renameSync(`${engine}.away`, engine);
		},
		'the picture follows the cursor and the typing': async () => {
			musica.panel.setView('blocks');
			await until('the picture', () => /Nocturne.*F5/s.test(shown('picture')?.svg));
			const editor = vscode.window.visibleTextEditors[0];
			editor.selection = new vscode.Selection(12, 0, 12, 0);
			await until('the cursor', () => shown('cursor')?.line === 13);
			const before = shown('picture').svg;
			await editor.edit((e) => e.insert(new vscode.Position(0, 0), '// more\n'));
			await until('a fresh picture', () => shown('picture').svg !== before);
		},
		'music plays, and the sounding notes are known': async () => {
			if (!process.env.MUSICA_ENGINE) {
				console.log('  (no engine, so nothing was played)');
				return;
			}
			await vscode.commands.executeCommand('musica.play');
			const now = await until(
				'the notes',
				() => musica.player.now?.notes?.length > 0 && musica.player.now
			);
			assert.equal(now.title, 'Nocturne');
			assert.equal(shown('volume').percent, musica.panel.volume.percent);
			assert.equal(musica.server.volume, (musica.panel.volume.percent / 100) ** 2);
			musica.panel.setView('score');
			const heard = await until('the sounding notes', () => {
				const s = shown('sounding');
				return s?.places.length > 0 && s;
			});
			for (const place of heard.places) {
				const id = new RegExp(`id="m${place}-\\d+-${heard.measure}-`);
				assert.match(shown('score').pages[0], id);
			}
			const { length } = musica.player.now;
			await vscode.commands.executeCommand('musica.forward');
			assert.ok(musica.player.now.seconds >= Math.min(5, length));
			musica.player.seek(0.5); // back, as from 0:23 to 0:10
			await until('the music from before', () => {
				const { seconds } = shown('playing').now ?? {};
				return seconds > 0.3 && seconds < 3;
			});
			const { text } = musica.ask;
			try {
				musica.ask.text = async () => '0:03';
				await vscode.commands.executeCommand('musica.stop');
				await vscode.commands.executeCommand('musica.goToTime');
			} finally {
				musica.ask.text = text;
			}
			await until('the music from a time', () => musica.player.now?.seconds >= 3);
			await vscode.commands.executeCommand('musica.stop');
			assert.equal(musica.player.now, undefined);
		},
		'help while writing': async () => {
			const editor = await open('05-parts.muse');
			const { uri } = editor.document;
			const text = editor.document.getText();
			const at = editor.document.positionAt(text.indexOf('part ') + 6);
			const rename = await vscode.commands.executeCommand(
				'vscode.executeDocumentRenameProvider',
				uri,
				at,
				'zebra'
			);
			assert.ok(rename.get(uri).length > 1);
			const hover = await vscode.commands.executeCommand('vscode.executeHoverProvider', uri, at);
			assert.ok(hover.length > 0);
			const measure = editor.document.positionAt(text.indexOf('measure ') + 2);
			const [help] = await vscode.commands.executeCommand(
				'vscode.executeHoverProvider',
				uri,
				measure
			);
			assert.match(help.contents[0].value, /called a bar.*```musica\nmeasure 1/s);
			const words = await vscode.commands.executeCommand(
				'vscode.executeCompletionItemProvider',
				uri,
				editor.document.positionAt(text.length)
			);
			assert.ok(words.items.some((i) => i.label === 'composition'));
		},
		'a word from another file brings its use line': async () => {
			const editor = await open('03-patterns.muse');
			const text = editor.document.getText();
			await replace(editor, `${text}\nuse Night`);
			const words = await vscode.commands.executeCommand(
				'vscode.executeCompletionItemProvider',
				editor.document.uri,
				editor.document.positionAt(text.length + 10)
			);
			const pad = words.items.find((i) => i.label === 'NightPad');
			assert.match(pad.additionalTextEdits[0].newText, /use "library\/night-sounds\/night-sounds"/);
			await replace(editor, text);
		},
		'the downloads page shows instruments and models, and gets nothing by itself': async () => {
			await open('02-nocturne.muse');
			await vscode.commands.executeCommand('musica.getInstruments');
			const state = await until(
				'the lists',
				() => musica.downloads.state?.sounds && musica.downloads.state
			);
			assert.ok(state.sounds.instruments.length > 40);
			assert.ok(state.sounds.instruments.every((i) => !i.ready && i.licence && i.author));
			assert.equal(state.models[0].state, 'missing');
			assert.equal(state.piece, '02-nocturne.muse');
			assert.match(state.needs.instruments, /Piano/);
			assert.deepEqual(musica.queue.jobs, []);
			assert.equal(fs.existsSync(process.env.MUSICA_SOUNDS), false);
		},
		'the downloads page adds a package, uses it and removes it': async () => {
			const package_ = path.join(examples, 'runs');
			fs.mkdirSync(package_);
			fs.writeFileSync(
				path.join(package_, 'package.toml'),
				'name = "anna/runs"\nversion = "1.0.0"\nauthors = ["Anna"]\nlicense = "CC0-1.0"\n'
			);
			fs.writeFileSync(path.join(package_, 'runs.muse'), 'pattern Up(a) {\n    a whole\n}\n');
			const song = path.join(examples, 'packaged', 'song.muse');
			fs.mkdirSync(path.dirname(song));
			fs.writeFileSync(
				song,
				'composition Song {\n    instrument Flute\n    measure 1 { C5 whole }\n}\n'
			);
			const editor = await open('packaged/song.muse');
			const text = editor.document.getText();
			await vscode.commands.executeCommand('musica.getInstruments', 'packages');
			await until('the piece', () => musica.downloads.state?.piece === 'song.muse');
			await musica.downloads.answer({ type: 'add', what: '../runs' });
			const { packages, news } = musica.downloads.state;
			assert.equal(packages[0].state, 'ready');
			assert.match(news, /anna\/runs 1\.0\.0 by Anna, CC0-1\.0, is ready/);
			await musica.downloads.answer({ type: 'use', use: 'anna/runs' });
			assert.ok(editor.document.getText().startsWith('use "anna/runs"\n\ncomposition'));
			assert.equal(vscode.window.activeTextEditor.document, editor.document);
			await vscode.commands.executeCommand('undo');
			assert.equal(editor.document.getText(), text);
			const { choose } = musica.ask;
			musica.ask.choose = (_text, _detail, yes) => Promise.resolve(yes);
			try {
				await musica.downloads.answer({ type: 'removePackage', name: 'anna/runs' });
			} finally {
				musica.ask.choose = choose;
			}
			assert.deepEqual(musica.downloads.state.packages, []);
			assert.equal(fs.existsSync(path.join(path.dirname(song), 'packages', 'anna')), false);
			const page = vscode.window.tabGroups.all
				.flatMap((g) => g.tabs)
				.find((t) => t.label === 'Musica: Downloads');
			await vscode.window.tabGroups.close(page);
		},
		'writing faster: the next measure, and a counter of beats': async () => {
			const editor = await open('faster.muse');
			const { document } = editor;
			const before = document.getText();
			editor.selection = new vscode.Selection(5, 12, 5, 12);
			await until('the counter', () => musica.beats.text === '4 of 4 beats');
			await vscode.commands.executeCommand('musica.nextMeasure');
			assert.match(
				document.getText(),
				/\n {8}vc\. C3 whole\n {4}\}\n {4}measure 2 \{\n {8}vi\. \n {8}vc\. \n {4}\}\n\}/
			);
			await vscode.commands.executeCommand('type', { text: 'D5 half' });
			await until('the counter', () => musica.beats.text === '2 of 4 beats');
			const { line } = editor.selection.active;
			const lines = () => musica.mistakes.shown.get(String(document.uri)) ?? [];
			await until('the mistake', () => mistakes(editor).some((m) => m.code === 'E302'));
			assert.ok(!lines().some((l) => l.line === line)); // the counter says it
			await vscode.commands.executeCommand('jumpToNextSnippetPlaceholder');
			await vscode.commands.executeCommand('type', { text: 'C3 whole' });
			assert.match(document.getText(), /vi\. D5 half\n {8}vc\. C3 whole\n/);
			await until('the message', () => lines().some((l) => l.line === line));
			for (let i = 0; i < 20 && document.getText() !== before; i++) {
				await vscode.commands.executeCommand('undo');
			}
			assert.equal(document.getText(), before);
			await vscode.commands.executeCommand('workbench.action.files.revert');
		},
		'keys and a menu change the selected notes': async () => {
			const editor = await open('faster.muse');
			const { document } = editor;
			const before = document.getText();
			const line = () => document.lineAt(4).text.trim();
			editor.selection = new vscode.Selection(4, 12, 4, 12);
			await vscode.commands.executeCommand('musica.note.stepUp');
			assert.equal(line(), 'vi. E5 whole');
			// A key that is held down: each change waits for the one before.
			await Promise.all(
				[1, 2, 3].map(() => vscode.commands.executeCommand('musica.note.stepDown'))
			);
			assert.equal(line(), 'vi. B4 whole');
			await vscode.commands.executeCommand('undo');
			assert.equal(line(), 'vi. C5 whole');
			await vscode.commands.executeCommand('musica.note.shorter');
			assert.equal(line(), 'vi. C5 half.');
			const { pick } = musica.ask;
			let offered = [];
			musica.ask.pick = (items) => {
				offered = items.map((i) => i.action);
				return Promise.resolve(items.find((i) => i.action === 'pizzicato'));
			};
			try {
				await vscode.commands.executeCommand('musica.changeNotes');
			} finally {
				musica.ask.pick = pick;
			}
			assert.ok(offered.includes('louder') && offered.includes('rest'));
			assert.equal(line(), 'vi. C5 half. pizzicato');
			for (let i = 0; i < 20 && document.getText() !== before; i++) {
				await vscode.commands.executeCommand('undo');
			}
			assert.equal(document.getText(), before);
			await vscode.commands.executeCommand('workbench.action.files.revert');
		},
		'the bar on the paper changes the clicked note': async () => {
			const editor = await open('faster.muse');
			const { document } = editor;
			await vscode.commands.executeCommand('musica.viewBoth');
			const text = () => document.getText();
			const chosen = () => shown('chosen')?.chosen;
			await until('the paper', () => musica.panel.shown.some((m) => m.type === 'score'));
			const from = text().indexOf('D5 whole');
			await musica.panel.choose(from, from + 8, 1);
			await until('the bar', () => chosen()?.note.title === 'D5 whole');
			assert.ok(chosen().note.marks.some((m) => m.mark === 'pizzicato' && !m.on));
			await musica.changeChosen('octaveUp');
			await until('the same note', () => chosen()?.note.title === 'D6 whole');
			await musica.changeChosen('accent');
			await until('the mark', () => chosen()?.note.marks.some((m) => m.mark === 'accent' && m.on));
			assert.match(text(), /vi\. D6 whole accent\n/);
			assert.equal(document.getText(editor.selection), 'D6 whole accent');
			for (let i = 0; i < 9; i++) {
				await musica.changeChosen('octaveUp');
			}
			assert.match(musica.changer.said, /no note beyond/);
			await editor.edit((e) => e.insert(new vscode.Position(0, 0), '// mine\n'));
			await until('no bar', () => !chosen()); // someone writes in the text
			await vscode.commands.executeCommand('workbench.action.files.revert');
		},
		'the settings page changes the piece and the project': async () => {
			const folder = path.join(examples, 'settings');
			fs.mkdirSync(folder);
			const name = path.join(folder, 'a.muse');
			const text =
				'use Violin as vi\n\ncomposition A {\n    tempo 90 // calm\n    measure 1 { vi. C4 whole }\n}\n';
			fs.writeFileSync(name, text);
			const { document } = await open('settings/a.muse');
			const { settings } = musica;
			await vscode.commands.executeCommand('musica.settings');
			const state = (what, test) =>
				until(what, () => settings.state?.piece === 'a.muse' && test(settings.state));
			await state('the settings', (s) => s.settings?.pieces[0].tempo === '90');
			assert.equal(settings.state.settings.project.exists, false);
			const set = (wish) => settings.answer({ type: 'set', wish });

			// Two changes at once wait for each other. Undo takes the last one back.
			await Promise.all([
				set({ of: 'piece', name: 'A', field: 'tempo', value: '72' }),
				set({ of: 'player', group: '', name: 'vi', field: 'volume', value: 80 }),
			]);
			const changed = text.replace('90', '72').replace('as vi', 'as vi { volume 80% }');
			assert.equal(document.getText(), changed);
			assert.equal(settings.state.settings.players[0].volume, 80);
			await set({ of: 'piece', name: 'A', field: 'key', value: 'H major' });
			assert.ok(settings.state.news);
			assert.equal(document.getText(), changed);

			// The project gets its file with the first change, and keeps what was not saved yet.
			const file = vscode.Uri.file(path.join(folder, 'muse.toml'));
			const written = () => fs.readFileSync(file.fsPath, 'utf8').replaceAll('\r\n', '\n');
			await set({ of: 'project', field: 'project.name', value: 'Evening' });
			assert.equal(written(), '[project]\nname = "Evening"\n');
			const toml = await vscode.workspace.openTextDocument(file);
			const more = new vscode.WorkspaceEdit();
			more.insert(file, new vscode.Position(0, 0), '# mine\n');
			await vscode.workspace.applyEdit(more);
			assert.ok(toml.isDirty);
			await set({ of: 'project', field: 'lint.profile', value: 'beginner' });
			assert.equal(
				written(),
				'# mine\n[project]\nname = "Evening"\n\n[lint]\nprofile = "beginner"\n'
			);

			// A warning is turned off for the whole project.
			await vscode.window.showTextDocument(document, vscode.ViewColumn.One);
			const low = new vscode.WorkspaceEdit();
			const at = document.positionAt(document.getText().indexOf('C4'));
			low.replace(document.uri, new vscode.Range(at, at.translate(0, 2)), 'C3');
			await vscode.workspace.applyEdit(low);
			const warnings = () =>
				vscode.languages.getDiagnostics(document.uri).filter((d) => d.code === 'P101');
			const [warning] = await until('the warning', () => warnings().length > 0 && warnings());
			const actions = await vscode.commands.executeCommand(
				'vscode.executeCodeActionProvider',
				document.uri,
				warning.range
			);
			const off = actions.find((a) => a.title === 'Turn P101 off in the whole project');
			assert.ok(off, JSON.stringify(actions.map((a) => a.title)));
			const { tell } = musica.ask;
			musica.ask.tell = () => Promise.resolve(undefined);
			try {
				await vscode.commands.executeCommand(off.command.command, ...off.command.arguments);
			} finally {
				musica.ask.tell = tell;
			}
			await until('no warning', () => warnings().length === 0);

			// A change belongs to the piece that the page shows, not to the next file.
			await open('02-nocturne.muse');
			await until('the next file', () => settings.state?.piece === '02-nocturne.muse');
			await settings.set(document, { of: 'piece', name: 'A', field: 'tempo', value: '60' });
			assert.match(document.getText(), /tempo 60/);
			fs.rmSync(folder, { recursive: true });
			await vscode.commands.executeCommand('workbench.action.closeAllEditors');
		},
		'switching files: work stays with the file it was started for': async () => {
			const uri = (name) => vscode.Uri.file(path.join(examples, name));
			const show = async (name) =>
				vscode.window.showTextDocument(await vscode.workspace.openTextDocument(uri(name)), {
					preview: false,
					viewColumn: vscode.ViewColumn.One,
				});
			const second = '02-nocturne.muse';
			const nocturne = await vscode.workspace.openTextDocument(uri(second));
			const other = nocturne.getText();
			const inPanel = () => musica.panel.document?.uri.path.endsWith(second);
			const front = () => vscode.window.activeTextEditor?.document.uri.path.endsWith(second);

			// The paper follows to the second file, also while it is still opening for the first.
			const { document } = await show('faster.muse');
			const opening = musica.panel.arrange('both', document);
			await show(second);
			await opening;
			await until('the paper of the second file', () => front() && inPanel());

			// A change of a note reaches the first file only.
			await show('faster.muse');
			await until('the paper of the first file', () => !inPanel() && shown('score'));
			const from = document.getText().indexOf('D5 whole');
			await musica.panel.choose(from, from + 8, 1);
			await until('the bar', () => shown('chosen')?.chosen);
			const changing = [musica.changeChosen('octaveUp'), musica.changeChosen('octaveUp')];
			await show(second);
			await Promise.all(changing);
			await until('no bar', () => inPanel() && !shown('chosen')?.chosen);
			assert.match(document.getText(), /vi\. D[567] whole\n/);
			assert.equal(nocturne.getText(), other);
			await show('faster.muse');
			await vscode.commands.executeCommand('workbench.action.files.revert');

			// A deep check that ends later does not pull the user back.
			const { tell } = musica.ask;
			let told = '';
			musica.ask.tell = (text) => {
				told = text;
				return Promise.resolve(undefined);
			};
			try {
				const { document: first } = await show('01-first-song.muse');
				await until('the first song', () => musica.panel.document === first);
				// The answer comes only after the switch, as with a long piece.
				const { server } = musica;
				let go;
				const switched = new Promise((resolve) => {
					go = resolve;
				});
				server.deep = async (...given) => {
					const answer = await Object.getPrototypeOf(server).deep.apply(server, given);
					await switched;
					return answer;
				};
				const checking = musica.deep.run(first, 'classical');
				await show(second);
				await until('the second file', () => front() && inPanel());
				go();
				await checking;
				Reflect.deleteProperty(server, 'deep');
				assert.match(told, /01-first-song\.muse is ready/);
				await until('still the second file', () => front() && inPanel());
				assert.ok(!shown('deep')?.deep);
				musica.deep.forget(first);
			} finally {
				musica.ask.tell = tell;
			}

			// VS Code forgets a file some time after its tab is gone. Work for it still goes on.
			const closed = { uri: uri('15-rain.muse'), isClosed: true, isUntitled: false };
			assert.ok((await musica.server.soundReady(closed)).pieces);
			const unsaved = { uri: vscode.Uri.parse('untitled:x'), isClosed: true, isUntitled: true };
			await assert.rejects(musica.server.soundReady(unsaved), /closed before it was saved/);
		},
		'links play one composition or one pattern': async () => {
			const editor = await open('03-patterns.muse');
			const links = await until('the links', async () => {
				const found = await vscode.commands.executeCommand(
					'vscode.executeCodeLensProvider',
					editor.document.uri
				);
				return found?.length > 1 && found;
			});
			const { command } = links.find((l) => l.command.arguments[1] === 'pattern');
			assert.match(command.title, /Play/);
			if (process.env.MUSICA_ENGINE) {
				await vscode.commands.executeCommand(command.command, ...command.arguments);
				await until('the music', () => musica.player.now);
				await vscode.commands.executeCommand('musica.stop');
			}
		},
		'importing makes a new piece and shows it': async () => {
			const from = path.join(examples, 'flute.musicxml');
			fs.writeFileSync(
				from,
				`<?xml version="1.0"?><score-partwise version="4.0"><part-list><score-part id="P1"><part-name>Flute</part-name></score-part></part-list>
<part id="P1"><measure number="1"><attributes><divisions>1</divisions><time><beats>4</beats><beat-type>4</beat-type></time></attributes>
<note><pitch><step>C</step><octave>5</octave></pitch><duration>4</duration><type>whole</type></note></measure></part></score-partwise>`
			);
			const { open: dialog, folder } = musica.ask;
			const project = path.join(examples, 'my-project');
			musica.ask.open = () => Promise.resolve([vscode.Uri.file(from)]);
			musica.ask.folder = () => Promise.resolve(vscode.Uri.file(project));
			try {
				await vscode.commands.executeCommand('musica.importMusic');
				assert.ok(vscode.window.activeTextEditor.document.fileName.endsWith('flute.muse'));
				assert.match(vscode.window.activeTextEditor.document.getText(), /C5/);
				await until('the page', () => musica.panel.layout === 'both');
				await vscode.commands.executeCommand('musica.newProject');
				assert.ok(vscode.window.activeTextEditor.document.fileName.endsWith('song.muse'));
				assert.ok(fs.existsSync(path.join(project, 'muse.toml')));
			} finally {
				Object.assign(musica.ask, { open: dialog, folder });
			}
		},
		'a quick fix corrects a real mistake': async () => {
			const editor = await open('03-patterns.muse');
			const text = editor.document.getText();
			await replace(editor, text.replace('measure', 'mesure'));
			// The mistake of the test before can still be there for a moment.
			const found = await until('the mistake', () =>
				mistakes(editor).find((m) => m.code === 'E105')
			);
			const actions = await vscode.commands.executeCommand(
				'vscode.executeCodeActionProvider',
				editor.document.uri,
				found.range
			);
			const fix = actions.find((a) => a.title === 'Change to measure');
			await vscode.workspace.applyEdit(fix.edit);
			await until('no mistakes', () => mistakes(editor).length === 0);
			assert.equal(editor.document.getText(), text);
		},
		'mistakes are shown in the panel': async () => {
			await open('mistakes/two-lines.muse');
			const problem = await until('the problem', () => shown('problem'));
			assert.match(problem.text, /There are mistakes/);
			const editor = vscode.window.activeTextEditor;
			const [found] = await until(
				'the mistake',
				() => mistakes(editor).length > 0 && mistakes(editor)
			);
			assert.match(found.message, /two lines/);
		},
		'mistakes are written in the text when a file opens': async () => {
			const editor = await open('mistakes/measure-too-long.muse');
			const lines = () => musica.mistakes.shown.get(String(editor.document.uri)) ?? [];
			const [line] = await until('the message', () => lines().length > 0 && lines());
			const [found] = mistakes(editor);
			assert.equal(line.line, found.range.start.line);
			assert.ok(line.error && found.message.startsWith(line.message.slice(0, 20)));
			assert.match(musica.mistakes.status, /1 mistake/);
			await open('02-nocturne.muse');
			await until('no count', () => musica.mistakes.status === '');
		},
		'a mistake is marked on the last good page': async () => {
			const editor = await open('02-nocturne.muse');
			const good = await until(
				'the page',
				() => shown('score') && !shown('problem') && shown('score')
			);
			const text = editor.document.getText();
			const at = text.lastIndexOf('half');
			const range = new vscode.Range(
				editor.document.positionAt(at),
				editor.document.positionAt(at + 4)
			);
			await editor.edit((e) => e.replace(range, 'hlaf'));
			await until('the old page', () => shown('problem'));
			const { list, marks } = await until(
				'the list',
				() =>
					shown('problems')?.list.length > 0 &&
					shown('problems')?.marks.length > 0 &&
					shown('problems')
			);
			assert.equal(shown('score'), good); // it stays
			assert.equal(list[0].severity, 'error');
			assert.equal(list[0].line, range.start.line + 1);
			assert.ok(good.pages[0].includes(`id="m${marks[0].from}-${marks[0].to}-`));
			assert.equal(marks[0].severity, 'error');
			await editor.edit((e) => e.replace(range, 'half'));
			await until('no problems', () => shown('problems')?.list.length === 0 && !shown('problem'));
		},
		'a warning is marked on its note': async () => {
			const editor = await open('02-nocturne.muse');
			const text = editor.document.getText();
			await replace(editor, text.replace('vi.D5 quarter', 'vi.D1 quarter')); // too low
			const { list, marks } = await until(
				'the warning',
				() => shown('problems')?.marks.length > 0 && !shown('problem') && shown('problems')
			);
			assert.equal(list[0].severity, 'warning');
			assert.equal(marks[0].severity, 'warning');
			await replace(editor, text);
			await until('no problems', () => shown('problems')?.list.length === 0);
		},
		'every example has its paper and no mistakes': async () => {
			musica.panel.setView('hand');
			const names = fs.readdirSync(examples).filter((name) => name.endsWith('.muse'));
			assert.ok(names.length >= 14);
			for (const name of names) {
				const editor = await open(name);
				await until(
					name,
					() => musica.panel.document === editor.document && shown('score') && !shown('busy').busy
				);
				assert.equal(shown('problem'), undefined, name);
				assert.deepEqual(
					mistakes(editor).filter((d) => d.severity <= vscode.DiagnosticSeverity.Warning),
					[],
					name
				);
			}
		},
		'a deep check shows how the music is built': async () => {
			const editor = await open('07-requiem.muse');
			await until('the paper', () => musica.panel.document === editor.document && shown('score'));
			let styles = [];
			musica.ask.pick = async (items) => {
				styles = items;
				return items.find((i) => i.name === 'classical');
			};
			const own = () => mistakes(editor).filter((d) => /^M\d/.test(d.code));
			assert.deepEqual(own(), []); // it runs only when someone asks
			await vscode.commands.executeCommand('musica.deepCheck');
			assert.equal(styles[0].name, 'general');
			const { deep } = await until('the result', () => shown('deep')?.deep && shown('deep'));
			assert.equal(deep.style, 'classical');
			assert.equal(deep.old, false);
			assert.equal(deep.pieces[0].ratings.length, 6);
			assert.equal(own().length, deep.findings.length);
			assert.ok(own().length > 0);
			assert.ok(own().every((d) => d.severity === vscode.DiagnosticSeverity.Information));
			// The third measure of the curve leads to its text.
			const third = deep.pieces[0].tension[2];
			await musica.panel.openDeep(third.place);
			const { document, selection } = vscode.window.activeTextEditor;
			assert.equal(document, editor.document);
			assert.ok(!selection.isEmpty);
			const before = document.getText().slice(0, document.offsetAt(selection.start));
			assert.equal(/.*measure (?<number>\d+)/s.exec(before)?.groups.number, String(third.measure));
			// A change makes it an old result. Its places still lead to the same words.
			const words = document.getText(selection);
			const change = async (range, text) => {
				const edit = new vscode.WorkspaceEdit();
				edit.replace(document.uri, range, text);
				await vscode.workspace.applyEdit(edit);
			};
			await change(new vscode.Range(0, 0, 0, 0), '// more\n');
			await until('an old result', () => shown('deep').deep.old);
			assert.deepEqual(own(), []);
			await musica.panel.openDeep(third.place);
			assert.equal(document.getText(vscode.window.activeTextEditor.selection), words);
			await musica.deep.run(document, 'jazz');
			assert.equal(shown('deep').deep.old, false);
			assert.equal(shown('deep').deep.style, 'jazz');
			// Another file has no result, and this one keeps its own.
			await open('02-nocturne.muse');
			await until('no result', () => !shown('deep').deep);
			await open('07-requiem.muse');
			await until('the result again', () => shown('deep').deep);
			musica.deep.forget(document);
			assert.equal(shown('deep').deep, undefined);
			assert.deepEqual(own(), []);
			await change(new vscode.Range(0, 0, 1, 0), '');
		},
		'the buttons in the panel play and stop': async () => {
			if (!process.env.MUSICA_ENGINE) {
				return;
			}
			await vscode.commands.executeCommand('musica.viewPaper');
			await until('the paper', () => musica.panel.layout === 'paper');
			await vscode.commands.executeCommand('musica.play'); // without any text on the screen
			await until('the time', () => shown('playing')?.now?.length > 0);
			await vscode.commands.executeCommand('musica.stop');
			await until('the end', () => shown('playing') && !shown('playing').now);
		},
		'a new piece has no mistakes and shows its paper': async () => {
			await vscode.commands.executeCommand('musica.newPiece');
			const { pages } = await until('the paper', () => shown('score'));
			assert.equal(pages.length, 1);
			assert.equal(musica.panel.layout, 'both');
			assert.deepEqual(mistakes(vscode.window.activeTextEditor), []);
			assert.equal(shown('problem'), undefined);
			await vscode.commands.executeCommand('workbench.action.revertAndCloseActiveEditor');
		},
		'a missing program gives a clear message': async () => {
			const settings = vscode.workspace.getConfiguration('musica');
			await settings.update(
				'path',
				path.join(examples, 'no-such-musica'),
				vscode.ConfigurationTarget.Global
			);
			await until('the message', () => /There is no program at/.test(shown('problem')?.text));
			await settings.update('path', 'musica', vscode.ConfigurationTarget.Global);
			await until('the message', () => /must be a full path/.test(shown('problem')?.text));
		},
		'another musica is used at once': async () => {
			const settings = vscode.workspace.getConfiguration('musica');
			await settings.update(
				'path',
				process.env.MUSICA_TEST_FAKE,
				vscode.ConfigurationTarget.Global
			);
			await until('the server', () => musica.server.running);
		},
		'a mistake appears while typing, and goes away': async () => {
			musica.panel.setView('blocks'); // this musica cannot draw sheet music
			const editor = await open('01-first-song.muse');
			await replace(editor, '\n  WRONG');
			const [found] = await until(
				'the mistake',
				() => mistakes(editor).length > 0 && mistakes(editor)
			);
			assert.equal(found.message, 'This is wrong.');
			assert.deepEqual([found.range.start.line, found.range.start.character], [1, 2]);
			await until('the problem', () => shown('problem'));
			await replace(editor, 'fine');
			await until('no mistakes', () => mistakes(editor).length === 0);
			await until(
				'the unsaved picture',
				() => /Fake 4</.test(shown('picture')?.svg) && !shown('problem')
			);
		},
		'formatting comes from the server': async () => {
			const editor = vscode.window.visibleTextEditors.find((e) =>
				e.document.fileName.endsWith('01-first-song.muse')
			);
			const edits = await vscode.commands.executeCommand(
				'vscode.executeFormatDocumentProvider',
				editor.document.uri,
				{}
			);
			assert.equal(edits[0].newText, '// tidy\n');
		},
		'after a crash the text is safe and the server comes back': async () => {
			const editor = await open('05-parts.muse');
			await replace(editor, 'CRASH');
			await until('the crash', () => !musica.server.running);
			await replace(editor, 'WRONG again');
			await vscode.commands.executeCommand('musica.restartServer');
			await until('the server', () => musica.server.running);
			await until('the mistake', () => mistakes(editor).length === 1);
			assert.equal(editor.document.getText(), 'WRONG again');
		},
	};

	// MUSICA_TEST_ONLY runs the first two steps, which start everything, and those with these words.
	const only = process.env.MUSICA_TEST_ONLY;
	for (const [i, [name, step]] of Object.entries(steps).entries()) {
		if (only && i > 1 && !only.split(',').some((w) => name.includes(w))) {
			continue;
		}
		try {
			await step();
			console.log(`✔ ${name}`);
		} catch (error) {
			console.log(`✖ ${name}`);
			throw error;
		}
	}
};

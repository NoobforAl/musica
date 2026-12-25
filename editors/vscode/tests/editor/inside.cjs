// These steps run inside VS Code, one after the other, in one window.
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vscode = require('vscode');

const examples = process.env.MUSE_TEST_EXAMPLES;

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
	const extension = vscode.extensions.getExtension('muselang.muse-language');
	let muse;
	const shown = (type) => muse.panel.shown.find((m) => m.type === type);
	const mistakes = (editor) => vscode.languages.getDiagnostics(editor.document.uri);

	const steps = {
		'a .muse file is recognised and starts the extension': async () => {
			const editor = await open('02-nocturne.muse');
			assert.equal(editor.document.languageId, 'muse');
			muse = await extension.activate();
			panel = () => muse.panel.shown;
			const commands = await vscode.commands.getCommands(true);
			for (const { command } of extension.packageJSON.contributes.commands) {
				assert.ok(commands.includes(command), command);
			}
		},
		'the real muse: the result is sheet music': async () => {
			assert.equal(muse.server.running, true);
			await vscode.commands.executeCommand('muse.showResult');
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
			await muse.panel.openNote(Number(from), Number(to));
			const selected = editor.document.getText(vscode.window.activeTextEditor.selection);
			assert.match(selected, /^[A-G]/);
			assert.ok(text.includes(selected));
		},
		'the notes can also be printed, or blocks': async () => {
			muse.panel.setView('score');
			await until('the printed page', () => /Nocturne/.test(shown('score')?.pages[0]));
			muse.panel.setView('blocks');
			await until('the picture', () => /Nocturne.*F5/s.test(shown('picture')?.svg));
			assert.equal(shown('score'), undefined);
		},
		'one button each for code, both and paper': async () => {
			const sees = async (layout) => {
				await vscode.commands.executeCommand(
					`muse.view${layout[0].toUpperCase()}${layout.slice(1)}`
				);
				await until(layout, () => muse.panel.layout === layout);
			};
			muse.panel.setView('hand');
			await sees('paper');
			assert.equal(vscode.window.visibleTextEditors.length, 0);
			const { pages } = await until('the page', () => shown('score'));
			const [, from, to] = /id="m(?<from>\d+)-(?<to>\d+)-1-\d+"/.exec(pages[0]);
			await muse.panel.openNote(Number(from), Number(to)); // the code covers the page
			await until('the code', () => muse.panel.layout === 'code');
			assert.match(
				vscode.window.activeTextEditor.document.getText(vscode.window.activeTextEditor.selection),
				/^[A-G]/
			);
			await sees('paper');
			await sees('both');
			assert.equal(vscode.window.visibleTextEditors.length, 1);
			await sees('code');
			await vscode.commands.executeCommand('muse.showResult'); // the layout from before
			await until('both again', () => muse.panel.layout === 'both' && shown('score'));
			// Someone who presses the buttons quickly.
			const { document } = vscode.window.activeTextEditor;
			await Promise.all(['paper', 'code', 'both', 'code', 'paper'].map((l) => muse.show(l)));
			await until('the paper', () => muse.panel.layout === 'paper');
			assert.equal(document.isClosed, false); // the text stays open behind it
			await sees('both');
		},
		'one player alone, with how the music is played': async () => {
			muse.panel.setView('score');
			const all = await until('all players', () => shown('score'));
			assert.equal(all.players.length, 3);
			assert.equal(all.player, '');
			assert.equal(all.parts.length, 0);
			const piano = all.players.find((p) => /Piano/.test(p.name));
			muse.panel.setPlayer(piano.id);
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
			muse.panel.setPlayer('');
			await until('all players again', () => shown('score')?.player === '');
		},
		'export makes note paper': async () => {
			const folder = path.join(examples, 'exported');
			fs.mkdirSync(folder);
			const asked = [];
			muse.ask.file = async (_, filters) => {
				const [[ending]] = Object.values(filters);
				return vscode.Uri.file(path.join(folder, `page.${ending}`));
			};
			muse.ask.choose = async (_, detail) => {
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
				(await muse.export(kind)).map((uri) => [
					path.basename(uri.fsPath),
					fs.readFileSync(uri.fsPath),
				]);
			// Two lines of the full score fit on a sheet.
			for (const [view, count] of [
				['hand', 2],
				['score', 2],
			]) {
				const names = Array.from({ length: count }, (_, i) => `page-${i + 1}.png`);
				muse.panel.setView(view);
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
				assert.deepEqual(await muse.export('png'), []);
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
				if (process.env.MUSE_TEST_KEEP) {
					fs.cpSync(folder, path.join(process.env.MUSE_TEST_KEEP, view), { recursive: true });
				}
				for (const name of fs.readdirSync(folder)) {
					fs.rmSync(path.join(folder, name));
				}
			}
			assert.equal(asked.length, 0);
			muse.panel.setView('hand');
		},
		'export makes sound, or says what is missing': async () => {
			if (!process.env.MUSE_ENGINE) {
				console.log('  (no engine, so no sound was saved)');
				return;
			}
			await open('02-nocturne.muse');
			let question = '';
			muse.ask.choose = async (_, detail, ...answers) => {
				question = detail;
				return answers.find((a) => /Simple/.test(a));
			};
			const target = path.join(examples, 'exported', 'my nocturne é.mp3');
			muse.ask.file = async () => vscode.Uri.file(target);
			let choices = [];
			let wanted = /As Written/;
			muse.ask.pick = async (items) => {
				choices = items;
				return items.find((i) => wanted.test(i.label));
			};
			const saved = await muse.export('sound');
			assert.equal(saved.length, 1);
			assert.equal(choices.length, 3);
			assert.match(question, /Violin/);
			assert.ok(fs.statSync(target).size > 20000);
			// One file for each player, and never over other files without a question.
			wanted = /Each Player/;
			const parts = () =>
				fs.readdirSync(path.dirname(target)).filter((f) => f.startsWith('my nocturne é - '));
			assert.equal((await muse.export('sound')).length, 1);
			assert.equal(parts().length, 3);
			const mine = path.join(path.dirname(target), parts()[0]);
			fs.writeFileSync(mine, 'mine');
			const simple = muse.ask.choose;
			muse.ask.choose = async (text, ...rest) => {
				if (/Replace/.test(text)) {
					question = rest[0];
					return;
				}
				return simple(text, ...rest);
			};
			assert.deepEqual(await muse.export('sound'), []);
			assert.match(question, /my nocturne é - /);
			assert.equal(fs.readFileSync(mine, 'utf8'), 'mine');
			let error = '';
			muse.ask.error = async (text) => {
				error = text;
			};
			fs.renameSync(target, `${target}.old`);
			const engine = process.env.MUSE_ENGINE; // a copy that this test may move
			fs.renameSync(engine, `${engine}.away`);
			assert.deepEqual(await muse.export('sound'), []);
			assert.match(error, /To export sound you need the audio engine, muse-engine/);
			fs.renameSync(`${engine}.away`, engine);
		},
		'the picture follows the cursor and the typing': async () => {
			muse.panel.setView('blocks');
			await until('the picture', () => /Nocturne.*F5/s.test(shown('picture')?.svg));
			const editor = vscode.window.visibleTextEditors[0];
			editor.selection = new vscode.Selection(12, 0, 12, 0);
			await until('the cursor', () => shown('cursor')?.line === 13);
			const before = shown('picture').svg;
			await editor.edit((e) => e.insert(new vscode.Position(0, 0), '// more\n'));
			await until('a fresh picture', () => shown('picture').svg !== before);
		},
		'music plays, and the sounding notes are known': async () => {
			if (!process.env.MUSE_ENGINE) {
				console.log('  (no engine, so nothing was played)');
				return;
			}
			await vscode.commands.executeCommand('muse.play');
			const now = await until(
				'the notes',
				() => muse.player.now?.notes?.length > 0 && muse.player.now
			);
			assert.equal(now.title, 'Nocturne');
			assert.equal(shown('volume').percent, muse.panel.volume.percent);
			assert.equal(muse.server.volume, (muse.panel.volume.percent / 100) ** 2);
			muse.panel.setView('score');
			const heard = await until('the sounding notes', () => {
				const s = shown('sounding');
				return s?.places.length > 0 && s;
			});
			for (const place of heard.places) {
				const id = new RegExp(`id="m${place}-\\d+-${heard.measure}-`);
				assert.match(shown('score').pages[0], id);
			}
			await vscode.commands.executeCommand('muse.stop');
			assert.equal(muse.player.now, undefined);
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
			assert.match(help.contents[0].value, /called a bar.*```muse\nmeasure 1/s);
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
			const lines = () => muse.mistakes.shown.get(String(editor.document.uri)) ?? [];
			const [line] = await until('the message', () => lines().length > 0 && lines());
			const [found] = mistakes(editor);
			assert.equal(line.line, found.range.start.line);
			assert.ok(line.error && found.message.startsWith(line.message.slice(0, 20)));
			assert.match(muse.mistakes.status, /1 mistake/);
			await open('02-nocturne.muse');
			await until('no count', () => muse.mistakes.status === '');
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
			muse.panel.setView('hand');
			const names = fs.readdirSync(examples).filter((name) => name.endsWith('.muse'));
			assert.ok(names.length >= 14);
			for (const name of names) {
				const editor = await open(name);
				await until(
					name,
					() => muse.panel.document === editor.document && shown('score') && !shown('busy').busy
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
			await until('the paper', () => muse.panel.document === editor.document && shown('score'));
			let styles = [];
			muse.ask.pick = async (items) => {
				styles = items;
				return items.find((i) => i.name === 'classical');
			};
			const own = () => mistakes(editor).filter((d) => /^M\d/.test(d.code));
			assert.deepEqual(own(), []); // it runs only when someone asks
			await vscode.commands.executeCommand('muse.deepCheck');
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
			await muse.panel.openDeep(third.place);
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
			await muse.panel.openDeep(third.place);
			assert.equal(document.getText(vscode.window.activeTextEditor.selection), words);
			await muse.deep.run(document, 'jazz');
			assert.equal(shown('deep').deep.old, false);
			assert.equal(shown('deep').deep.style, 'jazz');
			// Another file has no result, and this one keeps its own.
			await open('02-nocturne.muse');
			await until('no result', () => !shown('deep').deep);
			await open('07-requiem.muse');
			await until('the result again', () => shown('deep').deep);
			muse.deep.forget(document);
			assert.equal(shown('deep').deep, undefined);
			assert.deepEqual(own(), []);
			await change(new vscode.Range(0, 0, 1, 0), '');
		},
		'the buttons in the panel play and stop': async () => {
			if (!process.env.MUSE_ENGINE) {
				return;
			}
			await vscode.commands.executeCommand('muse.viewPaper');
			await until('the paper', () => muse.panel.layout === 'paper');
			await vscode.commands.executeCommand('muse.play'); // without any text on the screen
			await until('the time', () => shown('playing')?.now?.length > 0);
			await vscode.commands.executeCommand('muse.stop');
			await until('the end', () => shown('playing') && !shown('playing').now);
		},
		'a new piece has no mistakes and shows its paper': async () => {
			await vscode.commands.executeCommand('muse.newPiece');
			const { pages } = await until('the paper', () => shown('score'));
			assert.equal(pages.length, 1);
			assert.equal(muse.panel.layout, 'both');
			assert.deepEqual(mistakes(vscode.window.activeTextEditor), []);
			assert.equal(shown('problem'), undefined);
			await vscode.commands.executeCommand('workbench.action.revertAndCloseActiveEditor');
		},
		'a missing program gives a clear message': async () => {
			const settings = vscode.workspace.getConfiguration('muse');
			await settings.update(
				'path',
				path.join(examples, 'no-such-muse'),
				vscode.ConfigurationTarget.Global
			);
			await until('the message', () => /There is no program at/.test(shown('problem')?.text));
			await settings.update('path', 'muse', vscode.ConfigurationTarget.Global);
			await until('the message', () => /must be a full path/.test(shown('problem')?.text));
		},
		'another muse is used at once': async () => {
			const settings = vscode.workspace.getConfiguration('muse');
			await settings.update('path', process.env.MUSE_TEST_FAKE, vscode.ConfigurationTarget.Global);
			await until('the server', () => muse.server.running);
		},
		'a mistake appears while typing, and goes away': async () => {
			muse.panel.setView('blocks'); // this muse cannot draw sheet music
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
			await until('the crash', () => !muse.server.running);
			await replace(editor, 'WRONG again');
			await vscode.commands.executeCommand('muse.restartServer');
			await until('the server', () => muse.server.running);
			await until('the mistake', () => mistakes(editor).length === 1);
			assert.equal(editor.document.getText(), 'WRONG again');
		},
	};

	// MUSE_TEST_ONLY runs the first two steps, which start everything, and those with these words.
	const only = process.env.MUSE_TEST_ONLY;
	for (const [i, [name, step]] of Object.entries(steps).entries()) {
		if (only && i > 1 && !name.includes(only)) {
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

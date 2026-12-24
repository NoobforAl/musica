// These steps run inside VS Code, one after the other, in one window.
const assert = require('node:assert/strict');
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
	throw new Error(
		`Waited too long for: ${what}. The panel shows: ${JSON.stringify(panel()).slice(0, 600)}`
	);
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
		'the picture follows the cursor and the typing': async () => {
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
		'a quick fix corrects a real mistake': async () => {
			const editor = await open('03-patterns.muse');
			const text = editor.document.getText();
			await replace(editor, text.replace('measure', 'mesure'));
			const [found] = await until(
				'the mistake',
				() => mistakes(editor).length > 0 && mistakes(editor)
			);
			assert.equal(found.code, 'E105');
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
			assert.match(problem.text, /They are underlined/);
			const editor = vscode.window.activeTextEditor;
			const [found] = await until(
				'the mistake',
				() => mistakes(editor).length > 0 && mistakes(editor)
			);
			assert.match(found.message, /two lines/);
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

	for (const [name, step] of Object.entries(steps)) {
		try {
			await step();
			console.log(`✔ ${name}`);
		} catch (error) {
			console.log(`✖ ${name}`);
			throw error;
		}
	}
};

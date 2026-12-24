// These steps run inside VS Code, one after the other, in one window.
const assert = require('node:assert/strict');
const path = require('node:path');
const vscode = require('vscode');

const examples = process.env.MUSE_TEST_EXAMPLES;

async function until(what, check) {
	for (let i = 0; i < 100; i++) {
		const found = await check();
		if (found) {
			return found;
		}
		await new Promise((resolve) => setTimeout(resolve, 100));
	}
	throw new Error(`Waited too long for: ${what}`);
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
			const commands = await vscode.commands.getCommands(true);
			for (const { command } of extension.packageJSON.contributes.commands) {
				assert.ok(commands.includes(command), command);
			}
		},
		"today's muse: the result is a picture": async () => {
			assert.equal(muse.server.running, false);
			await vscode.commands.executeCommand('muse.showResult');
			assert.match(shown('picture').svg, /Nocturne.*F5/s);
			assert.equal(shown('problem'), undefined);
		},
		'the picture follows the cursor and waits for a save': async () => {
			const editor = vscode.window.visibleTextEditors[0];
			editor.selection = new vscode.Selection(12, 0, 12, 0);
			await until('the cursor', () => shown('cursor')?.line === 13);
			await editor.edit((e) => e.insert(new vscode.Position(0, 0), '// more\n'));
			await until('the note about saving', () => /Save/.test(shown('picture').note));
			await editor.document.save();
			await until('a fresh picture', () => shown('picture').note === '');
		},
		'mistakes are shown in the panel': async () => {
			await open('mistakes/two-lines.muse');
			const problem = await until('the problem', () => shown('problem'));
			assert.match(problem.text, /E401.*two lines/s);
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
		'a muse with a server: it starts': async () => {
			const settings = vscode.workspace.getConfiguration('muse');
			await settings.update('path', process.env.MUSE_TEST_FAKE, vscode.ConfigurationTarget.Global);
			await until('the server', () => muse.server.running && muse.live);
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

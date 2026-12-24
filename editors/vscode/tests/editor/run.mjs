// Opens a real VS Code with the extension and runs inside.cjs in it. Set MUSE_VSCODE to an
// installed Code program to use that one; otherwise a copy is downloaded the first time.
import { execFileSync } from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { runTests } from '@vscode/test-electron';

const here = import.meta.dirname;
const extension = path.join(here, '..', '..');
const root = path.join(extension, '..', '..');
const temporary = fs.mkdtempSync(path.join(os.tmpdir(), 'muse-editor-'));
let exe = '';
if (process.platform === 'win32') {
	exe = '.exe';
}
const build = (name, source) => {
	const file = path.join(temporary, name + exe);
	execFileSync('go', ['build', '-o', file, source], { cwd: root, stdio: 'inherit' });
	return file;
};

let engine =
	process.env.MUSE_ENGINE ?? path.join(root, 'engine', 'build', 'release', `muse-engine${exe}`);
if (!fs.existsSync(engine)) {
	engine = '';
}
if (engine) {
	// A copy, because one test moves it away. Its other files must be beside it.
	const folder = path.join(temporary, 'engine');
	fs.mkdirSync(folder);
	for (const name of fs.readdirSync(path.dirname(engine))) {
		if (name === path.basename(engine) || /\.(?:dll|so|dylib)[.\d]*$/.test(name)) {
			fs.copyFileSync(path.join(path.dirname(engine), name), path.join(folder, name));
		}
	}
	engine = path.join(folder, path.basename(engine));
}
const drawing =
	process.env.MUSE_VEROVIO ?? path.join(root, 'engine', 'build', 'release', `verovio${exe}`);

try {
	const settings = path.join(temporary, 'data', 'User');
	fs.mkdirSync(settings, { recursive: true });
	const muse = build('muse', './cmd/muse');
	const plain = {
		'telemetry.telemetryLevel': 'off',
		'update.mode': 'none',
		'workbench.startupEditor': 'none',
		'chat.disableAIFeatures': true,
	};
	fs.writeFileSync(
		path.join(settings, 'settings.json'),
		JSON.stringify({ ...plain, 'muse.path': muse })
	);
	fs.cpSync(path.join(root, 'examples'), path.join(temporary, 'examples'), { recursive: true });
	await runTests({
		vscodeExecutablePath: process.env.MUSE_VSCODE,
		extensionDevelopmentPath: extension,
		extensionTestsPath: path.join(here, 'inside.cjs'),
		extensionTestsEnv: {
			MUSE_TEST_EXAMPLES: path.join(temporary, 'examples'),
			MUSE_ENGINE: engine,
			MUSE_VEROVIO: drawing,
			MUSE_SILENT: '1',
			MUSE_SOUNDS: path.join(temporary, 'sounds'),
			MUSE_TEST_FAKE: build('fake-muse', './editors/vscode/tests/fake-muse'),
		},
		launchArgs: [
			'--disable-extensions',
			'--disable-workspace-trust',
			`--user-data-dir=${path.join(temporary, 'data')}`,
			`--extensions-dir=${path.join(temporary, 'extensions')}`,
		],
	});
} catch (error) {
	console.error(error);
	process.exitCode = 1;
} finally {
	try {
		fs.rmSync(temporary, { recursive: true, force: true, maxRetries: 20, retryDelay: 250 });
	} catch (error) {
		console.warn(`Could not remove ${temporary}: ${error.message}`);
	}
}

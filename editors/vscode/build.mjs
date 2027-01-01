// Builds the extension into dist. --watch builds again after each change; --package makes
// the .vsix file for this system, with the musica program from bin if it is there.
import { execFileSync } from 'node:child_process';
import fs from 'node:fs';
import path from 'node:path';
import esbuild from 'esbuild';

const options = process.argv.slice(2);
const release = options.includes('--package');
const shared = {
	bundle: true,
	minify: release,
	sourcemap: !release,
	metafile: true,
	logLevel: 'warning',
};
const builds = [
	{
		...shared,
		entryPoints: ['src/extension.ts'],
		outfile: 'dist/extension.js',
		platform: 'node',
		format: 'cjs',
		target: 'node20',
		external: ['vscode'],
		mainFields: ['module', 'main'],
	},
	{
		...shared,
		entryPoints: ['src/view/view.ts', 'src/view/downloads.ts', 'src/view/settings.ts'],
		outdir: 'dist',
		platform: 'browser',
		format: 'iife',
		target: 'es2022',
	},
];

/** Writes the licences of every package that became part of the extension. */
function writeNotices(results) {
	const folders = new Set();
	for (const file of results.flatMap((r) => Object.keys(r.metafile.inputs))) {
		const found = /^(?<folder>.*node_modules\/(?:@[^/]+\/)?[^/]+)\//.exec(file);
		if (found) {
			folders.add(found.groups.folder);
		}
	}
	// Some packages carry a copy of the packages they need, so include those too.
	for (const folder of folders) {
		const { dependencies = {} } = JSON.parse(
			fs.readFileSync(path.join(folder, 'package.json'), 'utf8')
		);
		for (const name of Object.keys(dependencies)) {
			const own = `${folder}/node_modules/${name}`;
			if (fs.existsSync(own)) {
				folders.add(own);
			} else {
				folders.add(`node_modules/${name}`);
			}
		}
	}
	const notices = [...folders].sort().map((folder) => {
		const { name, version, license } = JSON.parse(
			fs.readFileSync(path.join(folder, 'package.json'), 'utf8')
		);
		const file = fs.readdirSync(folder).find((f) => /^licen[cs]e/i.test(f));
		if (!file) {
			throw new Error(`${name} has no licence file`);
		}
		return `${name} ${version} (${license})\n\n${fs.readFileSync(path.join(folder, file), 'utf8').trim()}\n`;
	});
	fs.writeFileSync('dist/THIRD-PARTY.txt', notices.join(`\n${'-'.repeat(72)}\n\n`));
}

if (options.includes('--watch')) {
	for (const b of builds) {
		await (await esbuild.context({ ...b, logLevel: 'info' })).watch();
	}
} else {
	fs.rmSync('dist', { recursive: true, force: true });
	writeNotices(await Promise.all(builds.map((b) => esbuild.build(b))));
}

if (release) {
	const target = [];
	if (fs.existsSync('bin')) {
		target.push('--target', `${process.platform}-${process.arch}`);
	} else {
		console.warn(
			'There is no musica program in bin, so this package has only colours and snippets.'
		);
	}
	const vsce = path.join('node_modules', '@vscode', 'vsce', 'vsce');
	const flags = [
		'package',
		'--no-dependencies',
		'--allow-missing-repository',
		'--out',
		'musica-language.vsix',
	];
	execFileSync(process.execPath, [vsce, ...flags, ...target], { stdio: 'inherit' });
}

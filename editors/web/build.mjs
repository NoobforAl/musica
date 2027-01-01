// Builds the editor of the website into dist/editor of the project. tools/site takes it from there.
import { execFileSync } from 'node:child_process';
import fs from 'node:fs';
import path from 'node:path';
import zlib from 'node:zlib';
import esbuild from 'esbuild';

const root = path.resolve(import.meta.dirname, '..', '..');
const to = path.join(root, 'dist', 'editor');
fs.rmSync(to, { recursive: true, force: true });
fs.mkdirSync(to, { recursive: true });

// Musica, packed, because not every web server packs such files by itself.
const program = path.join(to, 'musica.wasm');
execFileSync('go', ['build', '-trimpath', '-ldflags', '-s -w', '-o', program, './cmd/musica-web'], {
	cwd: root,
	env: { ...process.env, GOOS: 'js', GOARCH: 'wasm' },
	stdio: 'inherit',
});
const packed = zlib.gzipSync(fs.readFileSync(program), { level: 9 });
fs.writeFileSync(`${program}.gz`, packed);
fs.rmSync(program);

const go = execFileSync('go', ['env', 'GOROOT'], { encoding: 'utf8' }).trim();
const { metafile } = await esbuild.build({
	entryPoints: {
		editor: 'src/main.ts',
		musica: 'src/workers/musica.ts',
		paper: 'src/workers/paper.ts',
	},
	outdir: to,
	bundle: true,
	minify: true,
	metafile: true,
	format: 'esm',
	platform: 'browser',
	target: 'es2022',
	logLevel: 'warning',
	define: { MUSICA_SIZE: String(packed.length) },
	alias: { wasm_exec: path.join(go, 'lib', 'wasm', 'wasm_exec.js') },
});

// Unchanged, so that everyone can put another version in its place.
fs.copyFileSync('node_modules/verovio/dist/verovio-module.mjs', path.join(to, 'verovio.mjs'));

// The licences of everything that is in these files.
const about = (folder) => JSON.parse(fs.readFileSync(path.join(folder, 'package.json'), 'utf8'));
const folders = new Set();
for (const file of Object.keys(metafile.inputs)) {
	const found = /^(?<folder>.*node_modules\/(?:@[^/]+\/)?[^/]+)\//.exec(file);
	if (found) {
		folders.add(found.groups.folder);
	}
}
const notices = [...folders].sort().map((folder) => {
	const { name, version, license } = about(folder);
	const file = fs.readdirSync(folder).find((f) => /^licen[cs]e/i.test(f));
	let text = '';
	if (name === 'verovio') {
		text = `The file verovio.mjs is Verovio ${version}, unchanged, under the GNU Lesser General Public License 3.0: https://www.gnu.org/licenses/lgpl-3.0.html\nIts source: https://github.com/rism-digital/verovio/tree/version-${version}`;
	} else if (file) {
		text = fs.readFileSync(path.join(folder, file), 'utf8').trim();
	} else {
		throw new Error(`${name} has no licence file`);
	}
	return `${name} ${version} (${license})\n\n${text}\n`;
});
notices.push(`Go (BSD-3-Clause)\n\n${fs.readFileSync(path.join(go, 'LICENSE'), 'utf8').trim()}\n`);
fs.writeFileSync(path.join(to, 'THIRD-PARTY.txt'), notices.join(`\n${'-'.repeat(72)}\n\n`));

for (const name of fs.readdirSync(to)) {
	const bytes = fs.readFileSync(path.join(to, name));
	const small = zlib.gzipSync(bytes).length;
	process.stdout.write(`${name}: ${(small / 1e6).toFixed(2)} MB to load\n`);
}

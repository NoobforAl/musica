// The small disk that Musica sees in the browser. It holds the texts of the user and nothing else,
// and nobody can write to it from Musica.

type Done = (error: Error | null, result?: unknown) => void;

const encoder = new TextEncoder();
const fileMode = 0o100444;
const folderMode = 0o040555;

function refuse(code: string): Error {
	return Object.assign(new Error(code), { code });
}

/** What the program of Go asks of a disk. */
export class Memory {
	readonly constants = {
		O_WRONLY: 1,
		O_RDWR: 2,
		O_CREAT: 64,
		O_TRUNC: 512,
		O_APPEND: 1024,
		O_EXCL: 128,
		O_DIRECTORY: 65536,
	};
	readonly root: string;
	readonly #files = new Map<string, Uint8Array>();
	readonly #open = new Map<number, { name: string; at: number }>();
	#next = 10;

	constructor(root: string) {
		this.root = root;
		// Everything that changes a disk is refused.
		for (const name of [
			'chmod chown fchmod fchown ftruncate lchown link mkdir readlink rename rmdir symlink truncate',
			'unlink utimes',
		].flatMap((names) => names.split(' '))) {
			Object.assign(this, {
				[name]: (...args: unknown[]) => (args.at(-1) as Done)(refuse('EPERM')),
			});
		}
	}

	/** Changes all texts. The names are inside the root. */
	set(files: Record<string, string>): void {
		this.#files.clear();
		for (const [name, text] of Object.entries(files)) {
			this.#files.set(`${this.root}/${name}`, encoder.encode(text));
		}
	}

	#names(folder: string): string[] | undefined {
		let start = `${folder}/`;
		if (folder === '/') {
			start = '/';
		}
		const names = new Set<string>();
		for (const name of this.#files.keys()) {
			if (name.startsWith(start)) {
				names.add(name.slice(start.length).split('/')[0] ?? '');
			}
		}
		if (names.size > 0 || folder === this.root || folder === '/') {
			return [...names].sort();
		}
		return;
	}

	#about(path: string): { size: number; mode: number } | undefined {
		const file = this.#files.get(path);
		if (file) {
			return { size: file.length, mode: fileMode };
		}
		if (this.#names(path)) {
			return { size: 0, mode: folderMode };
		}
		return;
	}

	stat(path: string, done: Done): void {
		const about = this.#about(clean(path, this.root));
		if (!about) {
			done(refuse('ENOENT'));
			return;
		}
		const zero = {
			dev: 0,
			ino: 0,
			nlink: 1,
			uid: 0,
			gid: 0,
			rdev: 0,
			atimeMs: 0,
			mtimeMs: 0,
			ctimeMs: 0,
		};
		const isDirectory = () => about.mode === folderMode;
		done(null, { ...zero, ...about, blksize: 4096, blocks: 1, isDirectory });
	}

	lstat(path: string, done: Done): void {
		this.stat(path, done);
	}

	fstat(fd: number, done: Done): void {
		this.stat(this.#open.get(fd)?.name ?? '/nowhere', done);
	}

	open(path: string, flags: number, _mode: number, done: Done): void {
		const name = clean(path, this.root);
		const changes = this.constants;
		if ((flags & (changes.O_WRONLY | changes.O_RDWR | changes.O_CREAT | changes.O_TRUNC)) > 0) {
			done(refuse('EPERM'));
		} else if (this.#about(name)) {
			this.#next++;
			this.#open.set(this.#next, { name, at: 0 });
			done(null, this.#next);
		} else {
			done(refuse('ENOENT'));
		}
	}

	close(fd: number, done: Done): void {
		this.#open.delete(fd);
		done(null);
	}

	readdir(path: string, done: Done): void {
		const names = this.#names(clean(path, this.root));
		if (names) {
			done(null, names);
		} else {
			done(refuse('ENOTDIR'));
		}
	}

	read(
		fd: number,
		into: Uint8Array,
		offset: number,
		length: number,
		position: number | null | undefined,
		done: Done
	): void {
		const opened = this.#open.get(fd);
		const file = this.#files.get(opened?.name ?? '');
		if (!opened || !file) {
			done(refuse('EISDIR'));
			return;
		}
		const from = position ?? opened.at;
		const part = file.subarray(from, from + length);
		if (position === null || position === undefined) {
			opened.at += part.length;
		}
		into.set(part, offset);
		done(null, part.length);
	}

	fsync(_fd: number, done: Done): void {
		done(null);
	}

	/** Only what Musica says about itself comes here. */
	writeSync(_fd: number, bytes: Uint8Array): number {
		this.said(new TextDecoder().decode(bytes));
		return bytes.length;
	}

	write(
		fd: number,
		bytes: Uint8Array,
		offset: number,
		length: number,
		_position: number | null,
		done: Done
	): void {
		done(null, this.writeSync(fd, bytes.subarray(offset, offset + length)));
	}

	/** Hears what Musica says about itself. */
	said: (text: string) => void = () => undefined;
}

/** Makes a path whole, and takes . and .. out of it. */
export function clean(path: string, root: string): string {
	let whole = path;
	if (!path.startsWith('/')) {
		whole = `${root}/${path}`;
	}
	const out: string[] = [];
	for (const part of whole.split('/')) {
		if (part === '..') {
			out.pop();
		} else if (part && part !== '.') {
			out.push(part);
		}
	}
	return `/${out.join('/')}`;
}

// The files of the user. They stay in this browser and are sent nowhere.

const key = 'musica-files';

/** The most letters of one file. The music of a whole symphony is smaller. */
export const largest = 500_000;

export interface Kept {
	files: Record<string, string>;
	open: string;
}

export function read(storage: Pick<Storage, 'getItem'>): Kept | undefined {
	try {
		const kept = JSON.parse(storage.getItem(key) ?? 'null') as Kept | null;
		const files: Record<string, string> = {};
		for (const [name, text] of Object.entries(kept?.files ?? {})) {
			if (goodName(name) && typeof text === 'string') {
				files[name] = text;
			}
		}
		const [first] = Object.keys(files);
		if (!kept || first === undefined) {
			return;
		}
		if (files[kept.open] === undefined) {
			return { files, open: first };
		}
		return { files, open: kept.open };
	} catch {
		return;
	}
}

/** Keeps everything. It gives false if the browser has no room or does not allow it. */
export function keep(storage: Pick<Storage, 'setItem'>, kept: Kept): boolean {
	try {
		storage.setItem(key, JSON.stringify(kept));
		return true;
	} catch {
		return false;
	}
}

/** A name with folders, such as ideas/melody.muse. */
export function goodName(name: string): boolean {
	return (
		name.length < 120 &&
		name.endsWith('.muse') &&
		name.split('/').every((part) => /^[\p{L}\p{N}_-][\p{L}\p{N} ._-]*$/u.test(part))
	);
}

/** What someone typed as the name of a file, or undefined if it cannot be one. */
export function toName(typed: string): string | undefined {
	let name = typed.trim();
	if (name && !name.endsWith('.muse')) {
		name = `${name}.muse`;
	}
	if (goodName(name)) {
		return name;
	}
	return;
}

/** A name that is still free: song.muse, song-2.muse and so on. */
export function freeName(files: Record<string, string>, wish: string): string {
	const stem = wish.replace(/\.muse$/, '');
	let name = `${stem}.muse`;
	for (let i = 2; files[name] !== undefined; i++) {
		name = `${stem}-${i}.muse`;
	}
	return name;
}

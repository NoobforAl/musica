// What this extension and `muse lsp` say to each other beyond the standard protocol.
// Keep it the same as "What the server must offer" in docs/phase8-vscode-plan.md.

import type { Music } from './result/music.ts';

/** Asks for the compiled music of an open file, including changes that are not saved. */
export const musicRequest = 'muse/music';

export interface MusicParams {
	textDocument: { uri: string };
}

export interface MusicResult {
	/** The same JSON as `muse ir`, or null if there are mistakes. */
	music: Music | null;
}

/** The server lists its additions here, in `capabilities.experimental`. */
export interface MuseCapabilities {
	museMusic?: boolean;
}

// Finds the muse program and asks for its version.

import { execFile } from 'node:child_process';
import * as fs from 'node:fs';
import * as path from 'node:path';
import * as vscode from 'vscode';

export interface Program {
	command: string;
	version: string;
}

interface Output {
	/** Null if the program did not start or was stopped. */
	code: number | null;
	stdout: string;
	stderr: string;
}

/** Runs muse and waits for the end. It never throws. */
function run(command: string, args: string[]): Promise<Output> {
	return new Promise((resolve) => {
		const options = { timeout: 20_000, windowsHide: true };
		try {
			execFile(command, args, options, (error, stdout, stderr) => {
				if (!error) {
					resolve({ code: 0, stdout, stderr });
				} else if (typeof error.code === 'number') {
					resolve({ code: error.code, stdout, stderr });
				} else {
					resolve({ code: null, stdout, stderr: `${stderr}${error.message}` });
				}
			});
		} catch (error) {
			resolve({ code: null, stdout: '', stderr: String(error) });
		}
	});
}

/** Returns the program, or a sentence for the user about what is wrong. */
export async function findProgram(context: vscode.ExtensionContext): Promise<Program | string> {
	// In a folder that is not trusted, VS Code leaves out a path set by that folder.
	const chosen = vscode.workspace.getConfiguration('muse').get('path', '').trim();
	if (chosen && !path.isAbsolute(chosen)) {
		return `The setting muse.path must be a full path, but it is "${chosen}".`;
	}
	let file = 'muse';
	if (process.platform === 'win32') {
		file = 'muse.exe';
	}
	const command = chosen || context.asAbsolutePath(path.join('bin', file));
	if (!fs.existsSync(command)) {
		if (chosen) {
			return `There is no program at ${chosen}. Correct the setting muse.path, or empty it to use the included one.`;
		}
		return 'This package does not include the muse program. Set muse.path to your own copy.';
	}
	const version = await run(command, ['version']);
	const found = /^muse (?<version>\S+)/.exec(version.stdout)?.groups?.version;
	if (!found) {
		return `${command} did not answer like Muse. ${version.stderr}`.trim();
	}
	return { command, version: found };
}

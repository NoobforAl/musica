// A message about a package that is not here says what to write in a terminal. This leads to the
// page with a button for it.

import * as vscode from 'vscode';

export const missingPackages: vscode.CodeActionProvider = {
	provideCodeActions(_document, _range, { diagnostics }) {
		const about = diagnostics.filter((d) => /musica package (?:add|fetch)/.test(d.message));
		if (about.length === 0) {
			return [];
		}
		const title = 'Open the packages of this piece';
		const action = new vscode.CodeAction(title, vscode.CodeActionKind.QuickFix);
		action.diagnostics = about;
		action.command = { command: 'musica.getInstruments', title, arguments: ['packages'] };
		return [action];
	},
};

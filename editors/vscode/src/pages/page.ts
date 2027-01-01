// One page with forms and buttons in a tab of its own, such as Musica: Downloads.

import { randomBytes } from 'node:crypto';
import * as vscode from 'vscode';

interface Setup {
	/** musica.downloads */
	id: string;
	title: string;
	/** The script in dist. */
	script: string;
	/** What is on the page before the script starts. */
	body: string;
}

export class Page<To, From> implements vscode.Disposable {
	readonly #extension: vscode.Uri;
	readonly #setup: Setup;
	#panel: vscode.WebviewPanel | undefined;
	readonly #heard = new vscode.EventEmitter<From>();
	readonly onMessage = this.#heard.event;

	constructor(extension: vscode.Uri, setup: Setup) {
		this.#extension = extension;
		this.#setup = setup;
	}

	get open(): boolean {
		return this.#panel !== undefined;
	}

	show(): void {
		if (this.#panel) {
			this.#panel.reveal();
			return;
		}
		const files = ['dist', 'media'].map((f) => vscode.Uri.joinPath(this.#extension, f));
		const panel = vscode.window.createWebviewPanel(
			this.#setup.id,
			this.#setup.title,
			vscode.ViewColumn.Active,
			{ enableScripts: true, localResourceRoots: files }
		);
		this.#panel = panel;
		panel.iconPath = vscode.Uri.joinPath(this.#extension, 'images', 'icon.png');
		panel.onDidDispose(() => {
			this.#panel = undefined;
		});
		panel.webview.onDidReceiveMessage((m: From) => this.#heard.fire(m));
		panel.webview.html = this.#html(panel.webview);
	}

	send(message: To): void {
		void this.#panel?.webview.postMessage(message);
	}

	#html(webview: vscode.Webview): string {
		const url = (...parts: string[]) =>
			webview.asWebviewUri(vscode.Uri.joinPath(this.#extension, ...parts));
		const nonce = randomBytes(16).toString('base64');
		const styles = ['base.css', 'page.css'].map(
			(f) => `<link rel="stylesheet" href="${url('media', f)}">`
		);
		return `<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width">
<meta http-equiv="Content-Security-Policy" content="default-src 'none'; style-src ${webview.cspSource}; script-src 'nonce-${nonce}'">
${styles.join('\n')}
<title>${this.#setup.title}</title>
</head>
<body class="page">
${this.#setup.body}
<script nonce="${nonce}" src="${url('dist', this.#setup.script)}"></script>
</body>
</html>`;
	}

	dispose(): void {
		this.#panel?.dispose();
		this.#heard.dispose();
	}
}

// Long work with files, one after the other: two downloads at the same time would only make each
// other slow, and nothing may be deleted while it is downloaded.

import * as vscode from 'vscode';
import type { Job } from './pages/messages.ts';
import type { Server } from './server.ts';

interface Waiting extends Job {
	stop: vscode.CancellationTokenSource;
}

/** The answer of the server for something that the user stopped. */
export const cancelled = -32800;

export class Queue implements vscode.Disposable {
	readonly #jobs: Waiting[] = [];
	readonly #changed = new vscode.EventEmitter<void>();
	readonly onDidChange = this.#changed.event;
	readonly #news: vscode.Disposable;
	#last: Promise<unknown> = Promise.resolve();
	#id = 0;

	constructor(server: Server) {
		this.#news = server.onDownload(({ instrument, percent }) => {
			const job = this.#jobs.find((j) => j.running);
			if (job) {
				job.percent = percent;
				job.part = instrument;
				this.#changed.fire();
			}
		});
	}

	get jobs(): Job[] {
		return this.#jobs.map(({ stop: _, ...job }) => job);
	}

	/** Does the work when everything before it has ended. cancel is another way to stop it. */
	run<T>(
		title: string,
		work: (cancel: vscode.CancellationToken) => Promise<T>,
		cancel?: vscode.CancellationToken
	): Promise<T> {
		const stop = new vscode.CancellationTokenSource();
		cancel?.onCancellationRequested(() => stop.cancel());
		const job: Waiting = { id: ++this.#id, title, running: false, stop };
		this.#jobs.push(job);
		this.#changed.fire();
		const done = this.#last.then(async () => {
			try {
				if (stop.token.isCancellationRequested) {
					throw Object.assign(new Error('stopped'), { code: cancelled });
				}
				job.running = true;
				this.#changed.fire();
				return await work(stop.token);
			} finally {
				this.#jobs.splice(this.#jobs.indexOf(job), 1);
				stop.dispose();
				this.#changed.fire();
			}
		});
		this.#last = done.catch(() => undefined);
		return done;
	}

	stop(id: number): void {
		this.#jobs.find((j) => j.id === id)?.stop.cancel();
	}

	dispose(): void {
		for (const { stop } of this.#jobs) {
			stop.cancel();
		}
		this.#news.dispose();
		this.#changed.dispose();
	}
}

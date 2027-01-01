// What the pages and the extension say to each other.

import type { Model, Package, RecordedList } from '../protocol.ts';

/** Something long that is being done, or waits for its turn. */
export interface Job {
	id: number;
	title: string;
	/** Its turn has come. */
	running: boolean;
	/** From 0 to 100, as soon as something arrives. */
	percent?: number;
	/** What is downloaded now. */
	part?: string;
}

export type Tab = 'instruments' | 'models' | 'packages';

export interface DownloadsState {
	sounds?: RecordedList;
	models: Model[];
	/** The name of the piece that the packages belong to. */
	piece?: string;
	/** What the piece needs and is not here, such as 61 MB. */
	needs?: { instruments: string; size: string };
	packages: Package[];
	/** Why there are no packages to see. */
	noPackages?: string;
	/** The user trusts this folder. */
	trusted: boolean;
	/** What happened last. */
	news?: string;
}

export type ToDownloads =
	| { type: 'state'; state: DownloadsState }
	| { type: 'jobs'; jobs: Job[] }
	| { type: 'tab'; tab: Tab };

export type FromDownloads =
	| { type: 'ready' }
	| { type: 'get'; name: string; large: boolean }
	| { type: 'remove'; name: string }
	| { type: 'needed' | 'update' | 'clean' | 'choose' | 'fetch' | 'compare' }
	| { type: 'getModel' | 'removeModel' | 'newer' | 'removePackage'; name: string }
	| { type: 'add'; what: string }
	| { type: 'use'; use: string }
	| { type: 'stop'; id: number };

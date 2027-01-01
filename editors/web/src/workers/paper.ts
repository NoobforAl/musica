// Verovio draws the sheet music, beside the page. It stays a file of its own, as its licence asks.

import type { VerovioModule, VerovioOptions } from 'verovio';
import { VerovioToolkit } from 'verovio/esm';
import type { FromPaper, ToPaper } from '../messages.ts';

const send = (message: FromPaper) => postMessage(message);

// The same as in internal/engrave, for a picture in a page.
const options: VerovioOptions = {
	inputFrom: 'musicxml',
	breaksNoWidow: true,
	header: 'none',
	footer: 'none',
	svgViewBox: true,
	svgRemoveXlink: true,
	svgFormatRaw: true,
	adjustPageHeight: true,
	pageHeight: 60000,
	pageMarginLeft: 20,
	pageMarginRight: 20,
	pageMarginTop: 20,
	pageMarginBottom: 20,
};

async function begin(): Promise<VerovioToolkit> {
	const url = new URL('verovio.mjs', import.meta.url).href;
	const { default: create } = (await import(url)) as { default: () => Promise<VerovioModule> };
	return new VerovioToolkit(await create());
}

const toolkit = begin();
toolkit.then(
	() => send({ type: 'ready' }),
	(error: unknown) => send({ type: 'broken', problem: String(error) })
);

addEventListener('message', async ({ data }: MessageEvent<ToPaper>) => {
	try {
		const verovio = await toolkit;
		const pages: string[] = [];
		for (const [i, sheet] of data.sheets.entries()) {
			verovio.setOptions({ ...options, pageWidth: data.width, xmlIdSeed: i + 1 });
			if (!verovio.loadData(sheet)) {
				throw new Error(verovio.getLog());
			}
			for (let page = 1; page <= verovio.getPageCount(); page++) {
				pages.push(verovio.renderToSVG(page));
			}
		}
		send({ type: 'drawn', id: data.id, pages });
	} catch (error) {
		send({ type: 'drawn', id: data.id, pages: [], problem: String(error) });
	}
});

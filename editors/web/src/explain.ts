// Shows the explanations of Musica. They have simple Markdown: code, `words` and **strong words**.
// Everything becomes text, never HTML, because names from a shared piece can be in them.

export interface Piece {
	kind: 'text' | 'word' | 'strong' | 'code';
	text: string;
}

/** Cuts an explanation into paragraphs of pieces. */
export function cut(markdown: string): Piece[][] {
	const out: Piece[][] = [];
	for (const [i, part] of markdown.split(/^```.*$/m).entries()) {
		if (i % 2 === 1) {
			out.push([{ kind: 'code', text: part.replace(/^\n|\n$/g, '') }]);
			continue;
		}
		for (const paragraph of part.split(/\n{2,}/)) {
			const pieces = paragraph
				.trim()
				.split(/(?<=^|[^`])(?=`[^`]+`)|(?<=`[^`]+`)(?=[^`]|$)|(?=\*\*[^*]+\*\*)|(?<=\*\*[^*]+\*\*)/)
				.filter(Boolean)
				.map(named);
			if (pieces.length > 0) {
				out.push(pieces);
			}
		}
	}
	return out;
}

function named(text: string): Piece {
	if (text.length > 2 && text.startsWith('`')) {
		return { kind: 'word', text: text.slice(1, -1) };
	}
	if (text.length > 4 && text.startsWith('**')) {
		return { kind: 'strong', text: text.slice(2, -2) };
	}
	// Musica puts a \ before signs that Markdown would use.
	return { kind: 'text', text: text.replace(/\\(?=[!-/:-@[-`{-~])/g, '') };
}

const tags = { word: 'code', strong: 'strong', code: 'pre', text: 'span' } as const;

export function rich(markdown: string): HTMLElement {
	const out = document.createElement('div');
	for (const pieces of cut(markdown)) {
		const elements = pieces.map(({ kind, text }) => {
			const element = document.createElement(tags[kind]);
			element.textContent = text;
			return element;
		});
		if (pieces[0]?.kind === 'code') {
			out.append(...elements);
		} else {
			const p = document.createElement('p');
			p.append(...elements);
			out.append(p);
		}
	}
	return out;
}

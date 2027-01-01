// Makes parts of a page. Texts are only ever set as text, because names come from strangers.

export function make<K extends keyof HTMLElementTagNameMap>(
	tag: K,
	name = '',
	...children: (Node | string)[]
): HTMLElementTagNameMap[K] {
	const made = document.createElement(tag);
	if (name) {
		made.className = name;
	}
	made.append(...children);
	return made;
}

/** A button that can have the focus again after the page was drawn again. */
export function button(
	key: string,
	text: string,
	press: () => void,
	{ main = false, title = '', off = false } = {}
): HTMLButtonElement {
	const made = make('button', '', text);
	made.classList.toggle('main', main);
	made.dataset.key = key;
	made.title = title;
	made.disabled = off;
	made.addEventListener('click', press);
	return made;
}

/** A link to a page on the internet. Any other address stays text. */
export function link(text: string, address: string): Node {
	if (!address.startsWith('https://')) {
		return document.createTextNode(text);
	}
	const made = make('a', '', text);
	made.href = address;
	made.title = address;
	return made;
}

/** Puts new content in place of the old, and keeps the focus where it was. */
export function redraw(place: HTMLElement, ...content: (Node | string)[]): void {
	const active = document.activeElement;
	let key: string | undefined;
	if (active instanceof HTMLElement && place.contains(active)) {
		({ key } = active.dataset);
	}
	place.replaceChildren(...content);
	if (key) {
		place.querySelector<HTMLElement>(`[data-key="${CSS.escape(key)}"]`)?.focus();
	}
}

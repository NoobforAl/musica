// The bar beside a note on the paper that was clicked.

import type { ChosenNote, FromPage } from '../result/messages.ts';
import { button } from './make.ts';

/** A printed note, with the place of its text. */
export interface Printed {
	g: SVGGElement;
	from: number;
	measure: number;
}

const gap = 10;

export class ChangeBar {
	readonly #bar = document.getElementById('change') as HTMLElement;
	readonly #send: (message: FromPage) => void;
	/** Which of the printed notes with the same text in the same measure it is. */
	#nth = 0;
	#note: SVGGElement | undefined;
	/** The edges of the free room, from above and from below. */
	readonly #room: () => [number, number];

	constructor(send: (message: FromPage) => void, room: () => [number, number]) {
		this.#send = send;
		this.#room = room;
		for (const b of this.#bar.querySelectorAll<HTMLButtonElement>('[data-change]')) {
			b.addEventListener('click', () => send({ type: 'change', action: b.dataset.change ?? '' }));
		}
		this.#bar.querySelector('#unchoose')?.addEventListener('click', () => this.#close());
		window.addEventListener('keydown', (e) => {
			if (e.key === 'Escape' && !this.#bar.hidden) {
				this.#close();
			}
		});
		window.addEventListener('resize', () => this.place());
	}

	#close(): void {
		this.show(undefined, []);
		this.#send({ type: 'unchoose' });
	}

	/** Remembers which note it is, before the answer comes. */
	click(clicked: Printed, printed: Printed[]): void {
		this.#nth = alike(printed, clicked).indexOf(clicked);
	}

	show(chosen: ChosenNote | undefined, printed: Printed[], problem = ''): void {
		for (const g of document.querySelectorAll('.note.chosen')) {
			g.classList.remove('chosen');
		}
		this.#note = undefined;
		if (chosen) {
			const found = alike(printed, chosen);
			this.#note = (found[this.#nth] ?? found[0])?.g;
		}
		this.#bar.hidden = !this.#note;
		if (!chosen || !this.#note) {
			return;
		}
		// The notes of a chord change together.
		const chord = this.#note.closest('.chord')?.querySelectorAll('.note') ?? [this.#note];
		for (const g of chord) {
			g.classList.add('chosen');
		}
		const { title, hint, pitch, loud, marks, rest } = chosen.note;
		const can: Record<string, boolean> = { pitch: !pitch, loud: Boolean(loud), rest };
		for (const b of this.#bar.querySelectorAll<HTMLButtonElement>('[data-change]')) {
			b.disabled = can[b.dataset.needs ?? ''] === false;
		}
		(this.#bar.querySelector('b') as HTMLElement).textContent = title;
		(this.#bar.querySelector('#loud') as HTMLElement).textContent = loud;
		const why = this.#bar.querySelector('.why') as HTMLElement;
		why.textContent = problem || [pitch, hint].filter(Boolean).join(' ');
		why.hidden = !why.textContent;
		const list = this.#bar.querySelector('#marks') as HTMLElement;
		const focused = (document.activeElement as HTMLElement | null)?.dataset.key;
		list.replaceChildren(
			...marks.map(({ mark, on }) => {
				const made = button(mark, mark, () => this.#send({ type: 'change', action: mark }));
				made.setAttribute('aria-pressed', String(on));
				return made;
			})
		);
		if (focused) {
			list.querySelector<HTMLElement>(`[data-key="${CSS.escape(focused)}"]`)?.focus();
		}
		this.place();
	}

	/** Puts the bar below the note, or above it if there is no room. */
	place(): void {
		if (!this.#note || this.#bar.hidden) {
			return;
		}
		const note = this.#note.getBoundingClientRect();
		const { offsetWidth: width, offsetHeight: height } = this.#bar;
		const [ceiling, floor] = this.#room();
		let top = note.bottom + gap;
		if (top + height > floor && note.top - gap - height > ceiling) {
			top = note.top - gap - height;
		}
		const middle = note.left + note.width / 2 - width / 2;
		const left = Math.max(
			gap,
			Math.min(middle, document.documentElement.clientWidth - width - gap)
		);
		this.#bar.style.top = `${top + window.scrollY}px`;
		this.#bar.style.left = `${left + window.scrollX}px`;
	}
}

function alike<T extends Printed>(printed: T[], { from, measure }: Omit<Printed, 'g'>): T[] {
	return printed.filter((n) => n.from === from && n.measure === measure);
}

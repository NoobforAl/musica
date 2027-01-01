// Everything here only adds to pages that can be read without it.

const dark = matchMedia('(prefers-color-scheme: dark)');
const calm = matchMedia('(prefers-reduced-motion: reduce)');
const byId = (id) => document.getElementById(id);

// Light and dark

const label = (button, words) => {
	button.querySelector('span').textContent = words;
};
const theme = byId('theme');
const isDark = () => (document.documentElement.dataset.theme ?? (dark.matches ? 'dark' : 'light')) === 'dark';
const nameTheme = () => {
	label(theme, isDark() ? 'Light' : 'Dark');
	theme.setAttribute('aria-label', isDark() ? 'Use light colours' : 'Use dark colours');
};
theme.hidden = false;
nameTheme();
dark.addEventListener('change', nameTheme);
theme.addEventListener('click', () => {
	const next = isDark() ? 'light' : 'dark';
	document.documentElement.dataset.theme = next;
	try {
		localStorage.setItem('musica-theme', next);
	} catch {
		// It is used for this page only.
	}
	nameTheme();
});

// How loud the music is heard, the same on all pages

const volume = { percent: 50, muted: false };
try {
	const kept = Number.parseInt(localStorage.getItem('musica-volume') ?? '50', 10);
	volume.percent = kept >= 0 && kept <= 100 ? kept : 50;
} catch {
	// Without storage, it begins at half.
}

function loudness(live, audio) {
	const slider = live.querySelector('.loud');
	const mute = live.querySelector('.mute');
	const use = () => {
		const off = volume.muted || volume.percent === 0;
		// Ears hear half of the wave as only a little softer, so the slider moves in a curve.
		audio.volume = (volume.percent / 100) ** 2;
		audio.muted = off;
		slider.value = String(volume.percent);
		mute.setAttribute('aria-pressed', String(off));
		mute.setAttribute('aria-label', off ? 'Sound on' : 'Sound off');
	};
	slider.addEventListener('input', () => {
		volume.percent = Number(slider.value);
		volume.muted = false;
		try {
			localStorage.setItem('musica-volume', slider.value);
		} catch {
			// It is used for this page only.
		}
		use();
	});
	mute.addEventListener('click', () => {
		if (volume.percent === 0) {
			volume.percent = 50; // else the button would seem to do nothing
			volume.muted = false;
		} else {
			volume.muted = !volume.muted;
		}
		use();
	});
	use();
}

// Music: the word and the printed note light up while they sound

let stopOther = () => {};

function start(live) {
	const audio = live.querySelector('audio:not(noscript audio)');
	const play = live.querySelector('.play');
	const where = live.querySelector('.where');
	const time = live.querySelector('.time');
	const text = live.querySelector('.score-text');
	const paper = live.querySelector('.paper');
	const length = Number(where.max);
	const words = [...text.querySelectorAll('[data-at]')].map((e) => ({ e, at: Number(e.dataset.at) }));
	const notes = JSON.parse(live.querySelector('script').textContent).map((n) => ({
		...n,
		marked: [
			...words.filter((w) => w.at >= n.from && w.at < n.to).map((w) => w.e),
			...(n.keys ?? []).map((key) => document.querySelector(`.keys [data-key="${key}"]`)).filter(Boolean),
			...(n.paper ?? []).map((id) => paper.querySelector(`[id="${id}"]`)).filter(Boolean),
		],
	}));
	live.querySelector('.bar').hidden = false;
	loudness(live, audio);
	live.classList.add('ready');

	let lit = new Set();
	const clock = (s) => `${Math.floor(s / 60)}:${String(Math.floor(s % 60)).padStart(2, '0')}`;

	// Moves a panel only if what sounds cannot be seen in it.
	const follow = (panel, element) => {
		const box = panel.getBoundingClientRect();
		const at = element.getBoundingClientRect();
		if (at.top < box.top + 8 || at.bottom > box.bottom - 8) {
			panel.scrollBy({ top: at.top - box.top - box.height / 3, behavior: calm.matches ? 'auto' : 'smooth' });
		}
		if (at.left < box.left || at.right > box.right) {
			panel.scrollBy({ left: at.left - box.left - box.width / 4 });
		}
	};

	const show = (now, moving) => {
		const next = new Set();
		for (const n of notes) {
			if (n.at <= now && now < n.until) {
				for (const e of n.marked) {
					next.add(e);
				}
			}
		}
		const fresh = [...next].filter((e) => !lit.has(e));
		for (const e of lit) {
			if (!next.has(e)) {
				e.classList.remove('sounds');
			}
		}
		for (const e of fresh) {
			e.classList.add('sounds');
		}
		lit = next;
		if (moving) {
			for (const panel of [text, paper]) {
				const first = fresh.find((e) => panel.contains(e));
				if (first) {
					follow(panel, first);
				}
			}
		}
		where.value = String(now);
		where.setAttribute('aria-valuetext', `${clock(now)} of ${clock(length)}`);
		time.textContent = `${clock(now)} of ${clock(length)}`;
	};

	const step = () => {
		if (!audio.paused) {
			show(audio.currentTime, true);
			requestAnimationFrame(step);
		}
	};
	const begin = () => {
		stopOther();
		stopOther = () => audio.pause();
		audio.play().catch(() => {
			time.textContent = 'The sound did not load. Check your connection, and press Play again.';
		});
	};
	audio.addEventListener('play', () => {
		label(play, 'Pause');
		live.classList.add('playing');
		requestAnimationFrame(step);
	});
	audio.addEventListener('pause', () => {
		label(play, 'Play');
		live.classList.remove('playing');
	});
	audio.addEventListener('ended', () => {
		audio.currentTime = 0;
		show(0, false);
		for (const e of lit) {
			e.classList.remove('sounds');
		}
		lit = new Set();
	});
	play.addEventListener('click', () => (audio.paused ? begin() : audio.pause()));
	where.addEventListener('input', () => {
		audio.currentTime = Number(where.value);
		show(audio.currentTime, true);
	});
	const jump = (event) => {
		if (String(getSelection())) {
			return; // somebody copies the text
		}
		const n = notes.find((x) => x.marked.some((e) => e.contains(event.target)));
		if (n) {
			audio.currentTime = n.at;
			begin();
		}
	};
	text.addEventListener('click', jump);
	paper.addEventListener('click', jump);
}

for (const live of document.querySelectorAll('.live')) {
	start(live);
}

// Copy buttons

for (const pre of document.querySelectorAll('pre.music, pre.plain')) {
	const frame = document.createElement('div');
	frame.className = 'code';
	pre.replaceWith(frame);
	const copy = document.createElement('button');
	copy.type = 'button';
	copy.className = 'copy';
	copy.innerHTML = '<svg class="icon" aria-hidden="true"><use href="#i-copy"/></svg><span>Copy</span>';
	const sign = copy.querySelector('use');
	copy.addEventListener('click', async () => {
		try {
			await navigator.clipboard.writeText(pre.textContent);
			label(copy, 'Copied');
			sign.setAttribute('href', '#i-check');
		} catch {
			getSelection().selectAllChildren(pre);
			label(copy, 'Selected');
		}
		setTimeout(() => {
			label(copy, 'Copy');
			sign.setAttribute('href', '#i-copy');
		}, 1600);
	});
	frame.append(pre, copy);
	// A whole piece can also be changed in the editor. The text is in the link.
	if (pre.matches('.music') && !pre.matches('.score-text') && /^\s*composition /m.test(pre.textContent)) {
		const change = document.createElement('a');
		change.className = 'change';
		change.href = `${document.body.dataset.base}editor.html#text=${encodeURIComponent(pre.textContent)}`;
		change.textContent = 'Try it';
		frame.append(change);
	}
}

// Words and mistakes: show only some

const filter = byId('filter');
if (filter) {
	const entries = [...document.querySelectorAll('.entry')].map((e) => ({
		e,
		name: `${e.id} ${e.querySelector('h3').textContent}`.toLowerCase(),
		text: e.textContent.toLowerCase(),
	}));
	filter.closest('.filter').hidden = false;
	const sift = () => {
		const wish = filter.value.trim().toLowerCase();
		const named = entries.filter((x) => x.name.includes(wish));
		const shown = new Set((named.length ? named : entries.filter((x) => x.text.includes(wish))).map((x) => x.e));
		for (const { e } of entries) {
			e.hidden = !shown.has(e);
		}
		for (const group of document.querySelectorAll('.group')) {
			group.hidden = !group.querySelector('.entry:not([hidden])');
		}
		byId('count').textContent = wish ? `${shown.size} found` : '';
	};
	filter.addEventListener('input', sift);
	// A link to an entry must work, also while only some are shown.
	addEventListener('hashchange', () => {
		const to = byId(decodeURIComponent(location.hash.slice(1)));
		if (to?.hidden || to?.closest('[hidden]')) {
			filter.value = '';
			sift();
			to.scrollIntoView();
		}
	});
}

// Search

const find = byId('find');
const search = byId('search');
const query = byId('query');
const results = byId('results');
const base = document.body.dataset.base;
let index;

function list() {
	const wish = query.value.trim().toLowerCase();
	const score = (x) => {
		const title = x.t.toLowerCase();
		if (title === wish || title.split(', ').includes(wish)) {
			return 0;
		}
		if (title.startsWith(wish)) {
			return 1;
		}
		if (title.includes(wish)) {
			return 2;
		}
		return x.m?.toLowerCase().includes(wish) ? 3 : 9;
	};
	const hits = wish && index
		? index.map((x) => ({ x, s: score(x) })).filter((h) => h.s < 9).sort((a, b) => a.s - b.s).slice(0, 20)
		: [];
	results.replaceChildren(
		...hits.map(({ x }) => {
			const item = document.createElement('li');
			const link = document.createElement('a');
			link.href = base + x.u;
			link.textContent = x.t;
			link.addEventListener('click', () => search.close());
			const kind = document.createElement('span');
			kind.textContent = x.m ? `${x.k}: ${x.m}` : x.k;
			item.append(link, kind);
			return item;
		})
	);
	byId('none').hidden = !wish || !index || hits.length > 0;
}

function openSearch() {
	search.showModal();
	query.select();
	if (!index) {
		const load = document.createElement('script');
		load.src = `${base}search.js`;
		load.addEventListener('load', () => {
			index = window.musicaIndex;
			list();
		});
		document.head.append(load);
	}
}
find.hidden = false;
find.addEventListener('click', openSearch);
query.addEventListener('input', list);
query.addEventListener('keydown', (event) => {
	if (event.key === 'Enter') {
		event.preventDefault();
		results.querySelector('a')?.click();
	}
});
addEventListener('keydown', (event) => {
	if (event.key === '/' && !event.ctrlKey && !event.metaKey && !event.altKey && !event.target.closest('input, textarea, [contenteditable]') && !search.open) {
		event.preventDefault();
		openSearch();
	}
});

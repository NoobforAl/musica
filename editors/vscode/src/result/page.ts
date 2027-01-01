// The page in the result panel, without the music. Small drawings are part of it, so they need
// no font and take the colour of the text.

const icon = (paths: string) =>
	`<svg class="icon" viewBox="0 0 16 16" aria-hidden="true">${paths}</svg>`;

const icons = {
	play: icon(
		'<path class="solid" d="M4.5 2.8v10.4a.5.5 0 0 0 .77.42l8-5.2a.5.5 0 0 0 0-.84l-8-5.2a.5.5 0 0 0-.77.42Z"/>'
	),
	stop: icon('<rect class="solid" x="3.5" y="3.5" width="9" height="9" rx="1.5"/>'),
	backward: icon('<path d="M7.5 4 3.5 8l4 4M12.5 4l-4 4 4 4"/>'),
	forward: icon('<path d="M8.5 4l4 4-4 4M3.5 4l4 4-4 4"/>'),
	sound: icon(
		'<path class="solid" d="M2.5 6v4H5l3.5 3V3L5 6Z"/><g class="on"><path d="M10.5 6a2.8 2.8 0 0 1 0 4M12.3 4.2a5.4 5.4 0 0 1 0 7.6"/></g><path class="off" d="m10.8 6.2 3.6 3.6M14.4 6.2l-3.6 3.6"/>'
	),
	code: icon('<path d="m5.5 4.5-3.5 3.5 3.5 3.5M10.5 4.5l3.5 3.5-3.5 3.5"/>'),
	both: icon('<rect x="2" y="3" width="12" height="10" rx="1.5"/><path d="M8 3v10"/>'),
	paper: icon(
		'<path d="M9 2H4.5A1.5 1.5 0 0 0 3 3.5v9A1.5 1.5 0 0 0 4.5 14h7a1.5 1.5 0 0 0 1.5-1.5V6L9 2Z"/><path d="M8.5 11V6.5l2 1"/><circle class="solid" cx="7.3" cy="11" r="1.2"/>'
	),
	smaller: icon('<path d="M3.5 8h9"/>'),
	larger: icon('<path d="M8 3.5v9M3.5 8h9"/>'),
	export: icon(
		'<path d="M8 10V2.5M5 5.5l3-3 3 3M3 9.5v2A1.5 1.5 0 0 0 4.5 13h7a1.5 1.5 0 0 0 1.5-1.5v-2"/>'
	),
	before: icon('<path d="M9.5 4.5 6 8l3.5 3.5"/>'),
	after: icon('<path d="M6.5 4.5 10 8l-3.5 3.5"/>'),
	curve: icon('<path d="M2 13.5h12M2.5 10.5l3-3 2.5 1.5 3-5 2.5 3"/>'),
	close: icon('<path d="m4.5 4.5 7 7M11.5 4.5l-7 7"/>'),
	open: icon('<path d="m4.5 6.5 3.5 3.5 3.5-3.5"/>'),
	up: icon('<path d="M8 13V3.5M4.5 7 8 3.5 11.5 7"/>'),
	down: icon('<path d="M8 3v9.5M4.5 9 8 12.5 11.5 9"/>'),
	octaveUp: icon('<path d="M4.5 8 8 4.5 11.5 8M4.5 12 8 8.5l3.5 3.5"/>'),
	octaveDown: icon('<path d="M4.5 4 8 7.5 11.5 4M4.5 8 8 11.5 11.5 8"/>'),
	longer: icon('<path d="M2 5v6M14 5v6M4 8h8M9.5 5.5 12 8l-2.5 2.5M6.5 5.5 4 8l2.5 2.5"/>'),
	shorter: icon('<path d="M8 4v8M1.5 8H6M3.8 5.5 6 8l-2.2 2.5M14.5 8H10M12.2 5.5 10 8l2.2 2.5"/>'),
	notes: icon(
		'<path d="M6 11.5V4l7-1.5V10"/><circle class="solid" cx="4.5" cy="11.5" r="1.6"/><circle class="solid" cx="11.5" cy="10" r="1.6"/>'
	),
};

/** The addresses that the page may load, and the word that lets its own script run. */
export interface PageOptions {
	styles: string[];
	script: string;
	/** Where files of the extension come from. */
	source: string;
	nonce: string;
}

export function page({ styles, script, source, nonce }: PageOptions): string {
	const allowed = `default-src 'none'; style-src ${source}; script-src 'nonce-${nonce}'; img-src blob:`;
	const change = (action: string, picture: string, title: string, needs: string) =>
		`<button data-change="${action}" data-needs="${needs}" title="${title}" aria-label="${title}">${picture}</button>`;
	const layout = (name: string, picture: string, text: string, title: string) =>
		`<button data-layout="${name}" title="${title}" aria-pressed="false">${picture}<span>${text}</span></button>`;
	return `<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width">
<meta http-equiv="Content-Security-Policy" content="${allowed}">
${styles.map((s) => `<link rel="stylesheet" href="${s}">`).join('\n')}
<title>Result</title>
</head>
<body>
<header>
<div class="bar">
<button id="play" class="plain" title="Play (F5)" aria-label="Play">${icons.play}${icons.stop}</button>
<span id="jump" class="group" role="group" aria-label="Go back or forward" hidden>
<button id="backward" title="5 seconds back" aria-label="5 seconds back">${icons.backward}</button>
<button id="forward" title="5 seconds forward" aria-label="5 seconds forward">${icons.forward}</button>
</span>
<span class="volume">
<button id="mute" class="plain" title="Sound off" aria-label="Sound off" aria-pressed="false">${icons.sound}</button>
<input id="volume" type="range" min="0" max="100" step="5" value="100" aria-label="How loud you hear the music">
</span>
<span id="now" role="timer" hidden></span>
<span class="group" role="group" aria-label="What to show">
${layout('code', icons.code, 'Code', 'Only the code')}
${layout('both', icons.both, 'Both', 'Code and paper side by side')}
${layout('paper', icons.paper, 'Paper', 'Only the paper')}
</span>
<label class="choice"><select id="view" aria-label="How the music looks">
<option value="hand">Handwritten</option>
<option value="score">Printed</option>
<option value="blocks">Blocks</option>
</select>${icons.open}</label>
<label id="who" class="choice" hidden><select id="player" aria-label="Who is shown"></select>${icons.open}</label>
<span class="space"></span>
<button id="count" class="plain" aria-controls="problems" aria-expanded="false" hidden><i class="sign"></i><span></span>${icons.open}</button>
<button id="judged" class="plain" title="Go to the result of the deep check" hidden>${icons.curve}<span>Deep Check</span></button>
<span id="pages" class="group zoom" role="group" aria-label="Pages" hidden>
<button id="before" title="Page before" aria-label="Page before">${icons.before}</button>
<span id="page" role="status" title="Page"></span>
<button id="after" title="Next page" aria-label="Next page">${icons.after}</button>
</span>
<span class="group zoom" role="group" aria-label="Size">
<button id="smaller" title="Smaller" aria-label="Smaller">${icons.smaller}</button>
<button id="size" title="Back to 100%">100%</button>
<button id="larger" title="Larger" aria-label="Larger">${icons.larger}</button>
</span>
<button id="export" class="main" title="Export as picture, PDF or sound">${icons.export}<span>Export</span></button>
</div>
<div id="line"><div id="progress"><i></i></div>
<input id="where" type="range" min="0" max="1" step="0.1" value="0" aria-label="Place in the music" hidden></div>
<ul id="problems" hidden></ul>
<div id="problem" role="alert" hidden><i class="sign error"></i><span></span></div>
</header>
<p id="note" role="status" hidden></p>
<section id="empty" hidden>${icons.notes}<p></p><button id="again" class="main">Try Again</button></section>
<main id="picture"></main>
<div id="change" role="toolbar" aria-label="Change this note" hidden>
<div class="top">
<b></b>
<span class="space"></span>
<button id="unchoose" class="plain" title="Close (Escape)" aria-label="Close">${icons.close}</button>
</div>
<div class="tools">
<span class="group">
${change('up', icons.up, 'One step higher in the key', 'pitch')}
${change('down', icons.down, 'One step lower in the key', 'pitch')}
${change('octaveUp', icons.octaveUp, 'One octave higher', 'pitch')}
${change('octaveDown', icons.octaveDown, 'One octave lower', 'pitch')}
${change('halfUp', '♯', 'Half a step higher', 'pitch')}
${change('halfDown', '♭', 'Half a step lower', 'pitch')}
</span>
<span class="group">
${change('shorter', icons.shorter, 'Shorter', '')}
${change('longer', icons.longer, 'Longer', '')}
</span>
<span class="group">
${change('softer', icons.smaller, 'Softer', 'loud')}
<span id="loud" title="Loudness of this note"></span>
${change('louder', icons.larger, 'Louder', 'loud')}
</span>
${change('rest', 'Rest', 'Make it a rest', 'rest')}
</div>
<div id="marks" role="group" aria-label="Marks"></div>
<p class="why"></p>
</div>
<section id="hands" aria-label="How it is played" hidden>
<div id="instrument"></div>
<div class="steps">
<button id="back" class="plain" title="Note before" aria-label="Note before">${icons.before}</button>
<p id="caption" role="status"></p>
<button id="next" class="plain" title="Next note" aria-label="Next note">${icons.after}</button>
</div>
</section>
<section id="deep" aria-labelledby="deep-title" hidden>
<div class="top">
<h2 id="deep-title">Deep Check</h2>
<label class="choice"><select id="style" aria-label="The style that the music is compared with"></select>${icons.open}</label>
<span class="space"></span>
<button id="recheck">Check Again</button>
<button id="close" class="plain" title="Close the result" aria-label="Close the result">${icons.close}</button>
</div>
<p id="old" role="status" hidden>The music has changed since this check. Check again to see how it is now.</p>
<div id="result"></div>
</section>
<script nonce="${nonce}" src="${script}"></script>
</body>
</html>`;
}

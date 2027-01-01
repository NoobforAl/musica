// Runs before the page is drawn, so that it never flashes in the other colours.
document.documentElement.classList.add('js');
try {
	const chosen = localStorage.getItem('musica-theme');
	if (chosen) {
		document.documentElement.dataset.theme = chosen;
	}
} catch {
	// Without storage, the colours of the system are used.
}

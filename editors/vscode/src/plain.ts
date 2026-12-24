/**
 * VS Code turns [text](address) in a message into a link, which can even start a command. Names
 * in a piece may come from someone else, so such a text must stay text.
 */
export function plain(text: string): string {
	return text.replaceAll('](', '] (');
}

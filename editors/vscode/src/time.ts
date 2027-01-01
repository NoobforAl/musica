// Times in the music, as people read and write them.

export const clock = (seconds: number) =>
	`${Math.floor(seconds / 60)}:${String(Math.floor(seconds % 60)).padStart(2, '0')}`;

/** Reads a time such as 0:10, 1:05 or 75. */
export function readTime(text: string): number | undefined {
	const found = /^(?:(?<minutes>\d{1,3}):(?=[0-5]\d(?!\d)))?(?<seconds>\d{1,5}(?:\.\d+)?)$/.exec(
		text.trim()
	);
	if (!found?.groups) {
		return;
	}
	const { minutes = '0', seconds } = found.groups;
	return Number(minutes) * 60 + Number(seconds);
}

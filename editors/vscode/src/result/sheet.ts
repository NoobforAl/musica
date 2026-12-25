const pointsPerInch = 300;

/** The size of a page: on paper in millimetres, and in points for a sharp print. Musica writes
 * it at the start of the picture. */
export function sizeOf(svg: string) {
	const found = /<svg width="(?<width>\d+)mm" height="(?<height>\d+)mm"/.exec(svg)?.groups;
	const width = Number(found?.width ?? 210);
	const height = Number(found?.height ?? 297);
	const points = (length: number) => Math.round((length / 25.4) * pointsPerInch);
	return { width, height, points: { width: points(width), height: points(height) } };
}

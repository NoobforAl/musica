/** Gets a file and tells how much of it has arrived, from 0 to 1. A packed file is unpacked. */
export async function load(
	url: URL,
	size: number,
	tell: (part: number) => void
): Promise<ArrayBuffer> {
	const answer = await fetch(url);
	if (!answer.ok || !answer.body) {
		throw new Error(`${url.pathname} did not load (${answer.status})`);
	}
	let got = 0;
	const count = new TransformStream<Uint8Array<ArrayBuffer>, Uint8Array<ArrayBuffer>>({
		transform(part, out) {
			got += part.length;
			tell(Math.min(got / size, 1));
			out.enqueue(part);
		},
	});
	const whole = await new Response(answer.body.pipeThrough(count)).arrayBuffer();
	const [first, second] = new Uint8Array(whole, 0, 2);
	if (first !== 0x1f || second !== 0x8b) {
		return whole; // the web server has unpacked it already
	}
	const unpacked = new Blob([whole]).stream().pipeThrough(new DecompressionStream('gzip'));
	return await new Response(unpacked).arrayBuffer();
}

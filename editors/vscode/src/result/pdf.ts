// Writes a PDF file in which every page is one picture. PDF can hold the compressed points of
// a PNG file as they are, so nothing gets worse. The format: ISO 32000-1, 7.4.4 and 8.9.

import { deflateSync, inflateSync } from 'node:zlib';

/** A picture and its size on paper in millimetres. */
export interface Sheet {
	png: Uint8Array;
	width: number;
	height: number;
}

interface Points {
	width: number;
	height: number;
	/** Compressed lines of red, green and blue, each line after the number of its filter. */
	data: Buffer;
}

const signature = '89504e470d0a1a0a';

export function readPNG(file: Uint8Array): Points {
	const png = Buffer.from(file.buffer, file.byteOffset, file.byteLength);
	if (png.toString('hex', 0, 8) !== signature) {
		throw new Error('This is not a PNG picture.');
	}
	const parts: Buffer[] = [];
	for (let at = 8; at + 8 <= png.length; ) {
		const length = png.readUInt32BE(at);
		if (png.toString('latin1', at + 4, at + 8) === 'IDAT') {
			parts.push(png.subarray(at + 8, at + 8 + length));
		}
		at += length + 12;
	}
	const [width, height] = [png.readUInt32BE(16), png.readUInt32BE(20)];
	const [depth, colours, laced] = [png[24], png[25], png[28]];
	const data = Buffer.concat(parts);
	if (depth === 8 && laced === 0 && colours === 2) {
		return { width, height, data };
	}
	if (depth === 8 && laced === 0 && colours === 6) {
		return { width, height, data: withoutAlpha(inflateSync(data), width, height) };
	}
	throw new Error('This kind of PNG picture cannot be put into a PDF.');
}

/** The pictures of Musica cover their whole page, so how clear a point is does not matter. */
function withoutAlpha(raw: Buffer, width: number, height: number): Buffer {
	const long = width * 4;
	const out = Buffer.alloc((width * 3 + 1) * height);
	for (let y = 0; y < height; y++) {
		const from = y * (long + 1);
		const to = y * (width * 3 + 1);
		// The filters use only the same colour of other points, so that colour can stay filtered.
		out[to] = raw[from] ?? 0;
		for (let x = 0; x < width; x++) {
			raw.copy(out, to + 1 + x * 3, from + 1 + x * 4, from + 4 + x * 4);
		}
	}
	return deflateSync(out);
}

/** Text in a PDF as UTF-16, so that every letter works. */
const textOf = (text: string) => `<feff${Buffer.from(text, 'utf16le').swap16().toString('hex')}>`;
const points = (millimetres: number) => ((millimetres / 25.4) * 72).toFixed(2);

export function pdf(title: string, sheets: Sheet[]): Uint8Array {
	const chunks: Buffer[] = [];
	const places: number[] = [];
	let size = 0;
	const write = (data: string | Buffer) => {
		let chunk = data as Buffer;
		if (typeof data === 'string') {
			chunk = Buffer.from(data, 'latin1');
		}
		chunks.push(chunk);
		size += chunk.length;
	};
	const object = (text: string, stream?: Buffer) => {
		places.push(size);
		write(`${places.length} 0 obj\n`);
		if (stream) {
			write(`<<${text}/Length ${stream.length}>>\nstream\n`);
			write(stream);
			write('\nendstream\nendobj\n');
		} else {
			write(`<<${text}>>\nendobj\n`);
		}
	};
	// The second line tells other programs that this is not a text file.
	write('%PDF-1.4\n%\xe2\xe3\xcf\xd3\n');
	const pageNumber = (i: number) => 4 + i * 3;
	object('/Type/Catalog/Pages 2 0 R');
	const kids = sheets.map((_, i) => `${pageNumber(i)} 0 R`).join(' ');
	object(`/Type/Pages/Kids[${kids}]/Count ${sheets.length}`);
	object(`/Title${textOf(title)}/Producer(Musica)`);
	sheets.forEach((sheet, i) => {
		const { width, height, data } = readPNG(sheet.png);
		const [w, h] = [points(sheet.width), points(sheet.height)];
		const own = pageNumber(i);
		object(
			`/Type/Page/Parent 2 0 R/MediaBox[0 0 ${w} ${h}]/Contents ${own + 1} 0 R` +
				`/Resources<</XObject<</P ${own + 2} 0 R>>>>`
		);
		object('', Buffer.from(`q ${w} 0 0 ${h} 0 0 cm /P Do Q`));
		object(
			`/Type/XObject/Subtype/Image/Width ${width}/Height ${height}/ColorSpace/DeviceRGB` +
				'/BitsPerComponent 8/Filter/FlateDecode' +
				`/DecodeParms<</Predictor 15/Colors 3/BitsPerComponent 8/Columns ${width}>>`,
			data
		);
	});
	const table = size;
	const lines = places.map((p) => `${String(p).padStart(10, '0')} 00000 n \n`).join('');
	write(`xref\n0 ${places.length + 1}\n0000000000 65535 f \n${lines}`);
	write(`trailer\n<</Size ${places.length + 1}/Root 1 0 R/Info 3 0 R>>\n`);
	write(`startxref\n${table}\n%%EOF\n`);
	return Buffer.concat(chunks, size);
}

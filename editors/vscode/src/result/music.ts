// The compiled music, as `musica ir` writes it. It follows internal/ir/ir.go; only the parts
// used here are listed.

/** A length or position in whole notes: "1/4", "2". */
export type Rat = string;

export interface Music {
	pieces: Piece[] | null;
}

export interface Piece {
	name: string;
	timeline: { measures: Measure[] | null; sections?: Section[] };
	players: Player[] | null;
	cells: Cell[] | null;
}

export interface Measure {
	number: number;
	start: Rat;
	length: Rat;
}

export interface Section {
	name: string;
	from: number;
	to: number;
}

export interface Player {
	id: string;
	instrument: string;
	label?: string;
}

export interface Cell {
	player: string;
	start: Rat;
	voices: Node[];
}

export interface Origin {
	file: string;
	line: number;
}

export type Node =
	| {
			kind: 'note';
			pitches?: string[];
			drum?: string;
			length: Rat;
			tie?: boolean;
			marks?: string[];
			text?: string;
			origin: Origin;
	  }
	| { kind: 'rest'; length: Rat }
	| { kind: 'dynamic'; word: string }
	| { kind: 'sequence'; items: Node[] | null }
	| { kind: 'parallel'; voices: Node[] }
	| { kind: 'tuplet'; ratio: Rat; child: Node }
	| { kind: 'repeat'; count: number; child: Node }
	| { kind: 'instance'; pattern: string; body: Node };

# Music IR

What the compiler makes from a `.muse` file: the music itself, without layout, short names or shortcuts. Everything after the compiler (sound, checks, sheet music) reads this. The code is in [`internal/ir`](../../internal/ir/ir.go).

**Version 0, unstable.** See it for any piece with `musica ir song.muse`. The files in [`testdata/golden`](../../testdata/golden) are the output for every example.

## Rules

1. Nothing changes after a piece is built. Later steps make new data.
2. Lengths and positions are exact fractions of a whole note: `"3/8"`. Position 0 is the start of the piece.
3. Positions are **written** time: a repeated measure is there once. `Timeline.Play` gives the order of playing, and `Timeline.TempoMap` gives the time in seconds.
4. The same music gives the same IR, whether it was written by measure or by part.
5. Every note knows its file and line.

## Piece

| Field | Holds |
|---|---|
| `name`, `language`, `credits` | As written |
| `natural`, `swing` | How it is played. Without them, exactly as written |
| `timeline` | What everyone shares |
| `players` | `id` (the short name), `instrument`, `label`, `volume`, `pan`, and the sound: `room`, `echo` (how much of it), `bass`, `middle`, `treble`, `even` |
| `room`, `fadeIn`, `fadeOut` | For the whole piece |
| `changes` | Volume and side while the music plays: `player` (empty for everyone), `word`, `from`, `to`, `at`, `length`; `only` means that afterwards all is as before |
| `cells` | The notes, by measure and then by player |
| `loudness` | `word`, `player` (none means everyone), `from`, `to`, `narrow` |
| `allows` | Warnings the composer accepted |

### Timeline

| Field | Holds |
|---|---|
| `measures` | `number`, `start`, `length`, `meter` |
| `tempos` | `at`, `from`, `to`, `length`, in quarter notes per minute. If `from` and `to` differ, the tempo changes evenly over `length`. `unit` is the note that the composer counted, if it is not the quarter |
| `keys` | `at`, `key`. Only for printing and for spelling notes |
| `sections` | `name`, `from`, `to` |
| `flow` | The order of playing: ranges of measures, and repeats with `count`, `body` and `endings` |

In `sections`, `flow` and `cells`, measures are places in the `measures` list, counted from 0. `to` is the first one after the range.

### Cell

One player in one measure.

| Field | Holds |
|---|---|
| `player`, `measure`, `start` | Whose, and where |
| `covers` | How many measures: more than 1 for a long pattern or for notes without `measure` |
| `voices` | One sequence for each voice; a line with `also` starts a new one. Each fills the cell exactly |
| `words` | Syllables for the notes of one line: `verse`, `syllables`, and `continues` if the first note is tied to the one before |
| `sameAs` | The number of the measure it copies |

## Nodes

| `kind` | Holds | Length |
|---|---|---|
| `note` | `pitches` (several for a chord) or `drum`, `tie`, `marks`, `with`, `text`, `string`, `origin` | `length` |
| `rest` | | `length` |
| `dynamic` | `word`: a loudness word between notes | 0 |
| `sequence` | `items`, one after the other | Their sum |
| `parallel` | `voices`, together | One voice |
| `tuplet` | `ratio`, `child`. 2/3 is a triplet | `child` × `ratio` |
| `repeat` | `count`, `child` | `child` × `count` |
| `instance` | A use of a pattern: `pattern`, `args`, `changes`, `body` | `body` |

Lengths and note counts are stored in each node, so reading a few measures of a long piece does not visit the rest. Copies of a pattern share one body.

## Main

`main` is there if the file has one. It holds `tempo`, `meter`, `room`, `fadeIn` and `fadeOut`, if written, and `plays`:

| Field | Holds |
|---|---|
| `name`, `made` | Which piece; `made` holds it if it was made for this play, such as from a pattern |
| `startMeasure`, `startSeconds`, `after` | When it begins; `after` is a place in `plays`, counted from 0 |
| `repeat`, `forMeasures`, `forSeconds`, `cut` | How long |
| `volume`, `pan`, `fadeIn`, `fadeOut`, `ownTempo`, and the sound as for players | How it sounds |
| `clip` | A sound file to play, by its name in the text |

`Main.Layout` gives the time of every piece and measure.

## Reading it

`Piece.Events(player, from, to, …)` gives notes, rests and loudness words with their exact positions, the loudness of each note, and its syllable. It goes cell by cell, and voice by voice inside a cell.

## Limits

One composition may have 100,000 measures and 1,000,000 notes, repeats included.

# Playing

How Muse turns written music into sound. It plays like a careful but plain player: exactly what is written, with no expression of its own.

## Loudness

| Word | `ppp` | `pp` | `p` | `mp` | `mf` | `f` | `ff` | `fff` |
|---|---|---|---|---|---|---|---|---|
| Strength, 1 to 127 | 20 | 34 | 48 | 62 | 76 | 92 | 108 | 122 |

- `cresc` and `dim` change evenly until the next loudness word.
- If that word does not fit, such as `cresc` followed by a softer word, or if there is none, the change is 30 steps.
- Without any word, the music is `mf`.

## How long a note sounds

| Written | Sounds for |
|---|---|
| No mark | 95% of its length, so that two equal notes are heard as two |
| `staccato`, `muted` | Half |
| `tenuto`, `legato` | All of it |

## Other words

| Word | Effect |
|---|---|
| `accent` | 16 steps stronger |
| `muted` | 16 steps softer, and short |
| `tremolo` | Repeated in sixteenths |
| `trill` | Changes with the next note of the key, in thirty-seconds |
| `strum` | Each string a 1/128 note after the one before, taking at most half the chord |
| `tie` | One long note |
| `pizzicato`, `bowed`, `hold` | No effect on the sound yet; planned for phases 5 and 10 |

## Details

- Tempo changes are exact. In MIDI, a gradual change becomes 16 small steps that take the same time.
- If a key is played again while it still sounds, the first note ends there. If both hands play the same key at once, it is one note.
- The strings of a chord are strummed in the order they are written.
- `volume 50%` halves the size of the sound wave. `pan` keeps the strength of a sound the same while moving it.
- To leave room for many players, the whole piece is played at 2.5 divided by the square root of the number of players. With `main`, it is the most players at the same time. `--volume` changes this.
- Starting in the middle, such as `--from "bar 12"`, leaves out notes that began before.
- Percussion other than the drum kit has no own sounds yet, and sounds like a stick.
- Singers sound like a simple tone. They do not sing words yet.

## Pieces together

`main` never changes a piece. The rules for time are in [meaning](meaning.md#main).

- `volume` and `pan` in `play` are added to those of each player.
- `fade in 3 seconds` grows evenly from silence. Two fades that do not both fit share the time.
- In MIDI, a fade is controller 11 (expression).

## Recorded sounds

`muse sounds` lists 17 recorded instruments. Muse uses them when they have been downloaded, and simple built-in sounds otherwise. `--simple` always uses the built-in ones.

- Each instrument has one held sound. `pizzicato` on a violin is still bowed.
- A note longer than its recording ends early.
- The bass guitar has recordings for one octave only, so its high notes sound less natural.

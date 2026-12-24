# Playing

How Muse turns written music into sound. Without the word `feel`, it plays like a careful but plain player: exactly what is written, with no expression of its own.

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
| A sung syllable | All but a 1/32 note, and at least 5/6 of its length, so that the next syllable is heard. Notes of one syllable are joined |
| `staccato`, `muted` | Half |
| `tenuto`, `legato` | All of it |

## Other words

| Word | Effect |
|---|---|
| `accent` | 16 steps stronger |
| `muted` | 16 steps softer, and short |
| `tremolo` | Repeated in sixteenths, or a recording of a real tremolo if there is one |
| `trill` | Changes with the next note of the key, in thirty-seconds |
| `strum` | Each string a 1/128 note after the one before, taking at most half the chord |
| `tie` | One long note |
| `pizzicato` | Uses plucked recordings if there are any; otherwise no effect |
| `bowed`, `hold` | No effect on the sound yet; planned for phases 5 and 10 |

## Feel

Two words in a composition change how it is played. `muse play --feel exact`, `natural` or `swing` chooses for one time.

**`feel natural`** plays like a careful person:

| What | How much | Real pianists |
|---|---|---|
| Keyboards: the melody is louder than the other notes | 10 steps | 10 steps; in 1003 of 1028 performances it is louder |
| Higher notes are louder than the notes around them | 1 step for 2 semitones, at most 8 | The same; in 1034 of 1036 performances |
| Keyboards: the melody comes first | 6 ms | 5 ms; in 909 of 1028 performances |
| Slower into the last note | The last three beats at 97, 90 and 78% of the tempo | The last beat at 70%; slower in 210 of 234 pieces |
| Slower in the beat before a long note or a silence | 95% | 93 to 97%; in 3 of 4 pieces |
| Nothing is exactly together | Up to 20 ms, and 3 steps of loudness | |

- The melody is the highest note, unless a higher one still sounds.
- With drums, or together with `feel swing`, the tempo stays steady.
- If silences or long notes come all the time, they are a rhythm, and the tempo stays steady too.
- What the composer writes wins: a gradual tempo is not changed, and a tempo in the last four measures replaces the slower end.
- In `main`, the tempo moves only if `main` has no tempo and every piece in it has `feel natural`. So pieces stay together.
- Nothing is left to chance. The same file always gives the same sound.

**`feel swing`** plays the second eighth of each beat where the last note of a triplet would come: long, short. Beats in which anyone has sixteenths stay straight, and so do triplets and meters such as 6/8. The page shows "Swing".

The numbers were measured on 2026-12-24 in the [ASAP](https://github.com/fosfrancesco/asap-dataset) performances, from Bach to Prokofiev. Only these results are used here, not the data. As a check with other data, Muse was compared with 22 pianists playing four pieces ([Vienna 4x22](https://github.com/CPJKU/vienna4x22), CC BY 4.0). The loudness of the notes became more like theirs in all four: from 0.05, 0.09, 0.25 and 0.60 (as written) to 0.23, 0.23, 0.70 and 0.71, where 1 is the same.

**Tried and left out:** a slower end for every fourth measure. It fits those four pieces very well, but not the 234 others.

## Details

- Tempo changes are exact. In MIDI, a gradual change becomes 16 small steps that take the same time.
- If a key is played again while it still sounds, the first note ends there. If both hands play the same key at once, it is one note.
- The strings of a chord are strummed in the order they are written.
- `volume 50%` halves the size of the sound wave. `pan` keeps the strength of a sound the same while moving it.
- To leave room for many players, the whole piece is played at 2.5 divided by the square root of the number of players. With `main`, it is the most players at the same time. Each layer of an instrument counts as a player. `--volume` changes this.
- Starting in the middle, such as `--from "bar 12"`, leaves out notes that began before.
- Percussion other than the drum kit has no own sounds yet, and sounds like a stick.
- Recorded singers are a choir, not one person. They sing the vowels of the words (ah, eh, ee, oh, oo) but no consonants yet.

## The room

Players sit in a room with a soft echo. One to four players get a small room, and more get a hall. `--room` chooses another one: `none`, `small`, `hall` or `church`. MIDI files have no room.

## Pieces together

`main` never changes a piece. The rules for time are in [meaning](meaning.md#main).

- `volume` and `pan` in `play` are added to those of each player.
- `fade in 3 seconds` grows evenly from silence. Two fades that do not both fit share the time.
- In MIDI, a fade is controller 11 (expression).

## Recorded sounds

`muse sounds` lists the recorded instruments. Muse uses them when they have been downloaded, and simple built-in sounds otherwise. `muse sounds get song.muse` downloads only what that piece needs. `--simple` always uses the built-in ones.

- Each instrument has a held sound. Some have more ways to play:

| Players | Own recordings for |
|---|---|
| Violin, violins, viola, cello, contrabass | `staccato`, `pizzicato`, `tremolo` |
| Flute, oboe, clarinet, bassoon, horn, trumpet, trombone, tuba | `staccato` |
| Timpani | `tremolo` (a roll) |
| Singers | Five vowels |

- Notes that sound for less than 0.18 seconds use the `staccato` recordings too, unless they are `legato` or `tenuto`. The held recordings are too slow for them.
- `Violins`, `Viola` and `Cello` are recordings of several players. `Violin` and `Contrabass` are one player.
- `MezzoSoprano` uses the alto recordings, and `Baritone` the bass ones.
- Music made with the recorded singers, saxophones or the piano must name who recorded them (CC BY). `muse sounds credits` shows the text.
- A note longer than its recording ends early.
- The bass guitar has recordings for one octave only, so its high notes sound less natural.

# Examples

Pieces to read, play and change. To hear one, run `musica play examples/01-first-song.muse`. New to Musica? Start with the [tutorial](../docs/tutorial.md).

| File | Shows |
|---|---|
| [01 First song](01-first-song.muse) | Notes and measures |
| [02 Nocturne](02-nocturne.muse) | Short names: `vi.D5` |
| [03 Patterns](03-patterns.muse) | Music to reuse, from another file |
| [04 Main](04-main.muse) | Several compositions together |
| [05 Parts](05-parts.muse) | One part for each instrument |
| [06 Own instruments](06-own-instruments.muse) | Layers and ensembles |
| [07 Requiem](07-requiem.muse) | **Hard:** 21 measures of Mozart's "Dies irae", written by measure, for 4 singers, strings, organ and timpani |
| [08 Singing](08-singing.muse) | Voices and sung words |
| [09 Loudness](09-loudness.muse) | Who a loudness word covers; two hands on one piano |
| [10 Guitar fingers](10-guitar-fingers.muse) | A finger-picking exercise with the A and D chords |
| [11 Bach invention](11-bach-invention.muse) | **Hard:** the whole Invention No. 1, two hands on one piano |
| [12 Evening](12-evening.muse) | `main` with `for`, `after`, `own tempo` and fades |
| [13 String quartet](13-string-quartet.muse) | An ensemble of Musica, with held, plucked, short, trembling and smooth notes |
| [14 Blues band](14-blues-band.muse) | Saxophone, piano, bass guitar and drums, with patterns |
| [15 Rain](15-rain.muse) | Mixing: a sound file, a room, tone, moving volume and side, and a fade at the end |
| [16 Expert sound](16-expert-sound.muse) | Own synth sounds, effects, and sounds that change. See [sound for experts](../docs/expert-sound.md) |
| [17 The stubborn E](17-stubborn-e.muse) | A joke for one piano: patterns for the left hand, and changes of tempo and meter |
| [18 Own words](18-own-words.muse) | Notes, chords, rhythms and numbers with a name, from the folder [ideas](ideas) |
| [19 Hard nocturne](19-hard-nocturne.muse) | **Hard:** a loud melody over a soft left hand, the pedal, a pickup, 11 notes in half a measure, and a slowing over three measures |
| [20 Hard meters](20-hard-meters.muse) | **Hard:** violin and cello in 7/8, 3/4 and 5/16, with tuplets inside tuplets and 5 against 3 |
| [21 Hard voices](21-hard-voices.muse) | **Hard:** up to three voices on one piano, and a theme lower, upside down and backwards |

## A piece with a library

[library](library) is a small piece, `song.muse`, that uses a [package](../docs/packages.md). The package stands beside it in `night-sounds`: two instruments, a pattern, an example, and who made it. `muse.toml` names the package, and `musica package fetch` copies it into `packages`. To make your own, run `musica package new my-library`.

## A project of several files

[revolutionary](revolutionary) is the whole **"Revolutionary" Étude, Op. 10 No. 12, by Chopin**: 84 measures and more than 2,000 notes. It was begun with `musica init`. To hear it, run `musica play examples/revolutionary/song.muse`.

| File | Holds |
|---|---|
| [song](revolutionary/song.muse) | The plan: sections, tempo, key, and who made the edition |
| [figures](revolutionary/figures.muse) | Seven small patterns. Most of the left hand is made of them |
| [opening](revolutionary/opening.muse) | Measures 1 to 8. Measures 6 to 8 come again in 46 to 48 |
| [theme](revolutionary/theme.muse) | Measures 9 to 18. The left hand comes again in 49 to 58 |
| [rise](revolutionary/rise.muse), [middle](revolutionary/middle.muse), [storm](revolutionary/storm.muse) | Measures 19 to 28, 29 to 40, and 41 to 45 |
| [return](revolutionary/return.muse), [coda](revolutionary/coda.muse) | Measures 49 to 70, and 71 to 84 |
| [muse.toml](revolutionary/muse.toml) | Says that this piece is for a professional pianist |

The notes come from the free (CC0) [Mutopia](https://www.mutopiaproject.org) edition. A test exports the piece and compares every note with that edition: its name, start and length. Fingering, pedal and most swells of the left hand are left out.

The rain in `sounds` was made with random numbers for Musica. Use it as you like.

The notes of the Requiem come from the [Mutopia Project](https://www.mutopiaproject.org) edition; its `credits` give the details. Winds and brass are left out.

## Mistakes

Each file in [mistakes](mistakes) is wrong on purpose. Its first line says what Musica should report.

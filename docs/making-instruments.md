# Making Instruments

You can change an instrument of Musica or make a new one. Everything below goes into your `.muse` file, above the composition. To see what Musica has, run `musica instruments`; to see one, `musica instruments Violin`.

## Change an instrument

`like` starts from another instrument. Write only what is different.

```musica
instrument DropD like Guitar {
    strings D2 A2 D3 G3 B3 E4
    range D2 to B5
}

composition Riff {
    instrument DropD
    tempo 100
    measure 1 { D2 A2 D3 A2 F2 G2 each eighth  D2 quarter }
}
```

Musica now accepts the low D, and checks chords against your strings.

## Mix two sounds

A `layer` is one of several sounds that play together. `volume` sets its loudness and `octave` moves it.

```musica
instrument Dream {
    layer Piano { volume 100% }
    layer Violins { volume 40%  octave 1 }
}

composition Morning {
    instrument Dream
    tempo 72
    measure 1 { chord C4 E4 G4 half  chord A3 C4 E4 half }
}
```

## Another sound when it gets loud

`loudness` says when a layer plays. Here a flute plays the soft notes, and a trumpet joins from `mf`.

```musica
instrument Fanfare {
    layer Flute { loudness ppp to fff }
    layer Trumpet { loudness mf to fff  volume 80% }
}

composition Signal {
    instrument Fanfare
    tempo 96
    measure 1 { p C5 E5 G5 E5 }
    measure 2 { f C5 E5 G5 E5 }
}
```

If no layer plays at some loudness, Musica tells you.

## An instrument without a sound file

`tone` chooses one of the simple built-in sounds: `struck` `plucked` `bowed` `blown` `reed` `brass` `organ` `voice` `drums`.

```musica
instrument Ney {
    range Bb3 to C6
    clef treble
    kind wind
    tone blown
}

composition Song {
    instrument Ney
    tempo 60
    measure 1 { D4 quarter  E4 F4 each eighth  D4 half }
}
```

## Your own recordings

If you have an instrument as an SFZ file, put it in the folder of your piece:

```text
instrument MyGuitar like Guitar {
    sound "sounds/guitar.sfz"
    technique muted "sounds/palm.sfz"
}
```

- SF2 and SF3 files work too. They hold many instruments, so choose one with its General MIDI number, such as `midi 41` for a violin.
- `sound` is for normal notes. `technique` gives a mark its own file: `staccato`, `pizzicato`, `tremolo`, `muted`, `legato` or `tenuto`.
- The sound file and all its recordings must be in the folder of the piece, or in a folder inside it. Musica tells you if one is missing.
- Check the licence of the sounds before you share them. To share an instrument, make a [package](packages.md).

## All the words

| Word | Meaning | Example |
|---|---|---|
| `range` | Lowest and highest note, as they sound | `range G3 to A7` |
| `clef` | `treble`, `alto`, `tenor`, `bass` or `percussion` | `clef bass` |
| `written` | Printed higher or lower than it sounds | `written up M2` |
| `kind` | What a person can do with it: `fretted`, `bowed`, `keyboard`, `wind`, `fixed`, `drums` or `singer` | `kind bowed` |
| `strings`, `frets` | Open strings, and how many frets | `strings G3 D4 A4 E5` |
| `names` | The drums of a drum kit | `names kick snare hihat` |
| `tone` | Simple built-in sound | `tone plucked` |
| `midi` | General MIDI number, 1 to 128, for MIDI files | `midi 41` |
| `sound`, `technique` | Your own recordings | see above |
| `volume`, `octave` | Loudness, and moving by octaves | `volume 80%  octave -1` |
| `loudness` | When a layer plays | `loudness ppp to mf` |

`clef` and `written` are for sheet music: `musica score song.muse`.

## Ensembles

Musica has these: `StringQuartet`, `StringOrchestra`, `WindQuintet`, `BrassQuintet`, `SaxQuartet`, `Choir`, `RockBand`, `JazzCombo`. `musica instruments StringQuartet` shows the names of its players. In a composition, `players StringQuartet` brings them all.

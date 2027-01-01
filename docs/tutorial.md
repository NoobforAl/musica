# Your First Pieces

You can read a little music. You have never written a computer program, and you do not need to. In about an hour you will write a piece for two instruments.

Every piece on this page works. Copy it, change it, and listen.

## 1. Hear something

Open a terminal in the folder where you want to work, and write:

```sh
musica init my-song
cd my-song
musica play
```

You hear a short piano tune. It is in the file `song.muse`. Open that file in any plain text editor, such as Notepad:

```musica
// Your first piece. Change the notes, then run: musica play
composition Song {
    instrument Piano
    tempo 100
    meter 4/4

    measure 1 { C4 C4 G4 G4 }
    measure 2 { A4 A4 G4 half }
}
```

- `{` and `}` go around things that belong together.
- `C4` is a note and its octave. Middle C is `C4`, and the A for tuning is `A4`.
- Notes without a length share the measure evenly. Four notes in 4/4 are four quarters.
- Text after `//` is for you. Musica does not read it.

**Try it:** change a note, save the file, and write `musica play` again. Press Ctrl+C to stop.

## 2. Lengths

Write the length after the note:

```musica
composition Lengths {
    instrument Piano
    tempo 90
    meter 4/4

    measure 1 { C4 half  E4 quarter  G4 quarter }
    measure 2 { A4 quarter.  G4 eighth  F4 half }
    measure 3 { E4 F4 G4 A4 G4 F4 E4 D4  each eighth }
    measure 4 { C4 half.  rest quarter }
}
```

| You write | It means |
|---|---|
| `whole` `half` `quarter` `eighth` `sixteenth` | The usual lengths |
| `quarter.` | A dotted quarter |
| `each eighth` | All the notes before it are eighths |
| `rest quarter` | Silence |
| `F#4`, `Bb4` | F sharp, B flat |

A note is always exactly what you write. `key D major` does not change `F4` into F sharp: write `F#4`.

You may leave out the octave: a note without a number uses the octave of the note before it. Take care at C, where each octave begins. `G4 A B C` ends **low**, on C4, and not on the C above B. Write `G4 A B C5` to go up.

## 3. When something is wrong

Everyone makes mistakes. Suppose the first measure is too long:

```text
measure 1 { C4 half  E4 half  G4 quarter }
```

`musica play` or `musica check` tells you where it is and what to try:

```text
error[E301]: Measure 1 has 5 beats for the piano, but 4/4 has 4.
 --> song.muse:6:35
  |
4 |     meter 4/4
  |     --------- 4 beats in a measure
5 |
6 |     measure 1 { C4 half  E4 half  G4 quarter }
  |                                   ^^^^^^^^^^ 1 beat too many
  |
help: Remove 1 beat, or move the last note to measure 2.
  = more: musica explain E301
```

`song.muse:6:35` is line 6, at the 35th sign. `^` marks what is wrong, and `-` marks what else has to do with it. If Musica can show the corrected line, it does.

To read more, write `musica explain E301`.

## 4. Chords, loudness and how to play

```musica
composition Colours {
    instrument Piano
    tempo 80
    meter 4/4

    p                                            // soft, for the whole piece

    measure 1 { chord C4 E4 G4 half  chord F4 A4 C5 half }
    measure 2 { G4 quarter staccato  A4 quarter staccato  B4 half accent }
    measure 3 { cresc C5 B4 A4 G4  each quarter }
    measure 4 { f chord C4 E4 G4 C5 whole }
}
```

- A loudness word on its own line is for everything below it. Before a note, it counts from that note.
- `cresc` and `dim` lead to the next loudness word.

## 5. Two instruments

Give each instrument a short name at the top. Then `vi.` means "the violin plays":

```musica
use Violin as vi
use Cello as vc

composition Duet {
    tempo 72
    meter 3/4

    measure 1 {
        vi. D5 half  F5 quarter
        vc. D3 half.
    }
    measure 2 {
        vi. E5 quarter  D5 quarter  C5 quarter
        vc. A2 half.
    }
    measure 3 {
        vi. D5 half.
        vc. D3 half  A2 quarter
    }
}
```

Everything in one measure sounds together. Each instrument must fill the measure, or be silent in it.

You can also write one instrument after the other:

```musica
use Violin as vi
use Cello as vc

composition Duet {
    tempo 72
    meter 3/4

    part vi {
        measure 1 { D5 half  F5 quarter }
        measure 2 { E5 quarter  D5 quarter  C5 quarter }
        measure 3 { D5 half. }
    }

    part vc {
        measure 1 { D3 half. }
        measure 2 { A2 half. }
        measure 3 { D3 half  A2 quarter }
    }
}
```

It is the same music, so choose what you like. Musica can turn one into the other:

```sh
musica view song.muse --by part
musica view song.muse --only vc
musica fmt song.muse --by measure
```

`view` only shows it. `fmt` changes the file, never the music.

## 6. Two hands, or two voices

A second line for the same instrument starts with `also` if it sounds together with the first:

```musica
composition Hands {
    instrument Piano
    meter 4/4

    measure 1 {
        E5 D5 C5 D5
        also C3 half  G3 half
    }
    measure 2 {
        E5 E5 E5 half
        also C3 whole
    }
}
```

A loudness word in an `also` line is for that line only. With `also p C3 whole`, the left hand is soft and the right hand stays as it was.

## 7. Say it once

Music repeats. For the same measures again, use `repeat`. For an idea that comes back on other notes, make a `pattern`:

```musica
pattern Broken(root) {
    root  root + majorThird  root + perfectFifth  root + majorThird  each eighth
}

composition Waves {
    instrument Piano
    tempo 100
    meter 4/4

    repeat 2 {
        measure 1 { Broken(C4)  Broken(F4) }
        measure 2 { Broken(G4)  Broken(C4) }
    }
    measure 3 { C4 whole }
}
```

`Broken(C4)` plays C, E, G, E. `Broken(F4)` plays the same shape from F.

Small ideas can have a name too. Say first what it is: `note`, `notes`, `chord`, `rhythm` or `number`.

```musica
notes theme = D4 F4 A4 D5
rhythm skipping = quarter. eighth quarter quarter
number calm = 80

composition Theme {
    instrument Piano
    tempo calm
    meter 4/4

    measure 1 { theme each skipping }
    measure 2 { theme reversed each skipping }
}
```

If you change `skipping`, both measures change. An idea for one instrument says so: `notes riff for Guitar = E2 G2 A2 E2`.

Ideas can stand in a file of their own. With `use "ideas"`, every file in the folder `ideas` is there: `melody.theme`. With `use theme from "ideas/melody"`, the name alone is enough.

## 8. Can a person play this?

Musica can play anything. People cannot. Ask it:

```sh
musica lint song.muse
```

It warns about notes that an instrument does not have, and chords that no hand can hold. A warning never stops the music.

Musica can also tell how your music is built: its key and chords, ideas that come back, the tension from measure to measure:

```sh
musica check song.muse --deep
```

It says what is usual and what is not. It does not say whether the music is good. With `--sound` in place of `--deep`, Musica listens to the finished sound: is somebody too soft to be heard? In VS Code, **Musica: Deep Check** shows the first one below the paper. [More about both](deep-check.md).

## 9. Pieces together

One file can hold several pieces. `main` says how to play them:

```musica
composition Tune {
    instrument Flute
    meter 4/4
    measure 1 { D5 F5 A5 F5 }
    measure 2 { E5 half  D5 half }
}

composition Steps {
    instrument Cello
    meter 4/4
    measure 1 { D3 A2 D3 A2 }
}

main {
    tempo 96

    play Steps {
        repeat 4
        volume 70%
    }
    play Tune {
        start measure 3
        fade out 1 seconds
    }
}
```

`play Tune { after Steps }` would wait until the other piece ends. To hear only one of them, write `musica play --piece Tune`.

## 10. Share it

```sh
musica render song.muse song.mp3
musica export midi song.muse song.mid
musica score song.muse
musica score song.muse --handwritten
musica score song.muse --only guitar --fingers
musica export musicxml song.muse
```

The first is a recording for anybody. The second opens in other music programs. The next three make sheet music that you can print from a browser; the second one looks as if someone wrote it with a pen, and the third shows one player with tablature or finger numbers. In the editor, choose a player above the paper: below it you see the instrument, and where the fingers go for each note. The last is sheet music for programs such as MuseScore.

You can also start from music you already have: `musica import song.musicxml` or `musica import song.mid`.

A recording works too: `musica import guitar.mp3 --instrument Guitar`. The result is a guess that you correct by hand. It is best with one instrument alone; singing is harder. If the tempo is wrong, add yours: `--tempo 75 --meter 6/8`.

Musica has simple built-in sounds. Recorded instruments sound much better. `musica sounds get all` downloads all of them (about 4 GB), and `musica sounds get song.muse` only what your piece needs. In VS Code, use **Musica: Download Instruments**. Now and then, `musica sounds update` repairs them and brings new ones.

## Now your own piece

Write 16 measures for two instruments. This helps:

1. Write 4 measures for one instrument, and listen.
2. Add the second one, with longer notes.
3. Write another 4 measures that are different, then bring back the first 4.
4. Listen again after every small change.

When you need a word, look in the [list of all words](spec/keywords.md). For complete pieces, see the [examples](../examples/README.md).

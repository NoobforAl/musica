# How Musica works

You write a piece in a plain text file that ends with `.muse`. From this one file, Musica makes everything else.

![Your text goes into Musica, which checks it. Then it becomes sound, sheet music, or a file for other programs.](images/how-it-works.svg)

## 1. You write

```musica
composition Hello {
    instrument Piano
    tempo 100
    meter 4/4

    measure 1 { C4 E4 G4 C5 }
}
```

The words are those that musicians use: `tempo`, `measure`, `staccato`. A note is its name and its octave: `C4` is middle C. Any editor works, such as Notepad. In VS Code, Musica helps while you write.

## 2. Musica checks

- **Does each measure have the right number of beats?** If not, Musica says which measure, how many beats, and how to correct it.
- **Can a person play it?** Musica knows how far a hand reaches, where the strings are, and when a singer must breathe. It warns you, but it never stops your music.
- **What is special about it?** If you ask, it also looks at harmony, rhythm and form.

A note is always exactly what you wrote. Musica never corrects your music in secret.

## 3. You hear it, see it, and share it

| You write | You get |
|---|---|
| `musica play song.muse` | Music from your speakers |
| `musica render song.muse song.mp3` | A sound file: MP3, WAV, FLAC and others |
| `musica score song.muse` | Sheet music to read and print |
| `musica export midi song.muse` | MIDI, for other music programs |
| `musica export musicxml song.muse` | MusicXML, for MuseScore, Dorico and others |

It also works in the other direction: `musica import` reads MusicXML and MIDI, and guesses the notes of a recording.

## Good to know

- **The same text always gives the same music.** Nothing is left to chance.
- **It works without internet.** Your music stays on your computer. Musica uses the internet only when you ask for a download.
- **You are the composer.** Musica plays what you write. It does not invent music.
- **Your music is yours.** Musica is free and open source, for every use. If you publish a recording, some instruments ask you to name the people who recorded them: `musica sounds credits` lists them.

Next: [install it](install.md), or [write your first piece](tutorial.md).

# Open Checks

Phases 1 to 9 are built. This page keeps what is still to be checked, and what was measured. The old plans are in the git history.

## Still to check

Needs musicians or other people:

- [ ] The [musician test](phase1/README.md) of the language passes. Until then, the language can still change.
- [ ] Musicians agree with the messages for mistakes.
- [ ] At least 5 musicians write a piece of 16 measures for two players, using only the [tutorial](tutorial.md).
- [ ] Someone who is not a programmer makes an instrument of two layers with the [guide](making-instruments.md).
- [ ] A musician who has never used a code editor installs the VS Code extension and hears a piece within five minutes.
- [ ] Writers use the newer parts of the extension for a real piece: the notes beside the code, keys that change notes, the next measure, and the page with settings. Is it easy to find them?
- [ ] A real project on GitHub is added as a package. So far only a small server inside the tests has answered.
- [ ] Someone looks at the extension in dark, light and high-contrast themes.
- [ ] Musicians agree with the ranges behind the P101 warnings.
- [ ] Two players or teachers for each family (guitar, piano, strings, winds, voice, drums) agree with the warnings P204 to P207, and with the [profiles](design/06-linter-playability.md#player-profiles).
- [ ] Musicians agree with the [deep check](deep-check.md): the findings, and the usual ranges. Those for jazz, contemporary, minimalist and experimental music are our own judgement and were compared with no scores.
- [ ] Listeners agree with the [sound check](deep-check.md#the-finished-sound): do they miss the same player?
- [ ] Chords and keys of the deep check are compared with analyses of other music than chorales by Bach.
- [ ] Guitarists agree with the chord shapes that `pluck` finds, and find `pluck Em half` natural.
- [ ] Someone outside the team makes and shares a package, using only the [guide](packages.md).
- [ ] Someone listens to each recorded instrument.
- [ ] Players check the fingers that Musica shows. The rules for strings and piano are our own judgement, and fast thirds on the guitar can jump. The charts for winds come from public fingering charts. Most in doubt: tuba above B3, contrabassoon, the highest notes of the bass clarinet, bass trombone below E2.
- [ ] Import of real recordings: a phone recording of a guitar, a real piano, a singer. Is the result a useful start? Measured so far, precision and recall: guitar solos 0.85 and 0.93, guitar chords 0.81 and 0.66, singers 0.50 and 0.59. The guitar numbers are too kind, because the model learned from these recordings.
- [ ] `musica-listen` and `musica-judge` on macOS, on ARM, and on a Windows PC without the Visual C++ Redistributable. There is no ONNX Runtime for Intel Macs, so `tools/package` fails there.
- [ ] Tablature opened in MuseScore. So far only Verovio has drawn it.
- [ ] A musician reads the sheet music test pages.
- [ ] Someone listens to the three hard examples, 19 to 21. In the nocturne, is the left hand soft enough, and does the slowing at the end sound natural?
- [ ] The musician test asks where `G4 A B C` ends. The rule says C4, and many may expect C5.
- [ ] The musician test asks about three voices on one piano. Musica matches `also` lines by their order. Do musicians want to give them names?
- [ ] A pianist reads and hears the Chopin étude in `examples/revolutionary`. Its notes are compared with the original by a test, but nobody has judged how it plays.
- [ ] Players of a string quartet, and a choir, can read a page from `musica score`, printed and handwritten.
- [ ] A new user installs a package and hears a piece. The packages work in an empty Windows folder and on a clean Ubuntu 24.04.

Needs a Mac, or the CI files running once:

- [ ] All tests pass on macOS, and the compiler gives the same result there as on Windows and Linux.
- [ ] The Bach invention plays and renders on macOS.

Needs a decision first:

- [ ] The extension is published in the VS Code Marketplace and Open VSX. The final name must be known, because the ID of an extension cannot change.
- [ ] A public list of packages, so that `musica package add anna/oud` works without an address. It needs a public home and the final name.

Needs other programs or computers:

- [ ] The extension is installed on a clean Windows, macOS and Linux computer. Only the Windows package was made.
- [ ] Exported MusicXML opens in MuseScore, Dorico and Sibelius without a warning, and looks right. Only Verovio, music21 and the checker of go-muse have read it.
- [ ] A file saved by MuseScore itself is imported well. The files tried so far come from the W3C.
- [ ] `musica lsp` works in Neovim with the [setup](spec/editor.md#neovim).
- [ ] MIDI opens correctly in MuseScore and one music production program. Another library (mido) reads the first 11 examples correctly.
- [ ] Ten minutes of playback on an ordinary laptop with real speakers have no gaps. On a desktop PC with a silent output there were none.

## Phase 10

Five independent parts. Musica should not become a studio program: each part must help *composing*.

- [x] **Expression:** [`feel natural` and `feel swing`](spec/playing.md#feel). Still open: listeners compare it with the exact version without knowing which is which.
- [x] **Mixing:** [volume, side, room, tone, fades, sound files and loudness](spec/playing.md#mixing). The loudness agrees with FFmpeg's meter within 0.1 LU on 7 examples, as written and at -14 LUFS. Still open:
  - [ ] A musician finishes a piece without another program, and says what was missing.
  - [ ] Listen with good headphones: the four rooms, `even` at 30% and 100% with recorded instruments, and a loud passage that is turned down.
  - [ ] Sound files can only be in `main`. Add more only if musicians ask.
- [x] **[Sound for experts](expert-sound.md):** synth sounds, effects, and sounds that change while the music plays. Still open:
  - [ ] Someone who works with synths and effects builds a sound with it, and says what is missing.
- [ ] **Plugins:** CLAP plugins work, in a program of their own, and only when the person allowed them. Tested with small plugins made for it, also some that crash, hang and send broken sound. Still open:
  - [ ] 10 popular plugins work. **No real one has been tried yet.**
  - [ ] Plugins on a Mac. The code is written but was never run there.
  - [ ] A plugin hears the tempo; its own saved sounds; settings of an instrument that change over time; VST3. Add these only if musicians ask.
- [ ] **Live playing:** changes are heard at the next measure without a gap; endless repeats; MIDI input.
- [ ] **Singing real words:** try the Latin of the Requiem with an Italian voice, and compare OpenUtau, DiffSinger and NNSVS. Good when listeners can write down most words, and every voice may be shared.

## Better sounds

Task 1 comes first, and may change the order of the others.

- [ ] Listen to every recorded instrument: low, middle and high, soft and loud, one long note. Write down what is bad.
- [x] Long notes last, by repeating the steady part of the held recordings. Measured: 69 notes of 20 seconds in 23 instruments all sound to the end, and get at most 7 dB softer than at the start. Still open:
  - [ ] Someone listens for a pulse where the recording repeats, above all in choirs and in low tuba notes.
- [x] A bass guitar with recordings in its whole range.
- [x] A large piano with all 16 strengths of touch: `musica sounds get Piano --large`.
- [x] Recordings for electric guitar, banjo, ukulele and accordion. The banjo has none above A#4.
- [ ] A solo cello, CC0: Karoryfer has one, but without vibrato. Listen to it beside the present section, then decide.
- [ ] A solo viola and a mandolin, CC0 or CC BY. None found yet.
- [ ] Muted horn and trumpet: VSCO 2 has them, but Musica does not use them yet.
- Not to be used: GeneralUser GS, Sonatina and the effects of JUCE, because of their licences.

## Left for later in the editor

- Exported PDF files hold pictures of the pages, so their words cannot be searched or copied.
- Notes cannot be written by clicking on the paper.
- Export and import of sheet music from the menu. Now they are commands: `musica export musicxml` and `musica import`.
- The sound check, `musica check --sound`. Now it is only a command. The deep check of the written music is there.
- An interactive tutorial.
- Colours from the server for names, and listening to one pattern alone.

## Left for later in the language

None of these has a word yet. Each word needs a yes from the owner first.

- Signs on notes: sfz, fp, marcato, staccatissimo, grace notes, mordent, turn, glissando and harmonics. Musica now says that it does not have them yet.
- More for the pedal of the piano: reading it from a MusicXML file. Writing it, hearing it and printing it works. The hum was measured on one grand piano, and the upright piano uses the same.
- `cresc` for everyone, and over a range: `at measure 1 to 4 cresc`.
- A word for 64th notes. `each 0.0625` works in 4/4.
- Moving a theme inside the key. `up majorSecond` makes D F# of C E, not D F.
- Keys such as D dorian.
- `a tempo`, and a `hold` that can be heard. A slow change of tempo that begins inside a measure.
- A meter for each player, and meters with groups, such as 2+3/8.
- A short last measure inside a repeat that begins with a pickup.
- A choice of the staff for a line. Now the height of its notes decides.

## Left for later in sheet music

- MusicXML does not keep these exactly: two `cresc` in a row, or `cresc` and then `dim` without a loudness word between them; a change that goes on while a line has other neighbours or another staff; a loudness word on a rest, if another word replaces it before the next note.
- Two equal notes in a dotted length, such as `{ C5 A4 } half.`, are printed as half notes with a 4. Dotted quarters would be right.

- Grace notes, ornaments other than the trill, fermatas, D.C., D.S. and coda. The language has no words for them yet.
- Repeats inside repeats are written out when they are imported.
- Import of MIDI knows plain lengths and triplets. Groups of 5, 7 or 11, and a triplet inside a triplet, are rounded to the nearest of these. Import of MusicXML keeps them exactly.
- Quarter tones, guitar tablature and figured bass.
- The handwritten font has only Western letters. A page with others, such as Persian or Russian, uses an ordinary font for them.

## Left for later in the deep check

- It does not join a tie that leads into another line of the same player.

## Left for later in playability

- The number of players, and the time to change an instrument. Musica does not know yet which person plays what.
- Harp pedals, mallets, organ pedals, and wide leaps for winds.
- The speed of winds, voices and drums was not compared with real music.

## Left for later in packages

- An interrupted download starts again from the beginning.
- Packages are commands only. The editor uses what is there, but has no menu to get one.

## Known limits of the sound

- Singers sing vowels only, and always as a choir.
- Starting in the middle leaves out notes that began before.
- SF2 and SF3: vibrato and filter movements of the font are not played.
- These instruments have no recordings yet: English horn, bass clarinet, contrabassoon, bass trombone, euphonium, mandolin and celesta.
- The Linux package needs Ubuntu 24.04 or newer, because it is built there.
- The programs are not signed, so Windows and macOS show a warning.
- FFmpeg makes the packages about 60 MB. A smaller build is planned before the first public release.
- Nobody has listened to the instruments yet.

## Measurements

Made on 2026-12-24 on one Windows PC, and in Linux containers on the same PC.

| Check | Result |
|---|---|
| Built-in sounds, Windows compared with Linux | Exactly the same |
| MIDI, Windows compared with Linux | Exactly the same |
| Start of each note, built-in synth | Within one sample, at 44.1, 48 and 96 kHz |
| Recorded instruments: every note in Musica's range | All 17 sound. Medium loudness is −28 to −31 dB for all |
| Recorded instruments: delay before a note is heard | Middle 0 to 14 ms, worst 44 ms |
| Requiem passage, 9 recorded players, 28 seconds | Rendered in 1.9 seconds |
| The 16 tuned instruments added in phase 5: every note, at three strengths | All sound. Most notes are within 5 dB of the middle, the worst 8 dB |
| Memory for the Requiem, before and after leaving out unused recordings | 651 and 515 MB, with exactly the same sound |
| Damaged SF2 files | 2,300,000 tries without a crash |
| Checking a piece of 10,000 notes in the editor, after a pause of 25 ms | 54 to 72 ms in the middle of 7 tries, 152 ms at worst |
| Loading a plan | 10,000 notes in 0.03 s, 1,000,000 in 2.4 s, so JSON stays |
| Checks for memory mistakes and thread mistakes | None in 30 tests |
| Audio callback asks for memory or waits | Impossible: Clang refuses to compile it |
| `main` with different tempos, read as MIDI by mido | Largest difference 0.44 ms |
| Turning pieces by part and by measure and back | 5,393 made-up pieces and all examples: same music, no comment lost, and the same text the second time |
| Sheet music: all 14 examples, exported and imported again | The same music |
| The 185 MusicXML files of the W3C | All give source that compiles. 172 have the same notes as in music21; the others have quarter tones, unusual ties or repeats, no meter, or cannot be read by music21 |
| Drawing the Requiem, 9 players | 1.6 seconds |
| Random text and random `main` blocks | 420,000 tries in the last run without a crash or a wrong result |

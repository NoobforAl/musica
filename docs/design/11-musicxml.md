# 11. MusicXML

MusicXML is how Musica exchanges sheet music with MuseScore, Dorico, Sibelius and Verovio. It is an **import and export format, not the internal format**.

## Status

- **[Fact]** Version **4.0** (June 2021) is the current final version, published by the W3C Music Notation Community Group. Its schema is about 626 KB of XSD.
- **[Fact]** Version 4.1 is in progress. On 2026-12-24 its GitHub milestone showed 17 closed and 4 open issues. No release date was found.
- **[Fact]** The co-chairs decided to deprecate the `score-timewise` layout in 4.1. DTD files were already deprecated in 4.0.
- MNX is the group's newer, separate format and is still a draft.

**[Decision]** Export 4.0 `score-partwise`. Import 3.x and 4.0, both plain and compressed. Never export timewise.

**Built** on 2026-12-24: `musica export musicxml`, `musica score` and `musica import`. What is left is in [open checks](../open-checks.md#left-for-later-in-sheet-music).

## Why not use it internally?

| Musica needs | MusicXML |
|---|---|
| Parameterised patterns | None |
| Arrangements of pieces with different tempos | None |
| Exact fractional time | Integers per quarter note |
| Audio clips and mix settings | Very limited |
| One way to say each thing | Often several |

## Tools

| Tool | Language, licence | Use |
|---|---|---|
| **Our own reader and writer** | Go | **Chosen.** A small tree of elements, `internal/musicxml` |
| **go-muse/musicxml** | Go, MIT | **Tests only:** checks every exported file. Typed 4.0 model generated from the official XSD, validation, `.mxl` support, standard library only |
| **webern/mx** 0.7.6 | C++20, MIT | Not suitable: exporting belongs on the Go side |
| **music21** | Python, BSD | Independent checker in tests |
| **W3C musicxmlTestSuite** | MIT | 185 files covering pitches to lyrics, plus damaged files found in the wild |
| **Verovio** | LGPL-3.0 | Draws the score |

**[Fact]** `go-muse/musicxml` describes itself as pre-1.0, developed with substantial AI assistance, and advises evaluation before production use. It [passed the W3C suite](../phase1/experiments.md#go-musemusicxml-022) in our test on 2026-12-24. Because it is young, it only checks our files. It is unrelated to this project despite its name, and is one more example of the naming problem.

## How Musica maps to MusicXML

| Musica | MusicXML | Note |
|---|---|---|
| Piece | `score-partwise` | |
| Part | `part` and `score-part` | |
| Bar | `measure` | A pickup uses `implicit="yes"` |
| View | Always written `score-partwise` | Musica's own view does not matter |
| `C#4` | `step` C, `alter` 1, `octave` 4 | Spelling is kept |
| Sharps and flats to print | `accidental` | **Required.** Verovio does not work it out from `alter`; without it, C# is printed as C |
| Beams | `beam` | Also required. Group within a beat |
| `quarter.` | `type` quarter, one `dot`, plus `duration` | Both the written and the sounding length are required |
| Tuplet | `time-modification` and `tuplet` | |
| `tie` | `tie` (sound) **and** `tied` (drawing) | Omitting one is a common mistake |
| Chord | Following notes carry `chord` | |
| Voices | `voice`, with `backup` to rewind | |
| Staves | `staves`, `staff` | |
| Slur, hairpin | `slur`, `wedge` | Start and stop pairs, numbered. A slur over more than 4 measures is cut at the bar lines. After a hairpin, the loudness word is printed even if it is the same as before |
| Dynamics | `dynamics` in `direction` | |
| Tempo | `metronome` **and** `sound tempo` | One is drawn, the other plays |
| `repeat` with endings | `barline` with `repeat` and `ending` | Only when aligned with bars |
| Written transposition | `transpose` | See below |
| Words | `lyric` with `syllabic`, `text` and `extend` | One `number` for each verse |
| Credits | `identification`: `creator`, `rights`, `source`, `relation` | The rest in `miscellaneous` |
| `gate`, `sound` | `attack` and `release` where possible | Often ignored by other programs |

**Lost on export:** pattern names and parameters (the notes are kept), arrangements, clips, layers, gain and pan. Musica lists these in its export report.

### Time

MusicXML durations are integers, counted in `divisions` per quarter note. Musica uses exact fractions.

1. Collect the denominators of all durations in the part.
2. Use their least common multiple to choose one `divisions` value for the whole part. The specification recommends a single value for compatibility.
3. Keep it at or below **16,383**, the limit given in the schema for MIDI compatibility. If a piece exceeds that, change `divisions` at a bar line and warn.

Example: sixteenths, triplet eighths and septuplet eighths in one part need 4, 3 and 7 divisions, so `divisions` is 84. Every note is then exact.

### Transposition

`transpose` states what to add to the **written** pitch to reach the **sounding** pitch. Musica source holds sounding pitch, so export does the reverse: write the transposed note and declare the way back.

| Instrument | Musica source | Written | `transpose` |
|---|---|---|---|
| B♭ clarinet | Bb4 | C5 | `diatonic` −1, `chromatic` −2 |
| Guitar | E2 | E3 | `chromatic` 0, `octave-change` −1 |

Key signatures must be transposed too.

## Import

Import produces **readable Musica source**, not only an IR.

1. Accept `.musicxml`, `.xml` and `.mxl`. An `.mxl` is a zip whose `META-INF/container.xml` names the main file.
2. Turn off external entities, and limit size and nesting.
3. Convert to Music IR, keeping voices and staves.
4. Write formatted `.muse`.
5. Report everything not understood, with its bar number.

Finding repeated patterns automatically is appealing but is **not** in scope for phase 7.

Imported files often have bars of the wrong length. Import must continue, flag the bar and keep the notes.

## What survives a round trip

Musica → MusicXML → Musica gives the same music for all examples: notes with their spelling, lengths, tuplets, ties, chords, layers, meters, keys, tempos, loudness, articulations, repeats with endings, sung text, sections and credits.

Through MIDI, only what is heard survives: which keys are pressed, when, for how long and how hard. Spelling, layers and repeats are guessed or written out.

| Program | Reads our files | Checked |
|---|---|---|
| Verovio 6.5.0 | Yes | All examples, some pages looked at |
| music21 | Yes | Compared by program |
| MuseScore, Dorico, Sibelius | Not known | [Not tried yet](../open-checks.md) |

## The handwritten page

`musica score --handwritten`, and the first view in the editor, draw the page with the fonts Petaluma and Petaluma Script. Then `internal/engrave/hand.go` makes it uneven, as a pen does: lines are not quite straight, beams differ in thickness, and note heads and signs are turned and moved a little. The same shape always gets the same unevenness.

## Interoperability

User reports describe text and page-size changes in MuseScore round trips, tuplet trouble in Dorico, and visible differences between programs. This evidence is anecdotal and tied to particular versions. The practical conclusions:

- Export **no layout** beyond breaks the user asked for. Let the receiving program lay out the page.
- Test in at least MuseScore and Verovio for every release, and in Dorico and Sibelius when possible.
- Do not promise a perfect round trip through another program. Promise it only for Musica → MusicXML → Musica, for a listed subset.

**[Fact]** Verovio reads `.mxl` files only in simple single-file form, so pass it uncompressed XML.

## Tests

| Test | Pass condition |
|---|---|
| Schema | Every exported file validates against the 4.0 XSD |
| Round trip | Musica → XML → Musica gives the same notes, spelling, rhythm, voices, ties and dynamics |
| W3C suite | No crashes; expected results recorded for each file |
| Cross-check | music21 reads the same pitches and durations |
| Visual | Verovio SVGs reviewed by a person when they change |
| Real programs | Opens in MuseScore without a corruption warning |

## Sources

[MusicXML 4.0](https://www.w3.org/2021/06/musicxml40) · [4.0 changes](https://www.w3.org/2021/06/musicxml40/version-history/40/) · [Schema](https://www.w3.org/2021/06/musicxml40/listings/musicxml.xsd/) · [Duration and transposition tutorial](https://www.w3.org/2021/06/musicxml40/tutorial/midi-compatible-part/) · [Compressed files](https://www.w3.org/2021/06/musicxml40/tutorial/compressed-mxl-files/) · [4.1 progress](https://www.w3.org/community/music-notation/2026/08/11/musicxml-progress-update-august-11-2026/) · [Repository](https://github.com/w3c-cg/musicxml) · [Test suite](https://github.com/w3c-cg/musicxmlTestSuite) · [go-muse/musicxml](https://github.com/go-muse/musicxml) · [webern/mx](https://github.com/webern/mx) · [Verovio input formats](https://book.verovio.org/toolkit-reference/input-formats.html) · [Dorico and Finale comparison](https://forums.steinberg.net/t/how-reliable-musicxml-is-a-comparison-of-a-dorico-file-and-its-musicxml-produced-in-dorico-opened-in-dorics-and-finale/122186) · [MuseScore round-trip report](https://musescore.org/en/node/351267)

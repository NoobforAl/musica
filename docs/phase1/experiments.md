# Experiment results

Phase 1 experiments S2 to S5, run on 2026-12-24. The test programs were throwaway and are not in the repository. S1 is the [musician test](README.md), which has not been run yet.

| | Question | Result | Still needs people |
|---|---|---|---|
| S2 | Is sfizz good enough? | **Passes** every measurement | A musician must listen |
| S3 | Does fingering analysis work? | **Passes**, after one rule was corrected | Players must review the passages |
| S4 | Does exact time hold up? | **Passes** | No |
| S5 | Is the notation acceptable? | **Passes**, if the exporter writes accidentals and beams | A musician must read it |

## S2: sfizz

One phrase for violin (21 notes, G3 to D6) and one for piano (33 notes, A0 to C7, chords up to six notes), with recordings from VSCO 2 (CC0).

| Check | Violin | Piano |
|---|---|---|
| Rendered three times | Identical | Identical |
| Windows compared with Linux | Largest difference −140 dB | −137 dB |
| Missing notes | 0 of 21 | 0 of 33 |
| Tuning: middle, worst | 0, 26 cents | 2, 14 cents |
| Delay before a note is heard: middle, worst | 1, 19 ms | 5, 7 ms |

Each note was checked by rendering the phrase without it; the difference is exactly that note.

- Windows and Linux are not bit for bit the same, but far below what anyone can hear. **Tests on different systems must compare with a tolerance.**
- The tuning and delays probably come from the recordings: sfizz's own tuning error with a pure tone is below 0.5 cents.
- The engine now builds on Linux, and all its tests pass there too. Two problems were found and fixed: a build setting, and a noise test that was too strict about tiny tuning differences.

**Decision:** keep sfizz.

## S3: fingering

A prototype searched for a way to play each piece: which string and fret, or which hand.

| Test | Result |
|---|---|
| [40 passages](../../testdata/playability/passages.toml) written for this test: 20 playable, 20 impossible | All as expected |
| Guitar: 360 recordings of real players, 62,476 notes ([GuitarSet](https://zenodo.org/records/3371780), CC BY 4.0) | **None** called impossible |
| Guitar: soft warnings, in 120 of those recordings | 29 of 11,813 moments (0.25%), all about wide stretches |
| Piano: 9 published pieces or movements (Chopin, Joplin, Mozart, Schoenberg, Clara Schumann) | None of 2,390 moments called impossible; 6 soft warnings |

The real recordings matter most. The 40 passages were written by the same author as the prototype, so they could share its mistakes.

**One rule was wrong.** The first version called a chord in Schoenberg's op. 19 no. 6 impossible, because it counted held notes as fingers. The pianist holds them with the pedal. So on piano:

- only notes **struck together** can prove something impossible;
- held notes can lead to a soft warning at most.

**Not covered:** the guitars in GuitarSet may differ from Musica's classical guitar, bowed and wind instruments were not tested, and speed limits rest on one made-up passage. The 0.25% says how often the stretch limit is too strict for these players, not how many real problems it finds.

**Decision:** continue as planned, with the corrected rule in [playability](../design/06-linter-playability.md).

## S4: exact time

| Check | Result |
|---|---|
| Tuplets nested up to five deep, added note by note over up to 10,000 measures | Exactly right |
| The same with a common MIDI clock (960 ticks) | Three-deep tuplets ended 625 quarter notes away |
| 200,000 random lines compared with unlimited precision | 0 wrong, 0 too large |
| Largest numbers, in measure 10,000 | Ten different unfinished tuplet sizes (3 to 31) fit in 64 bits. Twelve (3 to 41) do not, and this is reported |
| Tempo change from 60 to 180 over 10,000 measures | At most 0.0000002 samples away from the 200-bit result |
| The same, by adding note lengths | 1,333 samples late |

**Decision:** keep 64-bit fractions, with an overflow check on every calculation. Turn positions into seconds with the [formula](../spec/meaning.md#time-in-seconds), never by adding.

## S5: notation

Three pages as MusicXML, drawn by Verovio 6.5.0: a small piano piece written by hand, and eight measures of the [Requiem](../../examples/07-requiem.muse) for strings and organ, and for choir with words. The last two were made from the Musica source.

| Check | Result |
|---|---|
| Valid MusicXML 4.0 | All three |
| Read by music21, a separate program | Same number of notes; every measure is full; all 96 syllables present |
| Looked at as a picture | **Two problems, now understood** |

1. **Sharps were missing.** C sharp was printed as C. The pitch was right in the file, but Verovio draws an accidental only if the file also has an `accidental` element.
2. **No beams.** Every eighth had its own flag. Verovio needs `beam` elements.

After adding both, the pages look like normal sheet music. No automatic check noticed either problem, because the files were valid. **Exported pages must also be compared as pictures.**

### go-muse/musicxml 0.2.2

| W3C test suite, 185 files | Result |
|---|---|
| Read | 184. The other one is invalid on purpose |
| Same after writing and reading again | All 184 |
| Judged valid | 181. The other three have real mistakes in them |

It needs only Go's standard library, and its licence is MIT.

**Decision:** use Verovio, and `go-muse/musicxml` for reading and writing, behind our own package so that it can be replaced.

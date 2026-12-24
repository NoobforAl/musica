# Phase 7: Notation and Interoperability

| | |
|---|---|
| **Complexity** | High |
| **Relative effort** | 3 |
| **Depends on** | Phase 4; experiment S5. Uses clefs and transposition from phase 5 |
| **Unlocks** | Score previews in phase 8 |

## Objective

Produce readable sheet music, and exchange scores with other programs.

## Scope

MusicXML in and out, MIDI in, and score drawing through Verovio. See the [MusicXML design](design/11-musicxml.md).

## Features

- `muse export musicxml` (4.0, partwise), with a report of anything lost.
- `muse score`: SVG for a full score or a single part.
- `muse import` for MusicXML, `.mxl` and MIDI, giving formatted `.muse` source.
- Printed words with verses, credits in every export, grace notes, ornaments, fermatas, tremolo.
- D.C., D.S., coda; piano staves; percussion notation.
- Concert-pitch and transposed scores.

## Technical tasks

| # | Task | Folder | Needs |
|---|---|---|---|
| 1 | Test `go-muse/musicxml` against the W3C suite; adopt it or write our own | `export/musicxml` | |
| 2 | Notation step: beams, splitting notes at bar lines, rests, clefs | `export/musicxml` | |
| 3 | Export core: notes, voices, tuplets, ties, dynamics | `export/musicxml` | 1, 2 |
| 4 | Transposition, including keys | `export/musicxml` | 3 |
| 5 | Repeats, endings and navigation marks | `ir`, `export/musicxml` | 3 |
| 6 | Words: two on one note, printing; test with choir musicians | `syntax`, `ir` | |
| 7 | Ornaments, grace notes, fermatas | `syntax`, `ir` | |
| 8 | Verovio as an external program | `export` | 3 |
| 9 | MusicXML import | `importer/musicxml` | 3 |
| 10 | MIDI import with rhythm rounding and spelling guesses | `importer/midi` | |

## Architectural decisions

- Never drop credits silently; the export report lists what a format cannot hold.
- Export from the Music IR, never from the Performance Plan.
- Export pieces, not arrangements.
- Leave page layout to the receiving program.
- Verovio stays a separate program, which keeps its LGPL code apart.
- Import always produces source the user can edit.

## Recommended libraries

`go-muse/musicxml` if it passes; Verovio 6.5; MusicXML 4.0 XSD; music21 for tests.

## Deliverables

- Export, import and score commands.
- A compatibility table for MuseScore, Verovio, Dorico and Sibelius.
- A list of what survives a round trip.

## Testing strategy

- Validate every export against the schema.
- Muse → MusicXML → Muse on all examples.
- W3C test suite (185 files) for import.
- music21 comparison of pitches and durations.
- Human review when a drawn score changes.
- Unsafe input: XML entities, very large files, damaged zip files.

## Acceptance and exit criteria

- [ ] All examples export valid MusicXML and open in MuseScore without a corruption warning.
- [ ] The listed subset survives a round trip exactly.
- [ ] No crash on the W3C suite.
- [ ] A string quartet page is judged readable by players.
- [ ] A clarinet part has correct notes **and** key signature.
- [ ] A four-part choral excerpt with lyrics is written in Muse and drawn correctly.
- [ ] Importing a real MuseScore file gives source that compiles, or a clear list of problems.

## Milestones

1. A melody in MuseScore. 2. Piano. 3. Quartet. 4. Import. 5. Choir with lyrics.

## Risks

| Risk | Response |
|---|---|
| Programs interpret MusicXML differently | Test each; keep exports simple |
| Lyrics clutter the source | Test designs with users first |
| Imported source is hard to read | Aim for correct first; do not guess patterns |
| MIDI import guesses badly | Show the settings used; let the user change the grid |
| MusicXML 4.1 arrives during the work | Stay on 4.0 |

## Parallel work

Export (3 to 5), language additions (6, 7) and MIDI import (10) are separate. This phase can run beside phase 6 or 8.

## Deferred

PDF output, LilyPond export, ABC, MEI, MNX, manual layout, figured bass, guitar tablature.

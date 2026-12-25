# 01. Requirements Review

What the original brief gets right, what this blueprint changes, and what was missing.

Labels used across these documents:

| Label | Meaning |
|---|---|
| **[Fact]** | Checked against a source during this research (December 2026). Sources are in [02-research.md](02-research.md). |
| **[Background]** | General engineering or music knowledge, not re-checked for this study. |
| **[Decision]** | An architectural recommendation. |
| **[Assumption]** | Believed, but needs validation. |
| **[Open]** | Not decided. |

## Vision

Musica is a declarative text language for composing music. One source produces sound, MIDI, sheet music and an analysis of whether people can play it. Its users are musicians first.

Much of this exists separately: LilyPond engraves, TidalCycles generates patterns, Alda plays text scores. The distinctive part is **playability analysis tied to exact source locations**, so the roadmap validates it early rather than leaving it to the end.

## Changes to the original proposal

| # | Original idea | Change | Why |
|---|---|---|---|
| 1 | One Music IR feeds every backend | Two levels: symbolic **Music IR** and flat **Performance Plan** | Notation needs symbols (ties, spelling, repeats). An audio engine needs absolute times. One format serving both does each badly. |
| 2 | C++ consumes a binary Music IR | C++ sees only the Performance Plan | The engine never learns about bars, keys or patterns, so the language can change without touching C++. |
| 3 | Pattern and Function are separate concepts | One concept: **`pattern`**, with optional parameters | A pattern is a function with no parameters. Musicians already know the word. |
| 4 | Score is something the user declares | A score is a **view** generated from a piece | Declaring both would duplicate the same notes. |
| 5 | Main is a special construct | `main`, which is optional | A piece must play without one. |
| 6 | Playability in late phases | Feasibility prototype in phase 1, basic checks in the MVP | It is the riskiest and most valuable claim. |
| 7 | Numeric confidence on diagnostics | Three classes: `proven`, `likely`, `hint` | A number such as 0.73 implies calibration that we do not have. |
| 8 | Unplayable notes are errors | A warning by default; a profile can promote it | The music is valid and still renders. It may be meant for a sampler. |
| 9 | Instruments and samples packaged together | Metadata and audio assets ship separately | Free orchestral sample repositories are measured in gigabytes **[Fact]**. |

## Missing requirements

The brief uses Mozart's Requiem as its complexity benchmark. That work needs several things the brief never lists.

**Needed for the language core**

- Pickup (incomplete) first bars.
- Several voices on one staff, and several staves per part (piano, organ).
- Ties as distinct from slurs.
- Bar checks, so an incorrect bar is reported where it occurs.
- A rule for **sounding versus written pitch**. Guitar is written an octave above where it sounds, and a B♭ clarinet a tone above. Source files need one answer.
- A language version in each project, so old pieces keep compiling.

**Needed for orchestral and choral work**

- Lyrics aligned to notes, including melismas and hyphenation.
- Grace notes, trills, turns, tremolo and fermatas.
- First and second endings, D.C., D.S. and coda.
- Divisi, solo/tutti and players who change instrument.
- Unpitched percussion mapping.
- Figured bass (late, notation only).

**Needed for production**

- Swing and humanisation, with a fixed seed so renders stay reproducible.
- Tuning reference and microtonal tuning.
- Loudness and true-peak reporting.

**Needed for adoption**

- MusicXML and MIDI **import**. Musicians have existing work and will not retype it.
- Diagnostics in musical language, and ideally translatable.
- Usability tests with real musicians. The project's central assumption is about them.

## Conflicts and how they are resolved

| Conflict | Resolution |
|---|---|
| `C4` is a pitch, but in LilyPond `c4` is a quarter-note C | Lengths are words or letters after a space: `C4 quarter`, `C4 q` |
| `A4` could be a pitch or an augmented fourth | Intervals spell it `aug4`; `A4` is always a pitch |
| "Repeat for 30 seconds" inside a score with bars | Resolved once against the piece's own tempo map into a whole number of iterations or an explicit cut |
| Independent tempos versus a single MIDI tempo map | MIDI exports per piece by default. Mixed-tempo arrangements are re-timed, with a warning |
| Custom instruments are flexible versus packages are safe | Instruments are data. Packages contain no executable code |
| Real-time safety versus Go's garbage collector | Audio runs in a separate C++ process |

## Assumptions to test

| ID | Assumption | Tested in |
|---|---|---|
| A1 | Musicians who do not program can read and edit Musica source | Phase 1, spike S1 |
| A2 | sfizz gives acceptable sound and repeatable offline output | Phase 1, spike S2 |
| A3 | Guitar and piano feasibility can be computed quickly with few false alarms | Phase 1, spike S3 |
| A4 | Exact rational time stays within 64-bit integers on real scores | Phase 1, spike S4 |
| A5 | Generated MusicXML engraves well enough without manual layout | Phase 1, spike S5 |

## The name

**[Fact]** Muse Group owns MuseScore, Audacity, Ultimate Guitar, StaffPad and MuseHub. MUSESCORE is a registered US trademark covering music software, and a MUSE GROUP application was filed in 2021 (its current status was not confirmed). Other projects are also called Muse, including Hack Club's JavaScript *music language* and an embeddable Rust scripting language.

**[Decision]** Since 2026-12-26 the language is called **Musica**, and no longer Muse. The word is easy for musicians in many languages. The technical name is `musicalang`, because `musica` alone is taken nearly everywhere. Files keep the ending `.muse`, and the settings stay in `muse.toml` and `muse.lock`, so old pieces work as before.

The name is a common word, so it is hard to find with a search and hard to protect. It is also close to MusicLang, a Python project. Do a proper trademark check before any public release. This is a risk flag, not legal advice.

# Phase 1: Validation and Specification

| | |
|---|---|
| **Complexity** | Medium |
| **Relative effort** | 1 (the unit for other phases) |
| **Depends on** | Nothing |
| **Unlocks** | Everything |

**Status (2026-12-24):** S2 to S5 are done, with [results](phase1/experiments.md). The specification is drafted. The [musician test](phase1/README.md) (S1) is ready and waits for musicians.

## Objective

Find out whether the riskiest ideas work **before** building on them, then freeze a small language specification.

## Scope

Five short experiments, a specification, and the owner's decisions. Prototype code is thrown away.

## Experiments

| ID | Question | Method | Pass | If it fails |
|---|---|---|---|---|
| **S1** | Can musicians read and write Muse? | 5 to 8 musicians. On paper or in a plain editor: read a piece, fix a wrong bar, write 8 bars from sheet music. Compare `C4 quarter`, `C4 q` and `C4 1`, and the same piece by measure and by part | At least 80% read it correctly; most finish the writing task with only a one-page guide | Redesign the syntax and repeat. If a second round fails, reconsider the product |
| **S2** | Is sfizz good enough? | Render the same phrase on piano and violin several times, on Windows and Linux | Identical output on one platform; no missing notes; acceptable to a musician | Try liquidsfz, then FluidSynth |
| **S3** | Does fingering analysis work? | Test guitar and piano feasibility on 20 known-playable and 20 impossible passages | All impossible passages found; no playable one called `proven` impossible | Limit the MVP to range and string-count checks |
| **S4** | Does exact time hold up? | Work through nested tuplets and a long tempo ramp | Fits in 64 bits; no drift over 10,000 bars | Use arbitrary-precision fractions |
| **S5** | Is the notation acceptable? | Hand-write MusicXML for a piano piece and a quartet page; draw with Verovio. Try `go-muse/musicxml` on the W3C suite | A musician would read from it | Rely on export to MuseScore for final scores |

S1 matters most. Run it first.

## Technical tasks

1. Prepare S1 materials: one-page guide, reading and writing tasks, a scoring sheet.
2. Run the five experiments and write a one-page result for each.
3. Update the [language design](design/03-language.md) from S1.
4. Write `docs/spec/`: lexical rules, grammar, types, bar rules, repeats, time and diagnostics.
5. Collect 10 example pieces, and at least 30 invalid snippets with their expected messages.
6. Choose reference works and confirm the licence of each encoding.
7. Record results in [decisions](design/07-decisions.md).

## Architectural decisions

- Final syntax for notes, durations and octaves.
- Confirmed sampler, engraver and time representation.
- A plan for the new name.

## Recommended libraries

For throwaway tests only: sfizz, miniaudio, Verovio, music21, `go-muse/musicxml`.

## Deliverables

- Five experiment reports.
- Language specification v0.1.
- Example and invalid-source collection.
- Updated decisions.

## Testing strategy

Two people independently interpret each specification example. Any disagreement is an ambiguity to fix.

## Acceptance and exit criteria

- [ ] S1 passes, or the redesigned syntax passes.
- [x] S2 to S5 each have a [recorded result](phase1/experiments.md) and decision. A musician still has to listen (S2) and read the pages (S5).
- [x] Every example can be derived from the written grammar.
- [ ] Every invalid snippet has an agreed message. 48 have a [proposed](spec/messages.md) one.
- [x] Project licence chosen: Apache-2.0.

**Do not start phase 2 until S1 and S4 are settled.** S2, S3 and S5 may overlap with phase 2.

## Milestones

1. S1 finished. 2. All experiments reported. 3. Specification v0.1 frozen.

## Risks

| Risk | Response |
|---|---|
| Testers are friends and too kind | Score completed tasks, not opinions |
| Prototype code gets reused | Keep it outside the repository |
| The specification grows | Specify only the MVP; list other ideas as reserved |

## Parallel work

All five experiments can run at the same time. The specification waits for S1 and S4.

## Deferred

Production code, instrument syntax details, lyrics, packages, editor support.

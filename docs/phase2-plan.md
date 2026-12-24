# Phase 2: Compiler Core and Music IR

| | |
|---|---|
| **Complexity** | High |
| **Relative effort** | 3 |
| **Depends on** | Phase 1: specification, S1, S4 |
| **Unlocks** | Phase 3 |

**Status (2026-12-24): built.** The owner chose to start before the musician test, so the language can still change. Not checked yet: macOS, because the CI file has not run anywhere.

## Objective

Turn a single `.muse` file into a correct Music IR, with error messages a musician understands.

## Scope

One file, one or more pieces, no sound yet.

## Features

- Notes, rests, chords, ties, dots, tuplets, slurs, voices.
- Key, metre and tempo, including changes and ramps; pickup bars and bar checks.
- Dynamics and basic articulations.
- Lengths as words, letters, beats or `each`; notes that share a measure.
- `measure` and `part`, stored as the same cells; `then`, `also`, `same`.
- `use` for short names; `sings` with syllable checks; `language`; `credits`.
- `repeat N`, without endings.
- Commands: `muse init`, `muse check`, `muse fmt`, and a debug dump of the IR.

## Technical tasks

| # | Task | Folder | Needs |
|---|---|---|---|
| 1 | Set up the Go module and CI on three platforms | | |
| 2 | Source positions and diagnostics printer | `source`, `diag` | 1 |
| 3 | Fractions, metre map, tempo map | `timing` | 1 |
| 4 | Pitch, interval, key, scale | `theory` | 1 |
| 5 | Lexer | `syntax` | 2 |
| 6 | Parser that keeps comments and recovers after errors | `syntax` | 5 |
| 7 | Formatter | `format` | 6 |
| 8 | Music IR, cached durations, cursor, JSON dump | `ir` | 3, 4 |
| 9 | Names, types, bar lengths; build the IR | `sema` | 6, 8 |
| 10 | Command line | `cmd/muse` | 7, 9 |

## Architectural decisions

- Immutable IR nodes; every node has a source location.
- `ir` does not depend on `syntax`.
- One cell for each player and measure, whichever view was used. See [views and model](design/12-views-and-model.md).
- Diagnostic codes are permanent once released.
- All errors in a file are reported, up to a limit.

## Recommended libraries

Go standard library first. A small command-line library is optional. No parser generator.

## Deliverables

- `muse check`, `muse fmt` and `muse init` for Windows, macOS and Linux.
- [Music IR reference](spec/music-ir.md).
- [Diagnostic catalogue](spec/messages.md).

## Testing strategy

- Golden files for trees, IR and messages.
- Fuzz the parser: no crash or hang for any input.
- Property tests: a bar's durations sum to its length; the formatter never changes the IR; formatting twice changes nothing.
- Compare time conversion with high-precision arithmetic.
- Cursor results equal a fully expanded copy.

## Acceptance and exit criteria

- [x] All valid phase 1 examples within scope compile; all invalid ones give the agreed message. All 64 invalid examples match word for word.
- [x] A wrong bar is reported at that bar, and later bars are still checked.
- [x] Nested tuplets and septuplets are exact.
- [x] No fuzzing crash in an extended run: nine minutes, 2 million tries, no crash and no hang. The 317 unusual inputs it found check in 0.2 seconds together.
- [ ] IR output is identical on all three platforms. Windows and Linux are; macOS is not checked.
- [x] A 10,000-note piece checks in under 200 ms on an ordinary laptop. It takes about 60 ms.
- [x] A two-part Bach invention is written in Muse and compiles: [Invention No. 1](../examples/11-bach-invention.muse). Its 466 notes match an independent edition.

## Milestones

1. A melody parses and formats. 2. Bar checks work. 3. The IR dump is stable. 4. The Bach invention compiles.

## Risks

| Risk | Response |
|---|---|
| Error recovery produces misleading follow-on errors | Recover at `measure` and closing braces; test with several errors in one file |
| IR shape is wrong for later phases | Hand-write IR examples for repeats with endings and for an arrangement before freezing it |
| Fraction overflow | Detect and report it |

## Parallel work

Tasks 3 and 4 are independent of 5 to 7. They meet at task 9.

## Beyond the plan

The examples need patterns, patterns from other files, sections and different endings, so these work already.

## Deferred

- Sound and lint rules, such as P201.
- `main` and custom instruments: they are read and their names are checked, but their settings do nothing yet.
- Other instrument names come from a fixed list in `internal/instrument`.
- Turning a measure-by-measure file into parts and back.

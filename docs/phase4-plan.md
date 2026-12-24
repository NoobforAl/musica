# Phase 4: Reuse, `main` and the MVP

| | |
|---|---|
| **Complexity** | High |
| **Relative effort** | 3 |
| **Depends on** | Phase 3 |
| **Unlocks** | Phases 5, 7 and 8 |
| **Status** | Built on 2026-12-24. Open: musicians have not tried it yet |

## Objective

Make Muse worth using instead of a plain text score: reusable patterns, several pieces together, and the first playability warnings. This completes the **MVP (v0.1)**.

## Scope

Multiple files in one project. No remote packages.

## Features

- `pattern` with inputs and defaults; patterns using patterns.
- `up`, `down`, `stretched`, `reversed`, `mirrored`.
- `repeat` with endings; `section` and `order`.
- `pluck` for guitar, with the [built-in chord shapes](spec/instruments.md#guitar-chord-shapes).
- `use` for other files, and `muse.toml` with authors and licence.
- `muse view`, and `muse fmt --by part` or `--by measure`.
- `main` and `play`: start by measure, second or relative position; volume, pan, repeat, `for` with `cut`; shared or own tempo.
- `muse lint` and `muse explain` with proven checks: range, too many notes, guitar string conflicts.
- A diagnostic inside a pattern also shows the call that caused it.

## Technical tasks

| # | Task | Folder | Needs |
|---|---|---|---|
| 1 | IR nodes: `Instance`, `Transform`, endings | `ir` | |
| 2 | Pattern checking, circular-call detection, shared bodies | `sema` | 1 |
| 3 | Pitch and interval expressions | `sema`, `theory` | 2 |
| 4 | Imports and project file | `project`, `sema` | |
| 5 | Time-limited repeats | `timing`, `sema` | 1 |
| 6 | Arrangements in IR and performer | `ir`, `perform` | |
| 7 | MIDI export for arrangements, with re-timing warning | `export/midi` | 6 |
| 8 | Rule runner, certainty, `allow` with reason | `lint` | 1 |
| 9 | Range, note-count and guitar string rules | `lint/playability` | 8 |
| 10 | Tutorial and examples | `docs`, `examples` | All |

## Architectural decisions

- No recursion. An event limit protects against huge expansions.
- An arrangement never changes a piece.
- Playability findings are warnings unless the user promotes them.
- Time-limited repeats use the piece's own tempo.

## Recommended libraries

`BurntSushi/toml`, already set up; see [packages](dependencies.md). Nothing else new.

## Deliverables

- **Muse v0.1**, with installers, a tutorial and at least 10 example pieces.
- The [examples](../examples/README.md) for this phase, all playable.

## Testing strategy

- Compare pattern results with hand-written equivalents.
- Every example, turned to the other view and back: same IR, and the same text after the first time.
- Zero, one and many repetitions; limits that fall exactly on, just before and just after a boundary.
- Transposition keeps spelling: up a fifth from F♯ gives C♯, not D♭.
- Playing a piece alone and inside an arrangement at the same tempo gives the same events, apart from start, gain and pan.
- Playable and impossible passages from S3.
- **User test:** repeat S1 with working software.

## Acceptance and exit criteria

- [x] Example 04 plays, and each composition in it plays alone.
- [x] "Impossible" gives the documented warning; the E minor chord does not.
- [x] The Requiem example changes view and back without any difference.
- [x] No false `proven` finding on the reference pieces: `muse lint` gives no warning on the 12 examples.
- [x] A pattern calling itself is rejected with a clear message.
- [x] Nested repeats beyond the event limit stop quickly and clearly.
- [ ] At least 5 musicians write an original piece of 16 bars or more, with two parts, using only the tutorial.

Everything ticked was tested on Windows. macOS and other open checks are in [open checks](open-checks.md).

**Decision point.** Look at the user test before going further. If musicians do not return to Muse by choice, fix that before starting phase 5.

## Milestones

1. Patterns. 2. `use` for files. 3. `main`. 4. First lint warning. 5. v0.1.

## Risks

| Risk | Response |
|---|---|
| `own tempo` confuses users | Watch for it in tests; simplify if needed |
| Pattern errors are hard to follow | Always show both locations |
| Requests to add conditions and variables | Collect real cases first |

## Parallel work

Patterns (1 to 3), arrangements (6, 7) and lint (8, 9) are largely separate once the IR nodes are agreed.

## Deferred

User-defined instruments, fingering analysis, theory rules, sheet music, audio clips, editor support, remote packages, chords by name and `strum`.

# Phase 4: Reuse, Arrangements and the MVP

| | |
|---|---|
| **Complexity** | High |
| **Relative effort** | 3 |
| **Depends on** | Phase 3 |
| **Unlocks** | Phases 5, 7 and 8 |

## Objective

Make Muse worth using instead of a plain text score: reusable phrases, several pieces together, and the first playability warnings. This completes the **MVP (v0.1)**.

## Scope

Multiple files in one project. No remote packages.

## Features

- `phrase` with typed parameters and defaults; phrases calling phrases.
- `transpose`, `stretch`, `reverse`, `invert`.
- `repeat` with endings; `repeat for`, with `whole` and `cut`.
- Local imports and `muse.toml`.
- `arrangement`: start by bar, second or relative position; gain, pan, repeat; follow or own tempo.
- `muse lint` and `muse explain` with proven checks: range, too many notes, guitar string conflicts.
- A diagnostic inside a phrase also shows the call that caused it.

## Technical tasks

| # | Task | Folder | Needs |
|---|---|---|---|
| 1 | IR nodes: `Instance`, `Transform`, endings | `ir` | |
| 2 | Phrase checking, circular-call detection, shared bodies | `sema` | 1 |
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

A maintained Go TOML parser. Nothing else new.

## Deliverables

- **Muse v0.1**, with installers, a tutorial and at least 10 example pieces.
- The "Evening" and "Impossible" examples from the [language design](design/03-language.md).

## Testing strategy

- Compare phrase results with hand-written equivalents.
- Zero, one and many repetitions; limits that fall exactly on, just before and just after a boundary.
- Transposition keeps spelling: up a fifth from F♯ gives C♯, not D♭.
- Playing a piece alone and inside an arrangement at the same tempo gives the same events, apart from start, gain and pan.
- Playable and impossible passages from S3.
- **User test:** repeat S1 with working software.

## Acceptance and exit criteria

- [ ] The "Evening" example plays, and each piece in it plays alone.
- [ ] "Impossible" gives the documented warning; the E minor chord does not.
- [ ] No false `proven` finding on the reference pieces.
- [ ] A phrase calling itself is rejected with a clear message.
- [ ] Nested repeats beyond the event limit stop quickly and clearly.
- [ ] At least 5 musicians write an original piece of 16 bars or more, with two parts, using only the tutorial.

**Decision point.** Look at the user test before going further. If musicians do not return to Muse by choice, fix that before starting phase 5.

## Milestones

1. Phrases. 2. Imports. 3. Arrangements. 4. First lint warning. 5. v0.1.

## Risks

| Risk | Response |
|---|---|
| `tempo own` confuses users | Watch for it in tests; simplify if needed |
| Phrase errors are hard to follow | Always show both locations |
| Requests to add conditions and variables | Collect real cases first |

## Parallel work

Phrases (1 to 3), arrangements (6, 7) and lint (8, 9) are largely separate once the IR nodes are agreed.

## Deferred

User-defined instruments, fingering analysis, theory rules, sheet music, audio clips, editor support, remote packages, `voicing` and `strum`.

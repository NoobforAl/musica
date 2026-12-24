# Phase 6: Playability and Music Analysis

| | |
|---|---|
| **Complexity** | Very High |
| **Relative effort** | 4 |
| **Depends on** | Phase 5 (mechanism data); experiment S3 |
| **Unlocks** | Chords by name |

## Objective

Deliver Muse's distinguishing feature: trustworthy advice on whether people can perform the music.

## Scope

Six mechanism families, player profiles, arrangement checks and optional theory rules. Ship one family at a time.

## Features

- Fingering analysis for `fretted` and `keyboard`, then `bowed`, `wind`, `limbs` and `voice`.
- Profiles: beginner, intermediate, advanced, professional, custom.
- Arrangement checks: number of players, instrument changes, crowded registers.
- Optional rules: voice leading, key consistency, large leaps.
- `pluck` for any chord, tuning and fretted instrument, not only the built-in shapes.
- Chords by name, such as `gt."Em" strum`: Muse picks a playable shape for the instrument. The exact syntax must not clash with sung text.
- `muse lint --profile`, and machine-readable output.

## Technical tasks

| # | Task | Needs |
|---|---|---|
| 1 | Collect playable and impossible passages, reviewed by players | |
| 2 | Shared search engine: possible states per moment, cost of each move | |
| 3 | Fretted family | 1, 2 |
| 4 | Keyboard family, including splitting between hands | 1, 2 |
| 5 | Profiles and calibration with teachers | 3, 4 |
| 6 | Chords by name | 3 |
| 7 | Bowed family | 2, 5 |
| 8 | Wind and voice families | 5 |
| 9 | Limbs family | 2, 5 |
| 10 | Arrangement checks | |
| 11 | Theory rule set | |

Code goes in `internal/lint` and `internal/lint/playability`.

## Architectural decisions

- Algorithms live in the core; packages supply numbers.
- `proven`, `likely` and `hint` replace numeric confidence.
- Report the hardest single move, not only the total difficulty.
- A rule that misses its accuracy target is downgraded or removed.
- No machine learning. It would be hard to explain, and data is limited.

## Recommended libraries

None at run time. music21 for cross-checking in tests. Research is listed in [section 5](design/02-research.md#5-playability-research).

## Deliverables

- The rule catalogue, with an explanation and example for each rule.
- An accuracy report for each instrument family.
- The test collection, published if licences allow.

## Testing strategy

- Compare the fast algorithm with brute force on small cases.
- Repertoire test: published pieces for the instrument.
- Impossible passages: every one must be found.
- Looser profiles never report more `likely` problems than stricter ones.
- Blind review: players judge a sample of findings without seeing the tool's certainty.

## Acceptance and exit criteria

- [ ] Zero false `proven` findings on the reference collection.
- [ ] All agreed impossible passages found for fretted and keyboard.
- [ ] Under 5% of bars with a false `likely` finding at the professional level.
- [ ] At least two players or teachers per family reviewed the results.
- [ ] A 10,000-note piece is analysed in under 2 seconds.
- [ ] A strummed named chord gives playable shapes in two different guitar tunings.
- [ ] Theory rules are off by default.

A family that misses its target ships with only its `proven` checks.

## Milestones

1. Guitar. 2. Piano. 3. Chords by name. 4. Bowed. 5. Wind, voice and drums. 6. Arrangement and theory.

## Risks

| Risk | Response |
|---|---|
| False alarms destroy trust | Accuracy targets; when unsure, stay quiet |
| Players disagree with each other | Calibrate ranges; allow custom limits |
| Search becomes slow on dense chords | Remove impossible states early; limit and report if stopped |
| Little research on wind and drums | Simple rules, labelled as hints |

## Parallel work

After task 2, the families are independent, as are arrangement and theory rules. Phase 7 can run alongside.

## Deferred

Audio-based masking analysis, automatic rewriting, printed fingerings, difficulty grades for examinations.

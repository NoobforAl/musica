# 06. Linter and Playability

## Three separate questions

| Question | Layer | Codes |
|---|---|---|
| Is this valid Musica? | Compiler | `E…` |
| Can people play it? | Playability | `P…` |
| Is it conventional? | Style and theory | `T…`, off by default |
| Does the whole arrangement work? | Arrangement | `A…` |

Valid notation can be unplayable, and playable music can break every textbook rule. They are never mixed.

## Severity and certainty

| Severity | Meaning |
|---|---|
| Error | Cannot be compiled, or a promoted rule |
| Warning | Very likely a problem |
| Suggestion | Worth considering |
| Info | Context only |

| Certainty | Meaning | Highest default severity |
|---|---|---|
| `proven` | Follows from the instrument definition; no performer could do it | Warning |
| `likely` | Exceeds the limits of the selected player profile | Warning |
| `hint` | A rule of thumb | Suggestion |

`proven` always means *proven for this instrument model*, and the message says which facts it used.

## What can be deterministic?

All checks give the same output for the same input. The difference is whether the **answer is certain**.

| Certain | Depends on the player | Judgement |
|---|---|---|
| Outside the instrument's range | Hand span and finger stretch | Awkward voice leading |
| More notes than strings | Speed of position changes | Register crowding |
| Two notes that need one string | Breath length | Balance and masking |
| More strikes than limbs | Repeated-note speed | Unusual intervals |
| Two different notes at once on a flute | Hand independence | |

## Player profiles

**[Assumption]** These values were tested with real music, but no teacher has reviewed them.

| Limit | Beginner | Intermediate | Advanced (usual) | Professional |
|---|---|---|---|---|
| Piano span, one hand | 7th | Octave | 9th | 10th |
| Guitar, neighbouring frets | 4 | 4 | 5 | 6 |
| Sound without a breath | 5 s | 8 s | 12 s | 16 s |
| Speed, compared with a professional | 3 times slower | 2 times | 1.3 times | 1 |

A custom profile overrides any value, so a pianist can enter their own span.

## Algorithms by family

**Built** on 2026-12-24, in `internal/lint/playability`. The search keeps every way that is still possible, instead of choosing the best one, and warns only when none is left. This is simpler than a shortest path, cannot miss a fingering, and always warns about the move that is really too hard. The paragraphs below are the original design; these parts differ:

- Between two notes that are not joined there is always time to breathe, so only a long note, a tie or a `legato` counts.
- Up to eight notes can be faster than the limit, as in an ornament.
- If a piano chord needs the pedal, that is only a note (P208).
- Organ and accordion are left out: feet and buttons help. Harp and mallets have no check but their range.

**Fretted.** For each chord, list all string and fret assignments and remove those that reuse a string or exceed the stretch or finger count. If none remain **before** applying the stretch limit, the result is `proven`; if none remain after, `likely`. Then find the best route through the piece, treating hand movement as cost, as in Sayegh's shortest-path model. Following Hori and Sagayama, report the **hardest single move**, because one impossible shift matters more than a good average.

**Keyboard.** Split notes between hands, then assign fingers with dynamic programming using Parncutt-style span limits. Explicit staves are treated as a preference, not a rule, because hands may cross. Only notes struck together can be `proven`: held notes may be kept by the pedal, so they are at most `likely`. The [experiment](../phase1/experiments.md#s3-fingering) found this with a piece by Schoenberg.

**Bowed.** Double stops need adjacent strings; three or four notes are treated as a broken chord. Position shifts are costed as for fretted instruments.

**Wind.** One note at a time, range, and time since the last rest. Loudness and register affect breath, so results are at most `likely`.

**Limbs.** Assign each strike to a hand or foot, limited by reach and by the minimum time between strikes.

**Voice.** Range, comfortable range (tessitura) and breath.

## Arrangement checks

| Check | Certainty |
|---|---|
| More simultaneous parts than the ensemble has players | `proven` |
| Player must change instrument without enough time | `likely` |
| Notes could move to an idle instrument | `hint` |
| Several parts crowded into one register | `hint` |
| Possible frequency masking, judged from written notes | `hint` |

Built: low notes that are close together (A101). The first two wait until Musica knows which *person* plays: a piece now names instruments, not people.

Real masking analysis needs rendered audio and is not planned before phase 10.

A piece is checked once. An arrangement adds only the problems created by combining pieces.

## Theory checks

Off by default: parallel fifths and octaves (T101), notes outside the key (T102), large leaps for singers (T103) and voice crossing (T104). All are notes, never warnings.

## Diagnostic contents

Code, severity, certainty, source location, bar and beat, part and instrument, message, evidence, suggested change, and a link to an explanation (`musica explain P201`).

Problems inside a pattern show both the pattern and the call that made it a problem. The same problem repeated 64 times is reported once with a count.

## Controlling the linter

In VS Code, the page **Musica: Settings** writes all of this for you, and a quick fix on a warning turns it off in the whole project.

```toml
[lint]
profile = "advanced"
rules = ["playability", "arrangement", "theory"]

[lint.severity]
P201 = "error"

[lint.limits]       # your own hands, in place of the profile
piano = 12          # semitones for one hand
frets = 4
breath = 10         # seconds
```

`[deep]` belongs to the [deep check](../deep-check.md#styles).

Everything is optional. A severity is `"error"`, `"warning"` or `"off"`. For one run, `musica lint --profile beginner` is quicker, and `musica lint --json` writes each warning as one line for other programs.

In source, `allow P201 "played by two guitarists"` silences a rule for the next measure. The reason is required.

## Measuring quality

The linter is useful only if musicians trust it.

- **Published repertoire** for an instrument should give almost no `proven` findings. Each one is treated as our bug until shown otherwise.
- **Deliberately impossible passages**, written by players, should all be found.
- **Target:** zero false `proven` findings on the reference set, and under 5% of bars with a false `likely` finding at the professional level.
- A rule that misses its target is lowered to `hint` or removed.

### Results

Measured on 2026-12-24. What real people played, or published music, should give no warning, so each one counts as a false alarm.

| Music | Advanced | Professional |
|---|---|---|
| Guitar: 360 recordings of real players, 37,292 moments ([GuitarSet](https://zenodo.org/records/3371780)) | 135 (0.4%) | 83 (0.2%) |
| Piano: 11 pieces and songs by Chopin, Joplin, Mozart, Schoenberg, Clara and Robert Schumann | 8, all tenths in one piece by Clara Schumann | 0 |
| Strings: quartets by Beethoven and Robert Schumann, 18 different movements or whole quartets | 3 | 2, one of them a mistake in the file |

- The 40 [passages](../../testdata/playability/passages.toml), playable and impossible, all give what was expected.
- On thousands of short made-up passages, the search agrees with trying every fingering.
- 10,000 notes take 0.25 seconds.

**Not measured:** winds, voices and drums. Their limits are guesses. The speeds and tempos in the files are those of the editors, and some files have none.

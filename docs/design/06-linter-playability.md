# 06. Linter and Playability

## Three separate questions

| Question | Layer | Codes |
|---|---|---|
| Is this valid Muse? | Compiler | `E…` |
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

Example starting values. **[Assumption]** They must be calibrated with teachers and real repertoire.

| Limit | Beginner | Intermediate | Advanced | Professional |
|---|---|---|---|---|
| Piano span, one hand | 7th | Octave | 9th | 10th |
| Guitar stretch, low frets | 3 frets | 4 | 5 | 5 to 6 |
| Wind phrase before a breath | 4 s | 8 s | 12 s | 15 s |

A custom profile overrides any value, so a pianist can enter their own span.

## Algorithms by family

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

Real masking analysis needs rendered audio and is not planned before phase 10.

A piece is checked once. An arrangement adds only the problems created by combining pieces.

## Theory checks

Opt-in rule sets, such as `theory.common-practice`: parallel fifths and octaves, unresolved leading notes, notes outside the key, large leaps and voice crossing. All are suggestions at most.

## Diagnostic contents

Code, severity, certainty, source location, bar and beat, part and instrument, message, evidence, suggested change, and a link to an explanation (`muse explain P201`).

Problems inside a pattern show both the pattern and the call that made it a problem. The same problem repeated 64 times is reported once with a count.

## Controlling the linter

```toml
[lint]
profile = "advanced"
rules = ["playability", "theory.common-practice"]

[lint.severity]
P201 = "error"
```

Today Muse reads `[lint.severity]` with `"error"`, `"warning"` or `"off"`. `profile` and `rules` come with phase 6.

In source, `allow P201 "played by two guitarists"` silences a rule for the next measure. The reason is required.

## Measuring quality

The linter is useful only if musicians trust it.

- **Published repertoire** for an instrument should give almost no `proven` findings. Each one is treated as our bug until shown otherwise.
- **Deliberately impossible passages**, written by players, should all be found.
- **Target:** zero false `proven` findings on the reference set, and under 5% of bars with a false `likely` finding at the professional level.
- A rule that misses its target is lowered to `hint` or removed.

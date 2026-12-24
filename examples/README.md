# Examples

These show the proposed grammar so you can judge it. **Nothing plays yet:** there is no compiler. See the [grammar](../docs/spec/grammar.md) and [keywords](../docs/spec/keywords.md).

Read them in order. Each adds something new.

| File | Shows |
|---|---|
| [01-hello](01-hello.muse) | Notes and a chord |
| [02-twinkle](02-twinkle.muse) | A simple melody |
| [03-amazing-grace](03-amazing-grace.muse) | Pickup, dots, tie, rest, getting louder |
| [04-rhythms](04-rhythms.muse) | Every duration, triplets, articulations, tempo change |
| [05-fur-elise](05-fur-elise.muse) | Piano with two hands |
| [06-ode-to-joy](06-ode-to-joy.muse) | Repeats with different endings |
| [07-canon](07-canon.muse) | A reusable phrase |
| [08-sonata](08-sonata.muse) | A phrase with parameters |
| [09-variations](09-variations.muse) | Transpose, reverse, invert, stretch |
| [10-round](10-round.muse) | One piece played as a round |
| [11-evening](11-evening.muse) | Several pieces and an audio file |
| [12-band](12-band.muse) | Sax, guitar, bass and drums |
| [13-solfege](13-solfege.muse) | Do Re Mi names |
| [14-own-instruments](14-own-instruments.muse) | Making an instrument |
| [15-strumming](15-strumming.muse) | A phrase that adapts to the instrument |

[mistakes/](mistakes) holds pieces that are wrong on purpose. The first line of each says what Muse should report.

## Questions to decide

| # | Question | Now | Alternative |
|---|---|---|---|
| 1 | How should a duration look? | `C4:q` | `C4 q`, `C4/4` or `C4 quarter` |
| 2 | Should the octave be required on every note? | `C4 D4 E4` | `C4 D E` |
| 3 | Should a duration carry on to the next notes? | `C4:q D4 E4` | `C4:q D4:q E4:q` |
| 4 | Are braces comfortable? | `slur { D5 E5 }` | `slur D5 E5 end` |
| 5 | Is `C4:q-stacc` clear for articulation? | `-stacc` | `C4:q.stacc` or a symbol |
| 6 | Is `phrase` the right word for reusable music? | `phrase` | `pattern`, `motif` |
| 7 | Is `cresc to f { … }` natural? | Block | `cresc` … `f` as separate marks |

Changing any of these is easy now and hard once people have written music.

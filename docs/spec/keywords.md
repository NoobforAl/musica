# Keywords

Every word with a special meaning in Muse. **Draft:** the phase 1 user test may change it. See [grammar](grammar.md) for how the words fit together.

"Phase" is the [roadmap](../README.md#phases) phase that adds the word. A dash means it is not scheduled yet.

## Reserved and contextual words

| Kind | Rule | Example |
|---|---|---|
| **Reserved** | Can never be used as a name | You cannot call a phrase `repeat` |
| **Contextual** | Special only in certain places | `gain` has meaning in an arrangement, but a phrase may be called `gain` |
| **Music tokens** | Special only inside music | `C4`, `mf`, `r` |

Keeping the reserved list short leaves musicians free to name things as they like, and lets Muse add words later without breaking old pieces.

**Reserved words:**

`import` `piece` `part` `voice` `phrase` `instrument` `ensemble` `arrangement` `track` `play` `repeat` `ending` `at` `allow` `forever`

All keywords are lowercase. Names of pieces, instruments and ensembles start with a capital letter by convention.

## Structure

| Word | Meaning | Example | Phase |
|---|---|---|---|
| `piece` | A complete composition | `piece Theme { … }` | 2 |
| `part` | Music for one player or section | `part violin: Violin { … }` | 2 |
| `voice` | An independent line in a part | `voice upper { … }` | 2 |
| `phrase` | Reusable music, with optional parameters | `phrase riff { … }` | 4 |
| `arrangement` | Combines pieces and audio | `arrangement Evening { … }` | 4 |
| `import` … `from` | Uses something from another file or package | `import Violin from "muse/orchestra"` | 4 |
| `instrument` | Defines an instrument | `instrument Guitar { … }` | 5 |
| `ensemble` | A named group of instruments | `ensemble StringQuartet { … }` | 5 |
| `track` | A lane of audio clips | `track rain { … }` | 10 |

## Piece settings

| Word | Meaning | Example | Phase |
|---|---|---|---|
| `title` | Printed title | `title "Evening Theme"` | 2 |
| `key` | Key signature, with `major` or `minor` | `key D minor` | 2 |
| `time` | Time signature | `time 4/4` | 2 |
| `tempo` | Speed; quarter notes per minute by default | `tempo 96`, `tempo q. = 72` | 2 |
| `over` | Length of a gradual change | `tempo 96 -> 120 over 4 bars` | 2 |
| `pickup` | Length of an incomplete first bar | `pickup q` | 2 |
| `at` | Position | `at bar 9 { … }` | 2 |
| `bar`, `bars`, `beat` | Musical position or length | `at bar 3 beat 2` | 2 |
| `tuning` | Pitch of A4 | `tuning 442` | 5 |
| `pitches` | How notes are named or written | `pitches solfege`, `pitches scientific` (default), `pitches written` | - |

## Music

### Notes

| Token | Meaning | Example |
|---|---|---|
| `A` to `G` with an octave | Pitch | `C4` |
| `#` `b` | Sharp, flat | `F#4`, `Bb3` |
| `##` `bb` | Double sharp, double flat | `F##4`, `Bbb3` |
| `r` | Rest | `r:q` |
| `:` | Separates pitch and duration | `C4:q` |
| `.` | Dot | `C4:q.` |
| `~` | Tie to the next note | `C4:h~` |
| `[ ]` | Chord | `[C4 E4 G4]:h` |
| <code>&#124;</code> | Bar check | <code>C4:w &#124;</code> |
| `-` | Adds an articulation | `C4:q-stacc` |
| `( )` | Note options | `C4:q(gate: 60%)` |
| Drum name | Replaces the pitch on untuned percussion | `snare:q` |

### Durations

| `w` | `h` | `q` | `e` | `s` | `t` | `3/8` |
|---|---|---|---|---|---|---|
| Whole | Half | Quarter | Eighth | Sixteenth | Thirty-second | Any fraction of a whole note |

### Dynamics

`ppp` `pp` `p` `mp` `mf` `f` `ff` `fff`, from softest to loudest.

| Word | Meaning | Example |
|---|---|---|
| `cresc` … `to` | Grow louder | `cresc to f { … }` |
| `dim` … `to` | Grow softer | `dim to p { … }` |

### Articulations

| Word | Meaning | Word | Meaning |
|---|---|---|---|
| `stacc` | Short | `pizz` | Plucked with the finger |
| `tenuto` | Held for full value | `arco` | Bowed again |
| `accent` | Emphasised | `trem` | Rapid repetition |
| `legato` | Smoothly connected | `mute` | Muted |

Instruments may define more.

### Note options

| Word | Meaning | Example |
|---|---|---|
| `gate` | Portion of the duration that is held | `gate: 60%` |
| `sound` | Exact held time | `sound: 180ms` |
| `velocity` | Strength from 1 to 127 | `velocity: 92` |

### Grouping and repetition

| Word | Meaning | Example | Phase |
|---|---|---|---|
| `triplet` | Three in the time of two | `triplet { C4:e D4 E4 }` | 2 |
| `tuplet` | Any other ratio | `tuplet 7:4 { … }` | 2 |
| `slur` | Play smoothly as one gesture | `slur { … }` | 2 |
| `repeat` | Repeat a number of times | `repeat 4 { … }` | 2 |
| `ending` | A different ending for each time | `ending 1 { … }` | 4 |
| `for` | Repeat up to a length | `repeat for 8 bars { … }` | 4 |
| `whole` | Complete repetitions only (default) | `repeat for 30s whole { … }` | 4 |
| `cut` | Stop exactly at the limit | `repeat for 30s cut { … }` | 4 |
| `grace` | Grace notes | `grace { D5:s }` | 7 |
| `forever` | Reserved for live mode; an error today | | 10 |

### Transformations

| Word | Meaning | Example | Phase |
|---|---|---|---|
| `transpose` with `up` or `down` | Move by an interval | `transpose up P5 { … }` | 4 |
| `semitones` | Move by semitones | `transpose down 2 semitones { … }` | 4 |
| `stretch` | Multiply durations | `stretch 2 { … }` | 4 |
| `reverse` | Play backwards | `reverse { … }` | 4 |
| `invert` … `around` | Mirror around a pitch | `invert around D4 { … }` | 4 |
| `degrees` … `in` | Movable do | `degrees in D major { do re mi }` | - |

## Phrase parameters

| Type | Example value |
|---|---|
| `pitch` | `D2` |
| `interval` | `P5` |
| `duration` | `q.` |
| `time` | `18ms` |
| `number` | `4` |
| `chord` | `"Em"` |
| `scale` | `"D minor"` |
| `instrument` | `Guitar` |
| `phrase` | `riff` |

**Intervals:** `m2` `M2` `m3` `M3` `P4` `aug4` `dim5` `P5` `m6` `M6` `m7` `M7` `P8`, and larger ones such as `M9`

| Word | Meaning | Phase |
|---|---|---|
| `needs` | Limits a phrase to instruments with a capability, such as `strings` | 6 |
| `player` | The instrument of the part that calls the phrase | 6 |
| `voicing`, `on` | Chooses a playable chord shape for an instrument | 6 |
| `roll` | Spreads a chord over time | 6 |

## Instruments (phase 5)

| Word | Meaning | Example |
|---|---|---|
| `family` | Instrument family | `family plucked` |
| `clef` | Clef | `clef treble` |
| `written` | Written pitch relative to sound | `written up P8` |
| `range` | Lowest and highest sounding notes | `range E2..D6` |
| `mechanism` | How it is played: `fretted`, `keyboard`, `bowed`, `wind`, `limbs`, `voice` | `mechanism fretted { … }` |
| `strings`, `frets` | Details of a mechanism | `strings E2 A2 D3 G3 B3 E4` |
| `articulation` | How an articulation sounds | `articulation stacc { gate 45% }` |
| `switch` | Selects a different sample set | `switch "palm_mute"` |
| `sound` with `sfz`, `sf2` or `synth` | Sound source | `sound sfz "guitar.sfz"` |
| `saw`, `sine` | Synth waveform | `sound synth saw { … }` |
| `attack`, `release` | Synth start and end times | `attack 40ms` |
| `layer` | One of several sounds played together | `layer air { … }` |
| `when` | Plays a layer only for certain velocities | `when velocity 80..127` |

## Arrangements

| Word | Meaning | Example | Phase |
|---|---|---|---|
| `play` | Places a piece | `play Theme { … }` | 4 |
| `as` | Names this placement | `play Theme as echo { … }` | 4 |
| `at` | Start position | `at bar 3`, `at 2.5s`, `at end of intro` | 4 |
| `gain` | Volume change | `gain -8dB` | 4 |
| `pan` with `left`, `right` or `center` | Stereo position | `pan left 40%` | 4 |
| `tempo own` | Keeps the piece's own tempo | `tempo own` | 4 |
| `audio` | An audio file in a track | `audio "rain.wav"` | 10 |
| `fade` with `in` or `out` | Fade | `fade in 3s` | 10 |

## Linter

| Word | Meaning | Example | Phase |
|---|---|---|---|
| `allow` | Silences a rule for a passage; the reason is required | `allow P201 "two guitarists" { … }` | 4 |

## Units and symbols

| Token | Meaning | Token | Meaning |
|---|---|---|---|
| `ms`, `s` | Milliseconds, seconds | `->` | Changes gradually to |
| `%` | Percentage | `..` | From … to |
| `dB` | Decibels | `+` | Add an interval or offset |
| `//` | Comment to the end of the line | `{ }` | Block |

## Words that look alike

| Text | Could mean | Rule |
|---|---|---|
| `C4:s` and `2.5s` | Sixteenth or seconds | After `:` it is a duration; joined to a number it is seconds |
| `A4` and `aug4` | Pitch or interval | `A4` is always a pitch |
| `dim` and `dim5` | Getting softer or an interval | With a number it is an interval |
| `p` and `P5` | Soft or an interval | Capitals matter |
| `time 4/4` and `spread: time` | Time signature or a type | After a parameter name it is a type |
| `voice` | A line of music or a singer's mechanism | After `mechanism` it means singing |
| `sound` | A note option or an instrument source | Decided by where it appears |
| `C4:q(…)` and `C4:q (root + P5):q` | Options or a new note | An opening bracket touching the note starts options |

Inside music, names that look like a pitch, dynamic, rest or duration (`A4`, `mf`, `r`, `q`) cannot be used for phrases or parameters. Muse reports this where the name is defined.

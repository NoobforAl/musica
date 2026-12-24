# 03. Language Design

**Status: proposal.** Phase 1 tests this syntax with musicians before it is frozen.

## Principles

1. A musician should be able to read a piece aloud from its source.
2. One way to write each thing.
3. When in doubt, be strict. A strict rule can be relaxed later without breaking anyone's music.
4. Every program terminates and gives the same result every time.

## Concepts

| Concept | Meaning |
|---|---|
| `piece` | A complete, independently playable composition. Owns its key, metre and tempo |
| `part` | What one player (or one section) plays in a piece |
| `voice` | An independent line inside a part |
| `phrase` | Reusable music, with optional parameters. Covers patterns and music functions |
| `instrument` | What a part is played on: range, notation, mechanics and sound |
| `layer` | One sound source inside an instrument |
| `ensemble` | A named group of instruments, each with its own part |
| `arrangement` | Places pieces and audio on a timeline, with mix settings |
| `track` | A lane of audio clips with no notation |

**Deliberately absent:** *score* (a generated view of a piece), *pattern* and *function* (both are `phrase`), and *main* (an arrangement chosen in the project file).

**Layer or ensemble?** If one player triggers it with one note, it is a layered instrument. If each member reads different notes, it is an ensemble.

## Syntax style

| Style | Example | Verdict |
|---|---|---|
| LilyPond-like | `\relative c' { c4. d8 }` | Compact, but `c4` means a quarter-note C and clashes with C4 |
| YAML/JSON | `- {pitch: C4, dur: 1/4}` | Easy for tools, unpleasant for music |
| Programming API | `play(C4, 0.25)` | Assumes programming knowledge |
| Indentation-based | `part violin:` | Clean, but whitespace mistakes are invisible |
| **Braces and musical words** | `part violin: Violin { C4:q. D4:e }` | **Chosen** |

## Reference

### Notes and durations

```muse
C4:q D4 E4 F4 |        // the duration carries on until changed
G4:h. r:q |            // dotted half note, quarter rest
Bb3:e F#4:e C4:h.~ |   // flat, sharp, start of a tie
C4:w |                 // end of the tie
```

| Letter | `w` | `h` | `q` | `e` | `s` | `t` |
|---|---|---|---|---|---|---|
| Length | whole | half | quarter | eighth | sixteenth | thirty-second |

- `.` adds a dot; `..` adds two. Fractions of a whole note also work: `C4:3/8`.
- **Octaves are always written.** LilyPond's relative mode lets one mistake shift everything after it. Muse can add a shorthand later if testing shows a need.
- The first note in a block must state its duration.
- `|` is a **bar check**. A bar of the wrong length is an error reported at that bar.
- `pickup q` declares an incomplete first bar.

### Pitch naming

- The default is scientific pitch: `C4` is middle C, and A4 is 440 Hz unless `tuning` says otherwise.
- `pitches solfege` at the top of a file switches to fixed do: `Do4:q Re4 Mi4`.
- `degrees in D major { do re mi }` is movable do. The key is required, so it cannot be confused with fixed do.
- Mixing conventions in one block is an error with a suggested correction. All conventions become the same pitch internally.
- Spelling is preserved: C♯ and D♭ remain different notes.
- **Source pitch is sounding pitch.** Transposed staves are produced on export. A part can opt out with `pitches written`.

### Chords, groups and voices

```muse
[C4 E4 G4]:h                       // chord
triplet { C4:e D4 E4 }             // three in the time of two
tuplet 7:4 { C4:s D4 E4 F4 G4 A4 B4 }
slur { C5:q D5 E5 F5 }
grace { D5:s } C5:q

voice upper { E5:h D5:h | }
voice lower { C4:q G3 B3 G3 | }    // voices sound together
```

### Dynamics, articulation and playback length

```muse
p C4:q D4 cresc to f { E4 F4 } |
C4:q-stacc D4:q-accent E4:h-tenuto-accent |
C4:q(gate: 60%, velocity: 92) D4:q(sound: 180ms) E4:h |
```

| Term | Controls | Affects the printed score |
|---|---|---|
| Duration `:q` | Rhythmic length | Yes |
| Articulation `-stacc` | Playing style; the instrument decides how it sounds | Yes |
| `gate: 60%` | Portion of the duration for which the note is held | No |
| `sound: 180ms` | Exact held time | No |
| Release | Sound after note-off, set by the instrument | No |

If both `gate` and `sound` are given, it is an error.

### Metre, tempo and positions

```muse
time 4/4
tempo 96                 // quarter notes per minute
tempo q. = 72
at bar 9 { tempo 96 -> 120 over 4 bars }
at bar 17 beat 3 { time 3/4 }   // error: metre changes only at a bar line
```

Musical positions use `bar` and `beat`. Absolute times use `ms` and `s`. The two are different types and cannot be added, except in an arrangement offset such as `at bar 5 + 20ms`.

### Repetition

```muse
repeat 4 { riff }

repeat 2 { theme }
  ending 1 { turnaround }
  ending 2 { final_cadence }

repeat for 8 bars { riff }           // stops after the last complete riff
repeat for 30s cut { riff }          // stops exactly at 30 s
```

- Nesting is allowed. Counts are always finite.
- `whole` is the default: only complete repetitions are played, and any remainder is silence with a warning.
- `cut` shortens the last repetition at the limit.
- A limit in seconds is resolved against the **piece's own** tempo. If an arrangement later changes the tempo, the number of repetitions stays the same.
- `forever` is reserved for a future live mode and is an error today.

### Phrases

```muse
phrase pulse(root: pitch, len: duration = e) {
  root:len (root + P5):len (root + P8):len (root + P5):len
}
```

- Parameter types: `pitch`, `interval`, `duration`, `time`, `number`, `chord`, `scale`, `instrument`, `phrase`.
- Phrases may call phrases, but not themselves, directly or indirectly. This guarantees termination.
- No variables that change, no file or network access, no unseeded randomness.
- Intervals: `m3`, `M3`, `P5`, `P8`, `aug4`, `dim5`.
- Transformations are blocks: `transpose up P5 { … }`, `stretch 2 { … }`, `reverse { … }`, `invert around D4 { … }`.
- `transpose` by an interval keeps correct spelling. Transposing by semitones is allowed, with spelling chosen from the key.

**Why not a full programming language?** Parameters, repeats and transformations cover the brief's use cases. Loops with conditions, recursion and mutable state would add difficulty and make static analysis unreliable.

### Instruments

```muse
instrument Guitar {
  family plucked
  clef treble
  written up P8                      // written an octave above sounding
  range E2..E6
  mechanism fretted {
    strings E2 A2 D3 G3 B3 E4
    frets 22
  }
  articulation stacc { gate 45% }
  articulation mute  { switch "palm_mute" }
  sound sfz "guitar.sfz"
}

instrument GlassPad {                // layered
  range C2..C7
  layer body { sound sfz "warm.sfz" gain -3dB }
  layer air  { sound synth saw { attack 40ms release 900ms } when velocity 80..127 }
}

ensemble StringQuartet {
  violin1: Violin
  violin2: Violin
  viola: Viola
  cello: Cello
}
```

An instrument without `sound` is still valid for notation and analysis.

### Arrangements and tracks

- If an arrangement declares a `tempo`, its pieces follow that tempo. Write `tempo own` to keep a piece's own.
- If it declares none, each piece uses its own tempo, and positions must be in seconds or relative, such as `at end of intro`.
- A piece is never changed by being arranged. Settings belong to the instance.

### Imports

```muse
import Violin, Cello from "muse/orchestra"
import pulse from "./patterns.muse"
```

### Project file

```toml
# muse.toml
[project]
name = "evening"
edition = "2027"
default = "Evening"       # what `muse play` plays

[dependencies]
"muse/orchestra" = "1.2.0"

[lint]
profile = "advanced"

[render]
sample_rate = 48000
```

TOML is used here because tools must edit this file. Music never goes in it.

## Example 1: a complete composition

```muse
import Violin, Cello from "muse/orchestra"

phrase pulse(root: pitch) {
  root:e (root + P5):e (root + P8):e (root + P5):e
}

piece Theme {
  title "Evening Theme"
  key D minor
  time 4/4
  tempo 84

  part violin: Violin {
    p D5:q. E5:e F5:q A5 |
    G5:q F5:e E5 D5:h |
    cresc to f { Bb5:q A5 G5 F5 | }
    E5:h D5 |
  }

  part cello: Cello {
    p repeat 2 { pulse(D2) } |
    repeat 2 { pulse(G2) } |
    repeat 2 { pulse(Bb2) } |
    pulse(A2) pulse(D2) |
  }
}

piece Drone {
  time 4/4
  tempo 60
  part low: Cello {
    pp [D2 A2]:w~ |
    [D2 A2]:w |
  }
}

arrangement Evening {
  time 4/4
  tempo 84

  play Theme as first { at bar 1  pan left 40%   gain -2dB }
  play Theme as echo  { at bar 3  pan right 40%  gain -8dB }
  play Drone          { at 2.5s   tempo own      repeat 2  }

  track rain { audio "assets/rain.wav" at 0s gain -18dB fade in 3s }
}
```

`Theme` and `Drone` can each still be played alone with `muse play Theme`.

## Example 2: a playability warning

```muse
import Guitar from "muse/band"

piece Impossible {
  time 4/4
  tempo 100
  part guitar: Guitar {
    [E2 F2 B3]:h [E2 B2 E3 G3 B3 E4]:h |
  }
}
```

```text
warning[P201]: these notes cannot sound together on this guitar
  --> impossible.muse:7:5   bar 1, beat 1, part "guitar"
   |
 7 |     [E2 F2 B3]:h [E2 B2 E3 G3 B3 E4]:h |
   |      ^^^^^ E2 and F2 both need string 6
   |
   = certainty: proven, for strings E2 A2 D3 G3 B3 E4
   = why: every other string is tuned higher than F2
   = help: move F2 up an octave to F3, or give E2 to another instrument
```

The second chord is an ordinary open E minor and passes.

## Example 3: an instrument-aware phrase

```muse
phrase strum(shape: chord, len: duration = h, spread: time = 18ms) needs strings {
  roll up spread { voicing(shape, on: player):len }
}

part guitar: Guitar {
  strum("Em") strum("G") |
  strum("C")  strum("D", spread: 30ms) |
}
```

`player` is the instrument of the part calling the phrase. `voicing` picks a playable shape for that tuning. `needs strings` makes using it on a flute a clear compile error. Phase 6 supplies the fingering solver behind `voicing`, so this example is not part of the MVP.

## Grammar sketch

```text
file        = { import | piece | phrase | instrument | ensemble | arrangement } ;
piece       = "piece" name "{" { setting | position | part | track } "}" ;
part        = "part" name ":" name [ "{" music "}" ] ;
phrase      = "phrase" name [ "(" params ")" ] [ "needs" name ] "{" music "}" ;
music       = { note | chord | rest | barcheck | dynamic | block | repeat | call } ;
note        = pitch [ ":" duration ] { "-" name } [ options ] [ "~" ] ;
chord       = "[" pitch { pitch } "]" [ ":" duration ] { "-" name } [ options ] [ "~" ] ;
pitch       = PITCH | name | "(" expr ")" ;
repeat      = "repeat" ( number | "for" length [ "cut" | "whole" ] ) "{" music "}" { ending } ;
options     = "(" name ":" value { "," name ":" value } ")" ;
```

**Lexical rules.** An opening parenthesis touching the previous token starts options or call arguments; one after a space starts a pitch expression. Names that look like pitches (`A4`) and dynamics (`p`, `mf`) are reserved inside music.

## Open questions

| Question | Decided by |
|---|---|
| Is `C4:q` easier than `C4 q` or `C4/4`? | Phase 1 user test |
| Does writing every octave annoy users? | Phase 1 user test |
| Should duration words (`quarter`) also be accepted? | Phase 1 user test |
| Lyrics syntax | Phase 7 |
| German note names (`H`, `B`) | After the MVP |

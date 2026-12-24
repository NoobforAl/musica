# Grammar

How Muse source is structured: diagrams first, formal rules after. **Draft:** the phase 1 user test may change it. Each word is explained in [keywords](keywords.md).

## The whole language

What can go inside what:

```mermaid
flowchart TD
  FILE["Source file"] --> IMPORT["import"]
  FILE --> PHRASE["phrase"]
  FILE --> PIECE["piece"]
  FILE --> ARR["arrangement"]
  FILE --> INST["instrument"]
  FILE --> ENS["ensemble"]

  PIECE --> SET["Settings<br/>title, key, time, tempo"]
  PIECE --> PART["part"]
  PIECE --> TRACK["track"]
  PART --> MUSIC["Music"]
  PHRASE --> MUSIC

  ARR --> PLAY["play"]
  ARR --> TRACK
  TRACK --> CLIP["audio"]

  INST --> LAYER["layer"]
  INST --> MECH["mechanism"]
  INST --> SOUND["sound"]
  LAYER --> SOUND
```

## How things refer to each other

Solid arrows contain; dotted arrows refer by name.

```mermaid
flowchart LR
  ARR["arrangement Evening"] -.->|"play"| P1["piece Theme"]
  ARR -.->|"play"| P2["piece Drone"]
  P1 --> V["part violin"]
  P1 --> C["part cello"]
  V -.->|"played on"| VI["instrument Violin"]
  C -.->|"played on"| CI["instrument Cello"]
  C -.->|"calls"| PH["phrase pulse"]
```

Nothing points back. A piece does not know which arrangements use it, and a phrase does not know who calls it.

## Music

Everything that can appear in a part, voice or phrase:

```mermaid
flowchart TD
  M["Music"] --> EV["Events"]
  M --> GR["Groups"]
  M --> RE["Repetition"]
  M --> TR["Transformations"]
  M --> MK["Marks"]
  M --> CALL["Phrase call"]

  EV --> E1["Note: C4:q"]
  EV --> E2["Chord: C4 E4 G4"]
  EV --> E3["Rest: r:q"]

  GR --> G1["triplet, tuplet"]
  GR --> G2["slur, grace"]
  GR --> G3["voice"]
  GR --> G4["cresc, dim"]

  RE --> R1["repeat 4"]
  RE --> R2["repeat for 8 bars"]

  TR --> T1["transpose, stretch"]
  TR --> T2["reverse, invert"]

  MK --> K1["Dynamics: p, mf, f"]
  MK --> K2["Bar check"]
```

Groups, repeats and transformations contain more music, so they can be nested freely.

## Anatomy of a note

`Bb4:q.-stacc-accent(gate: 60%)~`

```mermaid
flowchart LR
  A["Bb4<br/>pitch"] --> B[":q.<br/>duration"] --> C["-stacc-accent<br/>articulations"] --> D["(gate: 60%)<br/>options"] --> E["~<br/>tie"]
```

Only the pitch is required, in this order. Without a duration, the previous one is used.

## Choosing how to repeat

```mermaid
flowchart TD
  Q1{"Know how many times?"} -->|"Yes"| Q2{"Different endings?"}
  Q2 -->|"No"| A["repeat 4"]
  Q2 -->|"Yes"| B["repeat 2 with ending 1 and ending 2"]
  Q1 -->|"No, only how long"| Q3{"May the last one be cut short?"}
  Q3 -->|"No"| C["repeat for 8 bars"]
  Q3 -->|"Yes"| D["repeat for 30s cut"]
```

## From phrase to notes

`repeat 2 { pulse(D2) }`, where `pulse` plays the root, fifth, octave and fifth:

```mermaid
flowchart LR
  R["repeat 2"] --> P["pulse(D2)"]
  P --> N1["D2:e"] --> N2["A2:e"] --> N3["D3:e"] --> N4["A2:e"]
```

Muse stores these four notes once and plays them twice.

## Common patterns

| Goal | Pattern |
|---|---|
| Melody | `C4:q D4 E4 F4 \|` |
| Chord | `[C4 E4 G4]:w \|` |
| Broken chord | `repeat 2 { C4:e E4 G4 E4 } \|` |
| Reusable figure | `phrase riff { E4:e G4 A4 G4 }`, then `riff riff \|` |
| Figure on any root | `phrase fifth(root: pitch) { root:h (root + P5):h }` |
| Same music, higher | `transpose up P8 { riff }` |
| Two lines on one staff | `voice upper { … } voice lower { … }` |
| First and second endings | `repeat 2 { … } ending 1 { … } ending 2 { … }` |
| Echo in stereo | `play Theme { at bar 1 pan left 40% }` and `play Theme { at bar 3 pan right 40% gain -8dB }` |

## Formal grammar

`{ x }` means any number, `[ x ]` means optional, `|` means or. Quoted text is typed exactly.

```text
file         = { pitchmode | import | piece | phrase | instrument
                 | ensemble | arrangement } ;
pitchmode    = "pitches" ( "scientific" | "solfege" ) ;
import       = "import" name { "," name } "from" string ;

(* Pieces *)
piece        = "piece" name "{" { setting | change | part | track } "}" ;
setting      = "title" string
             | "key" keyname
             | "time" integer "/" integer
             | "tempo" tempo
             | "pickup" duration
             | "tuning" number ;
change       = "at" barpos "{" { setting } "}" ;
tempo        = [ duration "=" ] number [ "->" number "over" length ] ;
part         = "part" name ":" name "{" [ "pitches" "written" ] music "}" ;

(* Phrases *)
phrase       = "phrase" name [ "(" [ param { "," param } ] ")" ]
               [ "needs" name ] "{" music "}" ;
param        = name ":" type [ "=" value ] ;
type         = "pitch" | "interval" | "duration" | "time" | "number"
             | "chord" | "scale" | "instrument" | "phrase" ;
call         = name [ "(" [ argument { "," argument } ] ")" ] ;
argument     = [ name ":" ] value ;

(* Music *)
music        = { event | "|" | dynamic | group | repeat | transform
                 | call | allow } ;
event        = ( pitchvalue | chord | "r" ) [ ":" lengthvalue ]
               { "-" name } [ options ] [ "~" ] ;
chord        = "[" pitchvalue { pitchvalue } "]" | voicing ;
voicing      = "voicing" "(" value "," "on" ":" value ")" ;
pitchvalue   = PITCH | name | "(" pitchexpr ")" ;
pitchexpr    = ( PITCH | name ) { ( "+" | "-" ) ( INTERVAL | name ) } ;
lengthvalue  = duration | name ;
options      = "(" option { "," option } ")" ;
option       = "gate" ":" percent | "sound" ":" abstime
             | "velocity" ":" integer ;

group        = ( "triplet"
               | "tuplet" integer ":" integer
               | "slur"
               | "grace"
               | "voice" name
               | ( "cresc" | "dim" ) "to" dynamic
               | "roll" ( "up" | "down" ) value
               | "degrees" "in" keyname ) "{" music "}" ;
repeat       = "repeat" ( integer | "for" length [ "whole" | "cut" ] )
               "{" music "}" { "ending" integer "{" music "}" } ;
transform    = ( "transpose" ( "up" | "down" ) step
               | "stretch" number
               | "reverse"
               | "invert" "around" pitchvalue ) "{" music "}" ;
step         = INTERVAL | integer "semitones" | name ;
allow        = "allow" CODE string "{" music "}" ;

(* Instruments *)
instrument   = "instrument" name "{" { instrumentitem } "}" ;
instrumentitem = "family" name
             | "clef" name
             | "written" ( "up" | "down" ) INTERVAL
             | "range" PITCH ".." PITCH
             | "mechanism" ( name | "voice" ) "{" { property } "}"
             | "articulation" name "{" { property } "}"
             | sound
             | "layer" name "{" sound "}" ;
sound        = "sound" ( ( "sfz" | "sf2" ) string
                       | "synth" name [ "{" { property } "}" ] )
               [ "gain" decibels ]
               [ "when" "velocity" integer ".." integer ] ;
property     = name literal { literal } ;
literal      = PITCH | INTERVAL | abstime | number | string | percent | decibels ;
ensemble     = "ensemble" name "{" { name ":" name } "}" ;

(* Arrangements *)
arrangement  = "arrangement" name "{" { setting | change | play | track } "}" ;
play         = "play" name [ "as" name ] [ "{" { placement } "}" ] ;
placement    = "at" start | "gain" decibels | "pan" pan
             | "repeat" integer | "tempo" "own" ;
start        = ( barpos | abstime | "end" "of" name ) [ "+" abstime ] ;
pan          = "center" | ( "left" | "right" ) percent ;
track        = "track" name "{" { clip } "}" ;
clip         = "audio" string "at" start
               { "gain" decibels | "fade" ( "in" | "out" ) abstime } ;

(* Values *)
value        = PITCH | INTERVAL | duration | abstime | number | string
             | percent | decibels | call | "player" | "(" pitchexpr ")" ;
barpos       = "bar" integer [ "beat" number ] ;
length       = integer ( "bar" | "bars" ) | abstime ;
keyname      = LETTER [ "#" | "b" ] ( "major" | "minor" ) ;
duration     = ( "w" | "h" | "q" | "e" | "s" | "t" | integer "/" integer )
               { "." } ;
abstime      = number ( "ms" | "s" ) ;
percent      = number "%" ;
decibels     = [ "-" | "+" ] number "dB" ;
dynamic      = "ppp" | "pp" | "p" | "mp" | "mf" | "f" | "ff" | "fff" ;

(* Tokens *)
PITCH        = LETTER [ "#" | "##" | "b" | "bb" ] [ "-" ] DIGIT { DIGIT }
             | SOLFEGE [ "#" | "##" | "b" | "bb" ] [ "-" ] DIGIT { DIGIT } ;
LETTER       = "A" | "B" | "C" | "D" | "E" | "F" | "G" ;
SOLFEGE      = "Do" | "Re" | "Mi" | "Fa" | "Sol" | "La" | "Si" ;
INTERVAL     = ( "m" | "M" | "P" | "aug" | "dim" ) DIGIT { DIGIT } ;
CODE         = ( "P" | "T" | "A" ) DIGIT DIGIT DIGIT ;
```

`name`, `string`, `integer`, `number` and `DIGIT` have their usual meanings. Comments run from `//` to the end of the line. Line breaks count as spaces.

### Reading rules

1. An opening bracket touching the previous token starts options or arguments. After a space, it starts a pitch expression.
2. In a chord, the duration, articulations and options after `]` apply to every note.
3. Inside `degrees`, notes are `do re mi fa sol la ti`, written in lowercase without an octave.
4. A `CODE` is recognised only directly after `allow`.
5. In a part for untuned percussion, a name in place of a pitch is a drum, such as `kick` or `snare`. See [instruments](instruments.md).
6. A duration carries on until changed, within one block. The first note in each block must state its own.
7. A name alone, such as `riff`, `kick` or `root`, is read as one plain word. Its meaning is decided once names are known: a phrase is called, while a drum or pitch parameter is played as a note. One name cannot be two of these in the same place.

### Checked after parsing

The grammar allows these, but the compiler rejects them:

- A bar that is too long or too short.
- A phrase that calls itself, directly or through another.
- `gate` and `sound` on the same note.
- A tie to a different pitch.
- Scientific and solfège names in one block.
- A metre change that is not at the start of a bar.
- A bar position in an arrangement with no `time` and `tempo`.

## Open points

| Point | Current choice |
|---|---|
| Choosing the octave in `degrees` | Not designed |
| Several staves for piano | Voices only; staff syntax comes with phase 7 |
| Lyrics | Phase 7 |
| Assigning a part to a member of an `ensemble` | Not designed: an ensemble can be defined but not used yet |
| Seventh note of the scale | `Si` in fixed do, `ti` in movable do; to be tested with users |

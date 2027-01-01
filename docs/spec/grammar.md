# Grammar

How Musica is written. **Draft:** the phase 1 user test may change it. Every word is explained in [keywords](keywords.md), exact rules are in [meaning](meaning.md), and the [examples](../../examples/README.md) show it in use.

## The idea

```musica
use Violin as vi
use Cello as vc

composition Evening {
    tempo 90
    meter 4/4

    measure 1 {
        vi.D5 quarter  F5 quarter  A5 half
        vc.D3 whole
    }
}
```

- `use Violin as vi` gives the violin a short name.
- `vi.D5 quarter` means *the violin plays D5 for a quarter note*.
- Everything in one `measure` sounds together, one line for each instrument.
- `{ }` holds things that belong together. There are no semicolons.

## What goes inside what

```mermaid
flowchart TD
  FILE["File"] --> USE["use<br/>short names"]
  FILE --> PAT["pattern<br/>music to reuse"]
  FILE --> COMP["composition<br/>a piece of music"]
  FILE --> MAIN["main<br/>play pieces together"]
  FILE --> INST["instrument, ensemble<br/>make your own"]
  COMP --> SET["tempo, meter, key"]
  COMP --> PART["part<br/>one instrument or singer"]
  COMP --> MEAS["measure"]
  PART --> MEAS
  MEAS --> LINE["A line for each instrument"]
  LINE --> NOTE["notes, chords, rests, patterns"]
```

Small pieces need only measures. Use `part` when the music is long.

## How long is a note?

```mermaid
flowchart TD
  Q{"What do you want?"}
  Q -->|"One note"| A["D5 quarter"]
  Q -->|"Many notes, same speed"| B["D5 F5 A5 F5 each eighth"]
  Q -->|"Count in beats"| C["D5 1"]
  Q -->|"Just fill the measure"| D["D5 F5 A5 F5"]
  Q -->|"Squeeze notes into a length"| E["{ C5 D5 E5 } quarter"]
```

1. **A length after a note** belongs to that note: `D5 quarter`, or `D5 q` for short.
2. **`each`** gives the same length to all the notes before it on the line that have none.
3. **A number** counts beats: in 4/4, `1` is a quarter note, `2` a half and `0.5` an eighth.
4. **Notes with no length** share what is left of the measure equally: in 4/4, `C4 C4 G4 half` is quarter, quarter, half.
5. **`{ }` with a length** shares that length: `{ C5 D5 E5 } quarter` is a triplet.

Each instrument must fill the measure exactly, or play nothing in it. If not, Musica names the measure and the instrument.

Sharing must give an ordinary length. Three notes alone in a 4/4 measure are an error, because usually one was forgotten.

## Who plays?

- `vi.` holds until the end of the line, so `vi.D5 F5 A5` is all violin. Writing `vi.D5 vi.F5 vi.A5` is also fine.
- Spaces after the dot are allowed, to line up columns.
- In a measure, all lines start together. A second line for the same player needs `then` (after the line above) or `also` (at the same time, such as a left hand).
- One line has one player.
- A `part` can hold notes without `measure`. They follow each other and Musica counts the measures, so every note needs a length.
- With `instrument Piano` in the composition, or inside a `part`, no short name is needed.

### Naming players

```musica
use Violin as violin1 { label "Violin I"   pan left 30%  volume 90% }
use Violin as violin2 { label "Violin II" }
```

`label` is the printed name. To reuse the same players in many pieces, put them in an `ensemble` in its own file. Then write `use "my-orchestra"` and, in the composition, `players MyOrchestra`.

## By measure or by part?

Both describe the same music, and Musica can turn one into the other. See [views](../design/12-views-and-model.md).

| By measure: what sounds together | By part: one player's line |
|---|---|
| `measure 1 { vi.D5  vc.D3 }`, each on its own line | `part vi { measure 1 { D5 } }` |

Start by measure. `tempo`, `meter` and `key` are for everyone, so they never go inside a `part`.

## Loudness

| Write | Covers |
|---|---|
| `f` alone on a line | Everyone in this composition, section or measure |
| `f` alone on a line in a `part` | That player |
| `at measure 3 f` | Everyone, measure 3 |
| `D5 mp A5` | This player from A5, until their next loudness word or the end of the section |
| `also p C3` | This line only, from C3. A word in the top line is for all lines of the player |
| `A5 with f` | Only this note |

If several cover a note, the one that started last wins. See the [exact rules](../design/12-views-and-model.md#loudness).

## Notes

- Letters or Do Re Mi, mixed freely: `vi.E5` and `vi.Mi5` are the same note.
- `#` is sharp and `b` is flat: `F#5`, `Bb3`.
- **A note is exactly what you write.** In G major, still write `F#4`; `F4` is F natural. `key` only changes the printed page.
- Without a number, a note uses the octave of the note before it on the line: `D5 F A` is D5 F5 A5. The first note on a line should have a number; without one, Musica uses octave 4, or 3 for low instruments.

## Singing

```musica
composition Chant {
    meter 4/4

    part human(woman, high) {
        A4 "Haaa" 2  C5 "Mi-" 1  B4 "o" 1
        A4 "Haaa" 3  rest 1
    }
}
```

Short phrases can sit beside the notes, as above: the note, what is sung, then the length. For longer text, write the words under the line:

```musica
use Soprano as soprano

composition "Dies irae" {
    meter 4/4
    language Latin

    measure 1 {
        soprano. D5 A4
        sings    "Di-es"
    }
    measure 2 {
        soprano. E5 A4 each quarter  rest half
        sings    "i-rae,"
    }
}
```

- In `sings`, a space or a hyphen moves to the next note, and `_` holds the syllable for one more note.
- The number of syllables must match the number of notes.
- Beside notes, a hyphen at the end shows that the word continues: `"Mi-" "o"`.
- Beside notes, a note with no text continues the last syllable.
- Text with no note repeats the last note: `"Haaaa" 1`. If there was none yet, Musica picks a comfortable note for that voice and says which.

| Write | Voice name |
|---|---|
| `human(woman, high)` | `Soprano` |
| `human(woman, middle)` or `human(woman)` | `MezzoSoprano` |
| `human(woman, low)` | `Alto` |
| `human(man, high)` | `Tenor` |
| `human(man, middle)` or `human(man)` | `Baritone` |
| `human(man, low)` | `Bass` |

Both forms mean the same, and both can have a short name: `use Soprano as so`.

## Common needs

| Goal | Write |
|---|---|
| Chord | `chord D4 F4 A4 half` |
| Guitar chord by its name | `guitar.pluck Em half strum` |
| Guitar chord, string by string | `guitar.pluck D 4 3 2 1 2 3` |
| Rest | `rest quarter` |
| Repeat | `repeat 4 { measure { … } }` or `repeat 4 { D4 eighth }` |
| Different endings | `repeat 2 { … ending 1 { … } ending 2 { … } }` |
| Pattern | `pattern Arpeggio(root) { … }`, then `vi.Arpeggio(C4)` |
| Pattern from a file | `use "patterns/basic" as te`, then `te.Arpeggio(C4)` |
| Every file of a folder | `use "patterns"`, then `basic.Arpeggio(C4)` |
| Only some names of a file | `use Arpeggio, tap from "patterns/basic"`, then `Arpeggio(C4)` |
| Name some notes | `notes theme = D4 F4 A4 D5`, then `vi. theme each quarter` |
| Name a rhythm | `rhythm tap = 1 1 1 1`, then `vi. D4 F4 A4 D5 each tap` |
| Violin plays that | `vi.te.Arpeggio(C4)` |
| The same note several times | `D4 x3 each quarter` |
| A pattern several times | `vi.Arpeggio(C4) x2` |
| The same as an earlier measure | `vi. same as measure 1` |
| Loud, then softer | `f D5 half  dim C5 half` |
| Repeat a note quickly, in sixteenths | `A4 quarter tremolo` |
| Join two notes | `A5 eighth tie` |
| A short first measure | `pickup quarter`, then `measure 0 { G4 }` |
| Silent for some measures | Skip the numbers: `measure 1 { … }` then `measure 9 { … }` |

## Formal grammar

For whoever builds the parser. `{ x }` means any number, `[ x ]` means optional, `|` means or. Quoted text is typed exactly. `NL` is the end of a line.

```text
file         = { NL | use | named | pattern | composition | main | instrument | ensemble } ;
use          = "use" ( ( name | human | string ) [ "as" name ] [ setup ] | name { "," name } "from" string ) ;   (* a string is a file or a folder *)
setup        = "{" { NL | "label" string | "volume" percent | pan | tone | effects } "}" ;
pan          = "pan" side ;
side         = "center" | ( "left" | "right" ) [ percent ] ;
tone         = "room" ( room [ percent ] | percent ) | ( "bass" | "middle" | "treble" ) ( "up" | "down" ) percent
             | "even" percent ;
room         = "none" | "small" | "hall" | "church" ;
fade         = "fade" ( "in" | "out" ) time ;
human        = "human" "(" ( "woman" | "man" ) [ "," ( "high" | "middle" | "low" ) ] ")" ;
title        = name | string ;

(* Compositions *)
composition  = "composition" title "{" { NL | credits | order | section | block } "}" ;
section      = "section" title "{" { NL | block } "}" ;
block        = setting | at | wide | part | music ;
setting      = "instrument" ( name | human )
             | "players" name
             | "tempo" [ length "=" ] number [ "to" number ]
             | "meter" integer "/" integer
             | "key" PITCH ( "major" | "minor" )
             | "pickup" length
             | "language" name
             | "feel" ( "natural" | "swing" )
             | "room" room | fade
             | "volume" percent [ "to" percent ] | PREFIX move
             | "by" string ;
move         = "volume" percent [ "to" percent ] | pan [ "to" side ] ;
at           = "at" "measure" integer [ "to" integer ] ( setting | dynamic | PREFIX soundmove ) ;
soundmove    = ( "bass" | "middle" | "treble" ) knob [ "to" knob ]
             | ( "even" | "room" ) percent [ "to" percent ]
             | name [ "sharp" | "ratio" | "attack" | "release" | "gain" | "feedback" | string ] amount [ "to" amount ] ;   (* the name or the kind of an effect *)
knob         = ( "up" | "down" ) percent ;
amount       = hertz | decibels | percent | span | number ;
wide         = [ PREFIX ] dynamic ;
order        = "order" title { "," title } ;
part         = "part" ( name | human ) "{" { NL | music | item | sings } "}" ;
music        = measure | repeatmusic | allow ;
measure      = "measure" [ integer ] "{" [ line ] { NL [ line ] } "}" ;
repeatmusic  = "repeat" integer "{" { NL | part | music | ending } "}" ;
ending       = "ending" integer "{" { NL | part | music } "}" ;
allow        = "allow" CODE string ;

(* Inside a measure *)
line         = [ "then" | "also" ] item { item } | sings ;
sings        = "sings" [ "verse" integer ] string ;
item         = { PREFIX } ( sound [ length ] { mark } [ TIMES ]
                          | group [ TIMES ] | repeatnotes
                          | "pluck" CHORDNAME { integer } [ TIMES ]
                          | "same" [ "as" "measure" integer ]
                          | dynamic | "cresc" | "dim"
                          | "pedal" [ "up" ] )        (* not if the file has a name pedal of its own *)
             | "each" ( length | ref ) { mark } ;     (* ref: a rhythm *)
sound        = pitch [ string ] | string | "rest" | "chord" pitch { pitch } | call | ref { change } ;   (* ref: notes *)
group        = "{" { NL | item } "}" [ length ] ;
repeatnotes  = "repeat" integer "{" { NL | item } "}" ;
pitch        = ( PITCH | ref ) { ( "+" | "-" ) ( interval | ref ) } ;
ref          = [ PREFIX ] LOWNAME ;     (* an input, or the name of a value *)
call         = CAPNAME [ "(" value { "," value } ")" ] { change } ;
change       = ( "up" | "down" ) interval | "reversed" | "mirrored" PITCH | "stretched" number ;
mark         = "tie" | "tremolo" | "trill" | "staccato" | "accent" | "tenuto" | "legato"
             | "pizzicato" | "bowed" | "muted" | "hold" | "strum" | "with" dynamic ;
dynamic      = "ppp" | "pp" | "p" | "mp" | "mf" | "f" | "ff" | "fff" ;

(* Credits *)
credits      = "credits" "{" { NL | credit | based } "}" ;
based        = "based" "on" string "{" { NL | credit } "}" ;
credit       = ( "composer" | "words" | "completed" | "arranger" | "editor" | "typesetter"
               | "publisher" | "source" | "address" | "license" | "changes" | "remark" ) string ;

(* Patterns *)
pattern      = "pattern" name [ "(" LOWNAME [ "=" value ] { "," LOWNAME [ "=" value ] } ")" ]
               "{" { NL | item | measure } "}" ;

(* Values with a name *)
named        = "note" LOWNAME [ for ] "=" pitch
             | "notes" LOWNAME [ for ] "=" item { item }
             | "chord" LOWNAME [ for ] "=" pitch { pitch }
             | "rhythm" LOWNAME [ for ] "=" beat { beat }
             | "number" LOWNAME "=" ( number | percent ) ;
for          = "for" name { "," name } ;
beat         = [ "rest" ] length [ TIMES ] ;

(* Playing pieces together *)
main         = "main" "{" { NL | setting | play } "}" ;     (* settings: tempo, meter, room and fade *)
play         = "play" ( string | { PREFIX } call ) [ "on" ( name | human ) ]
               [ "{" { NL | option } "}" ] ;
option       = "start" ( "measure" integer | time ) | "after" title
             | pan | "volume" percent | "repeat" integer
             | "for" ( integer "measures" | time ) [ "cut" ]
             | "own" "tempo" | fade | tone | effects ;

(* Making instruments *)
ensemble     = "ensemble" name "{" { NL | ( name | human ) [ "as" name ] [ setup ] } "}" ;
instrument   = "instrument" name [ "like" name ] "{" { NL | property | layer } "}" ;
layer        = "layer" name "{" { NL | property } "}" ;
property     = "range" PITCH "to" PITCH | "clef" name | "written" ( "up" | "down" ) interval
             | "kind" name | "strings" PITCH { PITCH } | "frets" integer
             | "names" name { name } | "tone" name | "midi" integer
             | "sound" string | "technique" mark string
             | "volume" percent | "octave" [ "-" ] integer
             | "loudness" dynamic "to" dynamic | synth | plugin ;
plugin       = "plugin" string [ "as" name ] [ "{" { NL | string percent } "}" ] ;   (* a name only in effects *)
synth        = "synth" "{" { NL | wave | "attack" span | "decay" span | "sustain" percent | "release" span
             | ( "lowpass" | "highpass" ) hertz [ "sharp" percent ] | "vibrato" hertz cents } "}" ;
wave         = "wave" ( "sine" | "triangle" | "saw" | "square" | "noise" ) [ percent ]
               { "octave" [ "-" ] integer | "detune" cents } ;
span         = number ( "ms" | "seconds" ) ;
effects      = "effects" "{" { NL | effect } "}" ;
effect       = effectkind [ "as" name ] | plugin ;
effectkind   = ( "lowpass" | "highpass" ) hertz [ "sharp" percent ]
             | "boost" hertz decibels
             | "compressor" decibels { "ratio" number | ( "attack" | "release" ) span | "gain" decibels }
             | ( "distortion" | "chorus" ) percent
             | "delay" ( span | length ) [ percent ] [ "feedback" percent ] ;
decibels     = [ "-" ] number "dB" ;
hertz        = number ( "Hz" | "kHz" ) ;
cents        = number "cents" ;

(* Small pieces *)
value        = PITCH | interval | length | string | ref ;
length       = LENGTH | number ;
interval     = INTERVAL | integer ;
time         = number ( "seconds" | "ms" ) ;
percent      = number "%" ;
name         = CAPNAME | LOWNAME ;
```

| Token | Form | Example |
|---|---|---|
| `PITCH` | `A` to `G` or `Do Re Mi Fa Sol La Si`; optional `#` `##` `b` `bb`; optional octave | `F#5`, `Mi4` |
| `LENGTH` | `whole half quarter eighth sixteenth thirtysecond` or `w h q e s t`, with an optional dot | `quarter`, `q.` |
| `INTERVAL` | A word or its short form | `perfectFifth`, `P5` |
| `PREFIX` | A name and a dot; spaces may follow, to line up columns | `vi.` |
| `CHORDNAME` | `A` to `G`, optional `#` or `b`, optional `m`, `7`, `m7`, `maj7`, `dim`, `sus4` | `D`, `Em`, `B7` |
| `TIMES` | `x` and a number | `x8` |
| `CAPNAME` | Starts with a capital | `Arpeggio` |
| `LOWNAME` | Starts with a small letter | `root`, `kick` |
| `CODE` | A rule number | `P201` |

### Reading rules

1. Comments run from `//` to the end of the line, except inside quotes.
2. A line break ends a line of notes. Elsewhere it is only a space.
3. **Capitals matter** inside measures: `Arpeggio` is a pattern, while `root` or `kick` is a pattern's input or a drum.
4. `chord` takes every note up to a length, `each`, a mark, a loudness word or the end of the line.
5. `each` reaches back to the start of the line or the previous `each`, and skips notes that already have a length.
6. Measure numbers are optional. A skipped number means silence, and so does a part that ends early. Going backwards is an error.
7. A pattern must state its lengths, unless it is written in measures.
8. Text right after a note belongs to that note.
9. `note`, `notes`, `rhythm` and `number` are words of Musica only at the start of a line outside every block. Elsewhere they can be names.
10. Where the grammar asks for a number or a percentage after a setting, the name of a `number` can stand too.
11. A loudness word alone on a line covers a block (`wide` in the grammar). In a measure it must come before the notes.
12. A `tie` must lead to the same note, by the same player, straight after it.
13. A short name cannot look like a length, such as `q`.
14. After `pluck` and a chord name, numbers are strings, not beats: 1 is the thinnest, 6 the thickest. Without numbers, the whole chord sounds together. For lengths use `each eighth`, or let the notes share the measure.
15. A pattern that is longer than a measure must be the only thing its instrument plays there. It continues into the next measures, where that instrument must have nothing written.
16. `tempo`, `meter`, `key`, `pickup`, `instrument` and `language` stand once before the music. After some music, they can come again.

## Layout

`musica fmt` tidies a file and never changes the music. It uses four spaces for each block and at most one empty line. A block on several lines has its `{` at the end of a line and its `}` alone. The spaces between notes stay as you wrote them, so you can line up columns.

## Open points

| Point | Current choice |
|---|---|
| What is one beat in 6/8 or 12/8? | The lower number: an eighth. Musicians usually feel a dotted quarter |
| One word line for several singers | Not allowed; each singer has their own |
| Two strings plucked at once | Not designed; use `chord` for now |
| Other chords by name, such as `G#m9`, or a chosen position on the neck | Not designed; write the notes with `chord` |
| Curved slur lines | `legato` only |

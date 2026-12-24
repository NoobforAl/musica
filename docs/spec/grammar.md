# Grammar

How Muse is written. **Draft:** the phase 1 user test may change it. Every word is explained in [keywords](keywords.md), and the [examples](../../examples/README.md) show it in use.

## The idea

```muse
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

Each instrument must fill the measure exactly, or play nothing in it. If not, Muse names the measure and the instrument.

Sharing must give an ordinary length. Three notes alone in a 4/4 measure are an error, because usually one was forgotten.

## Who plays?

- `vi.` holds until the end of the line, so `vi.D5 F5 A5` is all violin. Writing `vi.D5 vi.F5 vi.A5` is also fine.
- Two lines for the same instrument in one measure follow each other.
- A `part` can hold notes without `measure`. They follow each other and Muse counts the measures, so every note needs a length.
- With `instrument Piano` in the composition, or inside a `part`, no short name is needed.

## Notes

- Letters or Do Re Mi, mixed freely: `vi.E5` and `vi.Mi5` are the same note.
- `#` is sharp and `b` is flat: `F#5`, `Bb3`.
- Without a number, a note uses the octave of the note before it: `D5 F A` is D5 F5 A5. An instrument starts at octave 4, or at 3 if it reads bass clef.

## Singing

```muse
composition Chant {
    meter 4/4

    part human(woman, high) {
        A4 "Haaa" 2  C5 "Mi-" 1  B4 "o" 1
        A4 "Haaa" 3  rest 1
    }
}
```

- Write the note, then what is sung, then the length.
- A hyphen at the end shows that the word continues: `"Mi-" "o"`.
- A note with no text continues the last syllable.
- Text with no note repeats the last note: `"Haaaa" 1`. If there was none yet, Muse picks a comfortable note for that voice and says which.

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
| Rest | `rest quarter` |
| Repeat | `repeat 4 { measure { … } }` or `repeat 4 { D4 eighth }` |
| Different endings | `repeat 2 { … ending 1 { … } ending 2 { … } }` |
| Pattern | `pattern Arpeggio(root) { … }`, then `vi.Arpeggio(C4)` |
| Pattern from a file | `use "patterns/basic" as te`, then `te.Arpeggio(C4)` |
| Violin plays that | `vi.te.Arpeggio(C4)` |
| Loud, then softer | `f D5 half  dim C5 half` |
| Repeat a note quickly, in sixteenths | `A4 quarter tremolo` |
| Join two notes | `A5 eighth tie` |
| Silent for some measures | Skip the numbers: `measure 1 { … }` then `measure 9 { … }` |

## Formal grammar

For whoever builds the parser. `{ x }` means any number, `[ x ]` means optional, `|` means or. Quoted text is typed exactly. `NL` is the end of a line.

```text
file         = { NL | use | pattern | composition | main | instrument | ensemble } ;
use          = "use" ( name | human | string ) [ "as" name ] ;
human        = "human" "(" ( "woman" | "man" ) [ "," ( "high" | "middle" | "low" ) ] ")" ;
title        = name | string ;

(* Compositions *)
composition  = "composition" title "{" { NL | setting | part | section | order | music } "}" ;
setting      = "instrument" ( name | human )
             | "tempo" [ length "=" ] number [ "to" number ]
             | "meter" integer "/" integer
             | "key" PITCH ( "major" | "minor" )
             | "pickup" length
             | "by" string ;
part         = "part" ( name | human ) "{" { NL | setting | music | item } "}" ;
section      = "section" title "{" { NL | setting | part | music } "}" ;
order        = "order" title { "," title } ;
music        = measure | repeatmusic | allow ;
measure      = "measure" [ integer ] "{" { NL | item } "}" ;
repeatmusic  = "repeat" integer "{" { NL | music | ending } "}" ;
ending       = "ending" integer "{" { NL | music } "}" ;
allow        = "allow" CODE string ;

(* Inside a measure *)
item         = { PREFIX } ( sound [ length ] { mark }
                          | group | repeatnotes )
             | "each" length | dynamic | "cresc" | "dim" ;
sound        = pitch [ string ] | string | "rest" | "chord" pitch { pitch } | call ;
group        = "{" { NL | item } "}" [ length ] ;
repeatnotes  = "repeat" integer "{" { NL | item } "}" ;
pitch        = PITCH | LOWNAME { ( "+" | "-" ) interval } ;
call         = CAPNAME [ "(" value { "," value } ")" ] { change } ;
change       = ( "up" | "down" ) interval | "reversed" | "mirrored" PITCH | "stretched" number ;
mark         = "tie" | "tremolo" | "trill" | "staccato" | "accent" | "tenuto" | "legato"
             | "pizzicato" | "bowed" | "muted" | "hold" | "strum" ;
dynamic      = "ppp" | "pp" | "p" | "mp" | "mf" | "f" | "ff" | "fff" ;

(* Patterns *)
pattern      = "pattern" name [ "(" LOWNAME [ "=" value ] { "," LOWNAME [ "=" value ] } ")" ]
               "{" { NL | item | measure } "}" ;

(* Playing pieces together *)
main         = "main" "{" { NL | setting | play } "}" ;
play         = "play" ( string | { PREFIX } call ) [ "on" ( name | human ) ]
               [ "{" { NL | option } "}" ] ;
option       = "start" ( "measure" integer | time ) | "after" title
             | "pan" ( "center" | ( "left" | "right" ) [ percent ] )
             | "volume" percent | "repeat" integer
             | "for" ( integer "measures" | time ) [ "cut" ]
             | "own" "tempo" | "fade" ( "in" | "out" ) time ;

(* Making instruments *)
ensemble     = "ensemble" name "{" { NL | name [ "as" name ] } "}" ;
instrument   = "instrument" name [ "like" name ] "{" { NL | property | layer } "}" ;
layer        = "layer" name "{" { NL | property } "}" ;
property     = "range" PITCH "to" PITCH | "clef" name | "written" ( "up" | "down" ) interval
             | "kind" name | "strings" PITCH { PITCH } | "frets" integer
             | "sound" string | "technique" mark string
             | "volume" percent | "octave" [ "-" ] integer ;

(* Small pieces *)
value        = PITCH | interval | length | string ;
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
| `PREFIX` | A name and a dot, touching what follows | `vi.` |
| `CAPNAME` | Starts with a capital | `Arpeggio` |
| `LOWNAME` | Starts with a small letter | `root`, `kick` |
| `CODE` | A rule number | `P201` |

### Reading rules

1. Comments run from `//` to the end of the line.
2. A line break ends a line of notes. Elsewhere it is only a space.
3. **Capitals matter** inside measures: `Arpeggio` is a pattern, while `root` or `kick` is a pattern's input or a drum.
4. `chord` takes every note up to a length, `each`, a mark or the end of the line.
5. `each` reaches back to the start of the line or the previous `each`, and skips notes that already have a length.
6. Measure numbers are optional. A skipped number means silence, and so does a part that ends early. Going backwards is an error.
7. A pattern must state its lengths, unless it is written in measures.
8. Text right after a note belongs to that note.
9. A pattern that is longer than a measure must be the only thing its instrument plays there. It continues into the next measures, where that instrument must have nothing written.

## Open points

| Point | Current choice |
|---|---|
| What is one beat in 6/8 or 12/8? | The lower number: an eighth. Musicians usually feel a dotted quarter |
| Two hands on one piano | Two names: `use Piano as right` and `use Piano as left` |
| Curved slur lines | `legato` only |

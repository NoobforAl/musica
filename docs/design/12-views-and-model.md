# 12. One Composition, Two Views

How music written by measure and music written by part stay the same music. Also: loudness, words and credits.

## Decision

- There is **one model**: the Music IR. Both ways of writing produce the same IR.
- **By measure is the main way to write.** New files, the tutorial and the examples use it.
- **By part is fully supported**, for working on one line at a time.
- `musica fmt` never changes the view by itself. The composer chooses.

| Command | Result | Phase |
|---|---|---|
| `musica view song.muse --by part` | Shows the other view; the file is unchanged | 4 |
| `musica view song.muse --only alto,tenor` | Shows some players | 4 |
| `musica fmt song.muse --by part` | Rewrites the file in the other view | 4 |

### Why by measure?

Measured on the [Requiem example](../../examples/07-requiem.muse): 21 measures, 9 players.

| | By measure | By part |
|---|---|---|
| Lines covering everything that sounds in measure 4 | 15 | 179 |
| Lines covering the alto's first 8 measures | 119 | About 30 |
| Lines in the file | 375 | 519 |

Each view is good at one thing. Seeing what sounds together is what beginners and score readers need first, so it is the default. This is our judgement; the phase 1 user test must confirm it.

MusicXML made the same choice of two forms, *timewise* and *partwise*, and publishes stylesheets that convert between them. That shows the idea is sound.

## The model

Think of a table: one column for each measure, one row for each player.

```mermaid
flowchart LR
  MV["Written by measure"] --> T
  PV["Written by part"] --> T
  T["Table of cells<br/>player × measure"] --> IR["Music IR"]
  IR --> OUT["Sound, sheet music, checks"]
  T -->|"read column by column"| MV2["View by measure"]
  T -->|"read row by row"| PV2["View by part"]
```

- A **cell** is what one player does in one measure. It can exist only once; writing it twice is an error.
- The **timeline** belongs to everyone: measures, sections, repeats, tempo, meter and key.
- Changing the view **moves cells and does not rewrite them**. `Strike(D5, A4) x2` stays exactly that.
- Before saving a changed view, Musica compares the IR of both versions and refuses to save if they differ.

### What happens to each thing

| Written | In the other view |
|---|---|
| Notes, patterns, words, `also` and `then` lines | Move with their cell |
| Sections, and repeats that everyone plays | Stay outside; only the measures inside them are turned |
| `tempo`, `meter`, `key` | Stay outside. Inside a `part` they are an error, because they affect everyone |
| Loudness for everyone in one measure | `at measure 2 ff`, above the parts |
| A repeat in only one part | `same as measure 1` in the measures it repeats |
| A pattern longer than a measure | Stays in the measure where it starts |

### What can change

The music never changes. The *layout* can, once: spacing, blank lines, the order of players in a measure, and one-player repeats become the standard form. After that, changing back and forth gives identical text. A comment about a whole measure has no natural place among parts; where it goes is still open.

## At the same time, or one after the other?

| Written | Meaning |
|---|---|
| Lines for different players in a measure | Together, from the start of the measure |
| `chord D4 F4 A4` | Together, one player |
| `also piano. C3 G3` | A second line for the same player, at the same time (left hand) |
| `then piano. C3 G3` | Continues that player's line above |
| A second line without either word | Error: Musica asks which one is meant |
| Two players on one line | Error |

## Loudness

Where the word is written decides what it covers.

| Written | Covers |
|---|---|
| Alone on a line in the composition | Everyone, to the end |
| Alone on a line in a section | Everyone, this section |
| Alone on the first line of a measure | Everyone, this measure |
| Alone on a line in a part | That player, this part |
| `violin. f` alone on a line, outside a measure | The same, without a `part` |
| Before a note: `D5 mp A5` | That player from A5, until their next loudness word or the end of the section |
| In an `also` line: `also p C3` | That line only, from C3 |
| After a note: `A5 with f` | That note only |

**If several cover a note, the one that started last wins.** If two start together, the smaller one wins. When a section or measure ends, its loudness ends too, so a section sounds the same wherever `order` puts it. With no word at all, the loudness is `mf`.

A word before a note in the top line is for all lines of the player, because on most pages one sign stands between both hands. A line of its own has its own words (2026-12-31). Lines are known by their order; only `ir` numbers them, so that names could come later without touching the readers.

The IR stores each as a level, its player and line, and its start and end. Export to MusicXML writes the result for each part, and for each line where they differ: with its staff, its voice, and a number for each wedge. Import reads the same. A word of the first voice, or of the first staff only, is for the whole player, because most programs write it so.

## Words

Words are music data, not comments. Each syllable is attached to a note.

```musica
use Alto as alto

composition Words {
    meter 4/4
    language Latin

    measure 1 {
        alto. A4 quarter  C5 half  B4 A4 each eighth
        sings "stri- _ cte _"
    }
}
```

- `sings` belongs to the line above it.
- A space or a hyphen moves to the next note. A hyphen also means the word continues, even into the next measure.
- `_` holds the syllable for one more note.
- Rests are skipped, and tied notes count once.
- The number of syllables must match the number of notes. Otherwise the message names the measure and singer.
- `sings verse 2 "…"` adds a second verse.
- Text beside a note, `A4 "Haaa" 2`, gives the same result. It suits short phrases.

| IR field | Values | MusicXML |
|---|---|---|
| `text` | The syllable | `text` |
| `kind` | `single`, `begin`, `middle`, `end` | `syllabic`, the same four |
| `extends` | Further notes it covers | `extend` |
| `verse` | 1, 2, … | `number` |
| `language` | Such as Latin | `xml:lang` |

### Latin

| Question | Finding (GitHub, December 2026) |
|---|---|
| Can Musica store, check and print Latin? | Yes. The model does not depend on the language |
| Does OpenUtau sing Latin? | **We found no Latin support.** Its `LatinDiphonePhonemizer` is a shared base for languages such as German and French |
| What is closest? | Italian, which OpenUtau supports. Church Latin sounds similar **[Background]** |
| Other sources of Latin pronunciation? | espeak-ng has Latin rules, but it is GPL-3.0 and needs long vowels marked |

So Latin is first for *writing*. For *singing*, phase 10E first tests Latin text with an Italian voice. Do not promise sung Latin before that test succeeds. Pronunciation also differs between countries, so it will need its own setting.

## Credits and licences

```musica
composition "Dies irae" {
    credits {
        composer "Wolfgang Amadeus Mozart"
        based on "Mutopia-2014/03/24-364" {
            typesetter "Martin Norbäck"
            source     "Breitkopf & Härtel, 1877"
            license    "CC0-1.0"
        }
        changes "Winds and brass left out."
    }
}
```

Three things can have different terms, so Musica keeps them apart:

1. **The work**, such as Mozart's music and the text.
2. **The edition it was copied from**, in `based on`.
3. **The sounds**, from each instrument package. Some require credit.

`license` directly in `credits` is for this composition. If it is missing, the project's licence in `muse.toml` applies.

| Export | Where credits go |
|---|---|
| MusicXML | `identification`: `creator`, `rights`, `source`, `relation`; the rest in `miscellaneous` |
| MIDI | Copyright and text events; sung text as lyric events |
| WAV, FLAC | Standard text tags |
| Every export | Optional `credits.txt` with work, editions and sounds |

Rules for the checker:

- Licence names use the [SPDX list](https://spdx.org/licenses/), or free text marked as unknown.
- **Warn** if `based on` has no licence, or if the source requires the same licence and the project uses another.
- Never remove credits silently. An export that cannot hold them says so.
- Musica records what people state. It does not decide whether something is legal; public domain rules differ between countries.

### The Requiem example

| Item | Finding |
|---|---|
| Score source file | States `CC0-1.0` |
| Mutopia's page for the piece | States "Public Domain" and links to an older Creative Commons dedication, which is not the same document as CC0 |
| MIDI file | Offered on the same page. The file itself contains no copyright text. Used only to check our notes, and not stored in this repository |
| Our copy | Records both statements in its `credits` |

Both statements allow reuse. The mismatch is a good example of why Musica needs a `remark` as well as a licence name.

## What the Requiem showed

| Problem found | Change |
|---|---|
| Two lines for one player were silently played one after the other, though they look simultaneous | `then` or `also` is required |
| `tempo` was allowed inside one part | Only outside parts |
| It was unclear who an `f` was for and when it ended | The loudness rules above |
| A repeat in one part cannot be shown by measure | `same as measure 1` |
| `//` in a web address was read as a comment | Text in quotes is never a comment |
| A comment at the end of a one-line measure would hide its `}` | The formatter uses several lines there |
| Long names made columns uneven | Spaces are allowed after the dot: `alto.    A4` |
| Many equal notes were tedious | `D4 x3`, and `each` can carry a mark: `each half tremolo` |

## How it was tested

With throwaway scripts, not with Musica itself:

- All 896 separately played notes in the nine parts match the MIDI file of the source edition. One was changed later: the last organ note of measure 15 is G#3, because the edition's G natural is most likely a typing mistake. The chord is G#, and measure 12 has the same figure with F#.
- Four examples were turned to the other view and back. Pitch, timing, marks, loudness and syllables stayed the same.
- The Requiem came back as exactly the same text.

Not tested yet: `cresc` and `dim`, several verses, `order`, shared repeats with parts inside, and comments about whole measures.

## Open questions

| Question | Decided by |
|---|---|
| Four singers with the same words repeat them four times. Should one line serve all? | Phase 1 user test |
| Can one loudness word cover a group, such as all strings? | Phase 4 |
| Where do comments about a whole measure go when viewed by part? | Phase 4 |
| Two words on one note, common in Latin and Italian | Phase 7 |

# 03. Language Design

**Status: proposal.** The owner chose this style on 2026-12-24. Phase 1 tests it with musicians before it is frozen.

This page explains *why* the language looks as it does. For how to write it, see the [grammar](../spec/grammar.md), the [keywords](../spec/keywords.md) and the [examples](../../examples/README.md).

## Principles

1. **Use words a musician already says:** `measure`, `half`, `chord`, `tempo`.
2. **Fast to write.** Short names (`vi.`), short lengths (`q`), and no length at all when notes share a measure equally.
3. **Few symbols.** Mostly `{ }` and the dot in `vi.D5`.
4. **Find mistakes early.** Every measure is checked, and the message names the measure and the instrument.
5. Every piece ends, and gives the same result every time.

## Main choices

| Choice | Reason |
|---|---|
| `{ }` around things that belong together | Clear start and end. Line breaks and indentation stay free |
| `measure 1 { … }` | A mistake stays inside one measure, and people can say "measure 7" |
| `vi.D5 F5 A5`, short name once for each line | Less typing. Repeating `vi.` is also allowed |
| `D5 quarter`, `D5 q` or `D5 1` | Words are easy to learn, letters are fast, numbers count beats |
| `each eighth` after many notes | Fast passages need the length only once |
| By measure is the main way to write; by part is also supported | See everything that sounds together. Both are [views of one model](12-views-and-model.md) |
| `use Violin as vi` | One word for instruments and files |
| `pattern` covers reusable music and functions | One idea to learn |
| `rhythm tap = 1 1 1 1`: the kind, the name, `=` | A small idea needs no block. The kind makes the line readable and mistakes clear |
| `main` plays several compositions together | Each composition can still be played alone |
| No `;`, `:` or `\|` | Not needed, and unfamiliar to many musicians |

**Rejected:** a layout like a printed score, with rows and `|` between bars. It was compact, but the owner found it had too many unfamiliar signs.

## Meaning

- **Pitch.** C4 is middle C and A4 is 440 Hz. A note is written as it *sounds*. Musica transposes it when printing a part. C# and Db stay different notes.
- **Length** is exact, so triplets never drift.
- **`staccato` and similar words** change how a note is played, not its length on paper.
- **Repeats** always have a number, so a piece always ends. `play Rain { for 30 seconds }` plays only complete repeats unless you add `cut`.
- **Patterns** can use other patterns, but not themselves.
- **Loudness** covers the block, line or note where it is written. See the [rules](12-views-and-model.md#loudness).
- **Tempo in `main`** applies to every composition it plays, unless one says `own tempo`. A composition is never changed by being played in `main`.
- **Layer or ensemble?** One player making several sounds is a `layer`. Several players are an `ensemble`.

Other design documents use *arrangement* for what `main` describes, and *piece* for a composition.

## Singing

```musica
composition Chant {
    meter 4/4

    part human(woman, high) {
        A4 "Haaa" 2  C5 "Mi-" 1  B4 "o" 1
    }
}
```

The words are part of the music from the start, so they can be printed and checked. Longer text goes under the notes with `sings`. See [words and Latin](12-views-and-model.md#words). *Hearing* them comes in stages:

| Stage | Sound | Phase |
|---|---|---|
| 1 | The melody, with a simple synth sound | 3 |
| 2 | Recorded choir singing "ah" or "oh", if a suitable free recording is found | 5 |
| 3 | Real words, sung | [Later](../open-checks.md#phase-10) |

Stage 3 is hard. Pronunciation depends on the language, and good singing voices are large and often have restrictive licences.

| Project | Licence of the software | Note |
|---|---|---|
| [OpenUtau](https://github.com/openutau/OpenUtau) | MIT | Active; a full editor with many community voices |
| [DiffSinger](https://github.com/openvpi/DiffSinger) (OpenVPI) | Apache-2.0 | Active; most natural approach of the three, needs trained voices |
| [NNSVS](https://github.com/nnsvs/nnsvs) | MIT | No update since 2023 |

Checked on GitHub in December 2026; none has been tried yet. **Each voice has its own licence**, separate from the software.

## A playability warning

```musica
composition Impossible {
    instrument Guitar
    meter 4/4
    measure 1 { chord E2 F2 B3 half  chord E2 B2 E3 G3 B3 E4 half }
}
```

```text
warning P201: these notes cannot sound together on this guitar
  measure 1, beat 1, Guitar

    chord E2 F2 B3 half
          ^^^^^ E2 and F2 both need the lowest string

  Certain, for a guitar tuned E2 A2 D3 G3 B3 E4.
  Try: move F2 up to F3, or give E2 to another instrument.
```

The second chord is an ordinary E minor and passes.

## Project file

```toml
# muse.toml
[project]
name = "evening"
authors = ["Your Name"]
license = "CC-BY-4.0"       # for your music

[lint.severity]
P201 = "error"              # or "warning", or "off"
```

Musica reads the `muse.toml` in the folder of the piece, or in the closest folder above it. `edition`, `[dependencies]` and a lint `profile` are planned for phases 6 and 9; until then Musica says that it does not know them. Only larger projects need the file. Music never goes in it.

## Tested so far

A throwaway parser, built from the grammar document, reads every example. A separate check adds up every measure. The hardest example is 21 measures of Mozart's [Dies irae](../../examples/07-requiem.muse) for nine players. See [what it showed](12-views-and-model.md#what-the-requiem-showed).

This shows the grammar is consistent. It does not show that musicians like it; phase 1 tests that.

## Open questions

| Question | Decided by |
|---|---|
| Which lengths do people prefer: words, letters or beats? | Phase 1 user test |
| Do people understand notes that share a measure? | Phase 1 user test |
| Do people prefer writing by measure or by part? | Phase 1 user test |
| What is one beat in 6/8? | Phase 1 user test |
| Can an Italian voice sing Latin well enough? | Phase 10E |

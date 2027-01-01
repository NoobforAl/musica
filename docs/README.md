# Musica: Blueprint and Roadmap

Musica is a text language for composing music. One source file can be played, exported, printed as sheet music, and checked for whether people can actually perform it.

**Status:** phases 1 to 9 are built: Musica checks music, plays it, warns about what nobody can play, saves it as sound, MIDI or sheet music, and helps in VS Code. To try it, see the [website](https://noobforal.github.io/musica/) or the [tutorial](tutorial.md). Some [checks](open-checks.md) are still open, above all the [musician test](phase1/README.md). Research date: December 2026.

## Summary

- **Go** compiles the language. A small, separate **C++ program** makes the sound. They exchange simple messages, so neither depends on the other's internals.
- The compiler builds a symbolic **Music IR** for notation and analysis, then a flat **Performance Plan** for audio and MIDI.
- Music can be written **by measure or by part**. Both are views of the same IR.
- Musical time uses exact fractions, so tuplets never drift.
- Reusable music is one idea, the **`pattern`**. Patterns always finish and always give the same result.
- **Playability analysis** is the distinctive feature. It is tested in phase 1 and appears in the first release.
- Existing standards are reused: SFZ, MusicXML, MIDI and LSP.
- The first audio stack is **miniaudio and sfizz**, both permissively licensed. JUCE, LLVM and plugins are not needed.

```musica
use Violin as vi
use Cello as vc

composition Hello {
    tempo 96
    meter 4/4

    measure 1 {
        vi.D5 quarter  F5 quarter  A5 half
        vc.D3 whole
    }
}
```

## Phases

| Phase | Result | Complexity | Effort |
|---|---|---|---|
| 1. Validation (built) | Tested ideas, frozen specification | Medium | 1 |
| 2. Compiler core (built) | Checks and formats music | High | 3 |
| 3. First sound (built) | Plays, renders, exports MIDI | High | 3 |
| 4. Reuse and MVP (built) | **v0.1:** patterns, `main`, first warnings | High | 3 |
| 5. Instruments (built) | User-defined instruments, 43 recorded ones, SF2 and SFZ files | High | 2–3 |
| 6. Playability (built) | [Fingering and theory analysis](design/06-linter-playability.md), chords by name | Very High | 4 |
| 7. Notation (built) | [Sheet music, printed or handwritten, MusicXML, import](design/11-musicxml.md) | High | 3 |
| 8. Editor (built) | [Language server](spec/editor.md), [VS Code extension](../editors/vscode/README.md) | Medium | 2 |
| 9. Packages (built) | [Sharing instruments and sounds](packages.md) | High | 2–3 |
| [10. Production](open-checks.md#phase-10) | [Expression](spec/playing.md#feel) and [mixing](spec/playing.md#mixing) (built); plugins, live, singing | Very High | 5+ |

**Also open:** better [sounds](open-checks.md#better-sounds).

Effort is relative to phase 1. These are rough judgements, probably wrong by up to a factor of two, and assume the same team throughout. They are not dates.

```mermaid
flowchart LR
  P1["1 Validation"] --> P2["2 Compiler"] --> P3["3 Sound"] --> P4["4 MVP"]
  P4 --> P5["5 Instruments"]
  P4 --> P7["7 Notation"]
  P4 --> P8["8 Editor"]
  P5 --> P6["6 Playability"]
  P5 --> P9["9 Packages"]
  P5 --> P10["10 Production"]
  P5 -.-> P7
  P7 -.-> P8
```

Solid arrows are required; dotted arrows cover part of the phase. Phases 1 to 4 run in order. After that, 5, 7 and 8 can overlap.

**The key checkpoint is the end of phase 4.** If musicians do not choose to use the MVP, improve it before continuing.

## Design documents

| Document | Contents |
|---|---|
| [01 Requirements review](design/01-requirements-review.md) | What changed from the brief, and what was missing |
| [02 Research](design/02-research.md) | Existing tools, libraries, formats and sources |
| [03 Language](design/03-language.md) | Syntax, meaning and examples |
| [04 Architecture](design/04-architecture.md) | Compiler, IR, time and audio engine |
| [05 Instruments and packages](design/05-instruments-packages.md) | Instrument model, assets, registry |
| [Deep check](deep-check.md) | How Musica judges harmony, melody, rhythm, structure, tension and coherence, and how well it works |
| [The judge](judge.md) | How far the model behind `musica compare` can be trusted |
| [06 Linter and playability](design/06-linter-playability.md) | Rules, certainty, algorithms |
| [07 Decisions](design/07-decisions.md) | The 14 critical questions and 15 more |
| [08 Folder structure](design/08-folder-structure.md) | Repository and user project layout |
| [09 MVP, risks and review](design/09-mvp-risks-review.md) | Testing, security, licensing, self-critique |
| [10 Audio tools](design/10-audio-tools.md) | C++ libraries, file formats and sound libraries |
| [11 MusicXML](design/11-musicxml.md) | Mapping, tools, import and tests |
| [12 Views and model](design/12-views-and-model.md) | By measure and by part, loudness, words, credits |

## Language specification (draft)

| Document | Contents |
|---|---|
| [Keywords](spec/keywords.md) | Every word and symbol, with examples |
| [Help](spec/help.md) | The meaning and an example of every word, as shown in editors |
| [Editors](spec/editor.md) | What `musica lsp` offers, and how to set it up |
| [Instruments](spec/instruments.md) | Planned instruments, ranges and sound sources |
| [Grammar](spec/grammar.md) | Diagrams, common patterns and formal rules |
| [Meaning](spec/meaning.md) | Exact rules for notes, measures, repeats and time |
| [Messages](spec/messages.md) | Every mistake, with its message and suggestion |
| [Playing](spec/playing.md) | What each word does to the sound |
| [Plan](spec/plan.md) and [protocol](spec/protocol.md) | What the compiler sends to the audio engine |
| [Packages](dependencies.md) | Every Go and C++ package, its licence and why it is used |
| [Examples](../examples/README.md) | 15 pieces to read, a whole Chopin étude as a project of several files, and deliberate mistakes |

## What the owner needs to do

1. Find 5 to 8 musicians for the [first test](phase1/README.md). The language can still change until then.
2. Check the trademarks of the name Musica before public release. The language was called Muse until 2026-12-26.

## Where each requested report section is

| Section | Document |
|---|---|
| 1 Executive summary | This page |
| 2 Vision and requirements | 01 |
| 3 Comparative research | 02 |
| 4–5 Language and syntax | 03 |
| 6–8 Compiler, IR, audio engine | 04, 10 |
| 9 Instruments and packages | 05 |
| 10 Linter and playability | 06 |
| 11 Timing, patterns, loops, functions | 03, 04 |
| 12 Notation and interoperability | 02, 04, 11 |
| 13 Package ecosystem | 05 |
| 14–17 Developer experience, testing, security, risks | 09 |
| 18 Roadmap | Phase plans |
| 19 MVP | 09 |
| 20 Repository structure | 08 |
| 21 Final decisions | 07 |

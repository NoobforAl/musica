# 09. MVP, Quality, Security, Risks and Final Review

## MVP definition

The MVP is the result of **phases 1 to 4**. It answers one question: *will a musician choose to write a short multi-part piece in Muse and find the feedback useful?*

**In the MVP**

- Notes, rests, chords, ties, tuplets, voices, dynamics and basic articulations.
- Metre, key and tempo changes, including ramps.
- `pattern` with parameters, `repeat` with endings, and transposition.
- Pieces, and arrangements with start, pan, gain and repeat.
- 17 core instruments: piano, strings, harp, woodwinds, brass, timpani, guitar and bass guitar ([list](../spec/instruments.md)), and a test synth.
- Commands: `init`, `check`, `fmt`, `lint`, `play`, `render` (WAV) and `export midi`.
- Proven playability checks: range, too many notes, and guitar string conflicts.

### Not in the MVP

- Sheet music and MusicXML (phase 7).
- User-defined and layered instruments, SF2 (phase 5).
- Fingering-based playability and theory rules (phase 6).
- Language server (phase 8).
- Remote packages and registry (phase 9).
- Effects, automation, plugins and live mode (phase 10).
- A GUI, audio recording, machine-learned generation, physical modelling and native code generation: not planned.

## Developer experience

| Command | Purpose | Phase |
|---|---|---|
| `muse init` | Create a project | 2 |
| `muse check` | Report errors | 2 |
| `muse fmt` | Format source; `--by part` or `--by measure` changes the view | 2, 4 |
| `muse view` | Show the other view, or only some players | 4 |
| `muse export midi` | Write MIDI | 3 |
| `muse play` | Play a piece or arrangement, optionally from a bar | 3 |
| `muse render` | Write audio | 3 |
| `muse lint` | Playability and style | 4 |
| `muse explain` | Describe a diagnostic | 4 |
| `muse instruments` | List instruments, ranges and articulations | 5 |
| `muse export musicxml`, `muse score` | Notation | 7 |
| `muse import` | MIDI and MusicXML to Muse | 7 |
| `muse lsp` | Editor support | 8 |
| `muse package …` | Dependencies | 9 |

There is no separate `muse build`. Every command compiles what it needs, and "build" is a programmer's word.

Messages use musical terms: "bar 5 has 3½ beats but 4/4 needs 4", never "unexpected token".

## Testing strategy

| Area | Method |
|---|---|
| Lexer, parser | Golden trees; fuzzing: never crash or hang on any input |
| Formatter | Formatting twice equals once; meaning never changes |
| Semantic analysis | One valid and one invalid example for each rule |
| Timing | Property tests: durations of parts sum to the whole; conversions round-trip; compare with high-precision arithmetic |
| Music IR | Structural validation; cursor output equals full expansion |
| Loops and patterns | Zero, one and many repetitions; `cut` and `whole` at exact boundaries; event limit |
| Theory | Tables of known values, cross-checked with music21 |
| Playability | Playable repertoire and impossible passages; brute force compared with the optimised algorithm on small cases |
| MIDI | Golden files; read back with an independent library |
| MusicXML | Validate against the schema; round-trip Muse → XML → Muse; open in MuseScore |
| Audio | Hash of test-synth output on one platform; onset time, level and spectrum within tolerance across platforms |
| Real-time safety | Sanitizers; a debug build that traps allocation in the audio callback |
| Protocol | Truncated, oversized and wrong-version messages; engine killed mid-play |
| Performance | Budgets on reference scores, tracked over time |
| Platforms | CI on Windows, macOS and Linux |

**Reference works.** A single melody, a two-part Bach invention, a string quartet movement, and finally a movement of Mozart's Requiem. The compositions are public domain. Modern *editions* and existing encodings may not be, so check each source file.

Checked on 2026-12-24:

| Work | Source | Licence | Use |
|---|---|---|---|
| Single melody with words | [OpenScore Lieder](https://github.com/OpenScore/Lieder) | CC0-1.0 | Yes |
| String quartet movement | [OpenScore String Quartets](https://github.com/OpenScore/StringQuartets) | CC0-1.0 | Yes |
| Mozart, Requiem | [Mutopia](https://www.mutopiaproject.org/cgibin/piece-info.cgi?id=364) | CC0-1.0, see the [note](12-views-and-model.md#the-requiem-example) | Yes |
| Bach, Invention 1 | Mutopia | Says both CC BY-SA 4.0 and 3.0 | **Do not copy.** Type the notes from the Bach-Gesellschaft score, whose copyright has expired |

**Budgets [Assumption].** On an ordinary laptop: checking a 10,000-note piece under 200 ms; editor feedback under 100 ms; offline rendering of 20 parts faster than real time.

## Security

| Threat | Response |
|---|---|
| Malicious package | Data only, no scripts or code |
| Tampered download | SHA-256 in the lockfile; signatures in phase 9 |
| Archive writing outside its folder | Reject absolute paths, `..` and links |
| Source that expands without limit | No recursion; event limit |
| Malformed samples or SFZ attacking C++ parsers | Fuzz the loaders; separate engine process with reduced privileges where the system allows |
| Imported XML attacks | External entities disabled; size limits |
| Look-alike package names | Owner prefixes; reserved names |
| Third-party plugins (phase 10) | Separate process, explicit consent. Isolation contains crashes but is **not** a full sandbox |

## Licensing

| Component | Licence | Obligation |
|---|---|---|
| miniaudio | Public domain / MIT-0 | None |
| sfizz | BSD-2-Clause, with several bundled dependencies | Include all notices |
| FFmpeg | LGPL-3.0 build | Separate, replaceable files; notices; offer the source. [Rules](../dependencies.md#ffmpeg-rules) |
| FlatBuffers | Apache-2.0 | Include notice |
| FluidSynth | LGPL-2.1 | Dynamic linking, replaceable library, notices |
| Verovio | LGPL-3.0 | Keep as a separate program |
| CLAP, VST3 | MIT | Notices; Steinberg's trademark rules still apply to the VST name and logo |
| JUCE, ASIO SDK | AGPLv3 / GPLv3 or commercial | Not used |
| MuseScore, LilyPond | GPL | Run only as programs the user installed |

- Every sample library needs its own review, since "free" often excludes redistribution or commercial use.
- CI generates the third-party notices file and fails on an unapproved licence.
- Music has its own credits and licences, separate from Muse's. See [credits](12-views-and-model.md#credits-and-licences).
- A specialist should review licensing before a commercial release.

## Risks

| Risk | Likelihood | Impact | Response |
|---|---|---|---|
| Musicians find text notation unattractive | High | Critical | Test in phase 1 before building; import existing work |
| Playability gives false alarms | High | High | Certainty labels, repertoire tests, demote weak rules |
| Scope grows towards a DAW | High | High | The MVP list; phase exit criteria |
| sfizz stalls or changes | Medium | Medium | Pinned commit; the sampler sits behind one interface |
| Notation output looks poor | Medium | High | Prototype in phase 1; export so users can finish elsewhere |
| Name conflict | Medium | High | Check before release |
| Audio differs between platforms | High | Low | Tolerance-based tests |
| Engine packaging and code signing | Medium | Medium | Ship test builds from phase 3 |
| Too much work for a small team | High | High | Every phase from 3 onward ends in something usable |

## Final review of this proposal

**Removed as overengineering:** LLVM, binary Music IR, a dependency solver, a hosted registry at launch, tree-sitter as the main parser, declared scores, and separate pattern and function systems.

**Still heavier than it could be**

- *FlatBuffers.* JSON alone may suffice. Phase 3 starts with JSON and adopts FlatBuffers only if measurements justify it.
- *Six playability families.* Start with fretted and keyboard. Add others when each can meet its accuracy target.
- *Arrangements and tempo modes.* `own tempo` is subtle. If phase 4 users misunderstand it, restrict it.

**Known weak points**

- Text input suits composed music better than improvised or beat-driven production. Producers may be a poor first audience. **[Assumption]** Start with composers and arrangers who already read notation.
- Expressive playback of written music is a deep problem. The MVP will sound mechanical, and should say so.
- Player limits are initial guesses until teachers review them.

## Open questions

1. Is Verovio's output good enough without manual layout control?
2. Should `follow` scale a piece's internal tempo changes instead of ignoring them?
3. Should singers with the same words share one line of text?
4. How is language stability promised across editions?
5. Who maintains the official instrument library?

# 04. Architecture

## Overview

```mermaid
flowchart LR
  SRC[".muse source"] --> SYN["Parser<br/>syntax tree"]
  SYN --> SEM["Semantic analysis<br/>names, types, bars"]
  SEM --> IR["Music IR<br/>symbolic, immutable"]
  IR --> LINT["Linter and<br/>playability"]
  IR --> DEEP["Deep check"]
  IR --> XML["MusicXML"] --> VER["Verovio: SVG"]
  IR --> PERF["Performer"]
  PERF --> PLAN["Performance Plan<br/>flat, absolute time"]
  PLAN --> MIDI["MIDI export"]
  PLAN -->|"stdin/stdout"| ENG["musica-engine (C++)"]
  ENG --> SPK["Speakers"]
  ENG --> WAV["WAV / FLAC"]
```

Everything is Go except `musica-engine` and `musica-plugin-host`. The engine starts one `musica-plugin-host` for each plugin that the person has allowed, and shares only a piece of memory with it. No other program of Musica loads code from someone else.

## Compiler stages

| Stage | Input to output | Notes |
|---|---|---|
| Lexer and parser | Text to lossless syntax tree | Keeps comments and spacing for the formatter; recovers from errors for the editor |
| Resolver | Tree to resolved names | Imports, scopes, detection of circular patterns |
| Checker | Names to typed tree | Types, bar lengths, instrument capabilities |
| Builder | Typed tree to Music IR | Shares repeated content |
| Linter | Music IR to diagnostics | Never changes the IR |
| Deep check | Music IR to findings and ratings | `internal/analysis`. Runs only when asked, and never changes the IR |
| Sound check | Finished sound of each player to findings | `internal/listening`. Runs only when asked |
| Performer | Music IR to Performance Plan | Applies tempo, dynamics, articulation, arrangement |

Errors accumulate. One mistake must not hide the next.

## Time

Musical time and absolute time are different types throughout.

| Domain | Representation | Why |
|---|---|---|
| Musical | Fraction of a whole note, 64-bit numerator and denominator | Triplets, septuplets and nested tuplets are exact. No drift |
| Absolute | 64-bit integer count of 1/705,600,000 s ("flicks") | Divides evenly by 44.1, 48, 88.2, 96 and 192 kHz. The range is centuries |
| MIDI | Ticks, 960 per quarter by default | Only at export. Each position is converted from its exact value, so rounding never accumulates |

**Why not ticks everywhere?** At 1920 ticks per quarter, a quarter-note septuplet needs 274.28… ticks per note. Any tick size fails for some tuplet.

Fraction overflow is detected and reported, never silently wrapped.

**Tempo map.** An ordered list of segments, constant or linear ramp.

- Constant: `seconds = quarters × 60 / bpm`, computed exactly.
- Ramp from `b0` to `b1` over `L` quarters, with `k = (b1 − b0) / L`: `seconds = (60 / k) × ln((b0 + k·x) / b0)`.

The ramp needs a logarithm, so this is the only place floating point touches timing. The result is rounded to flicks at once. Tests allow one sample of difference between platforms for events inside a ramp.

A metre map converts bar and beat to musical position. Neither map refers to the other.

## Music IR

### Properties

- **Immutable.** Each edit yields a new version sharing unchanged parts. This makes caching and concurrent reading safe.
- **Symbolic.** Repeats, pattern calls and transformations remain nodes.
- **Traceable.** Each node records its source location and the pattern call that produced it.
- **Format-independent.** No MIDI numbers, no XML concepts, no engine settings.

### Schema (illustrative)

```text
Project      { edition, pieces[], instruments[], arrangements[] }

Piece        { id, name, credits, language, timeline, players[], cells, loudness[], lyrics[], tracks[] }
Timeline     { measures[], sections[], repeats[], order, meterMap, tempoMap, keyMap }
Player       { id, name, label, instrument: InstrumentRef, staves, volume, pan }
Cell         { player, measure, span, lines: NodeRef[] | sameAs: CellRef }   // one per player and measure
Loudness     { change: level | cresc | dim, players: all | PlayerRef, from, to }
Syllable     { note: NoteRef, verse, text, kind, extends, language }
Credits      { people[], license?, basedOn[], changes[], remarks[] }

Node =
  | Note      { pitch, duration, tie, articulations[], playback? }
  | Chord     { pitches[], duration, tie, articulations[], playback? }
  | Rest      { duration }
  | Sequence  { children[] }
  | Parallel  { voices[] }
  | Tuplet    { actual, normal, child }
  | Span      { kind: slur | hairpin | …, child }
  | Mark      { kind: dynamic | text | …, value }
  | Repeat    { count, child, endings[] }
  | Instance  { pattern, arguments, body: NodeRef }
  | Transform { kind, parameters, child }

Pitch        { letter, alteration, octave }       // spelling kept
Playback     { gate? | soundLength?, velocity? }

Arrangement  { id, tempoMap?, meterMap?, items[], tracks[] }
PlayItem     { piece: PieceRef, start, tempoMode, repeat, gain, pan }
Clip         { asset: ContentHash, start, offset, length, gain, fades }
```

Every node caches its total duration.

Writing by measure and by part both fill the same `cells`. The view is a property of the source file, never of the IR. See [views and model](12-views-and-model.md).

### Example

`repeat 2 { pulse(D2) }` becomes:

```text
Repeat count=2 duration=1/1
└─ Instance pulse(root=D2) → body #41 duration=1/2   [theme.muse:22:16]
   body #41: Sequence
     Note D2 1/8 · Note A2 1/8 · Note D3 1/8 · Note A2 1/8
```

Body #41 is stored once however often it is called with `D2`.

### Reading without expanding

Consumers ask for a range: *events of part X from bar 40 to bar 44*. A cursor walks the tree, using cached durations to skip whole repeats. This borrows Strudel's time-span query while keeping ordinary bars. The linter and performer share one cursor, so they cannot disagree about what a piece contains.

An event limit (1,000,000 by default, configurable) stops nested repeats from producing billions of events.

### Ownership

| Item | Owned by | Referenced by |
|---|---|---|
| Notes | A pattern or a cell | Instances |
| Tempo, metre, key | The piece | Nothing outside it |
| Start, gain, pan, repeat | The arrangement item | Nothing |
| Audio files | The project or a package, by content hash | Clips and instruments |

A piece never knows which arrangements use it.

## Performance Plan

A flat list, sorted by time, for one arrangement or piece:

```text
Plan       { version, sampleRateHint, instruments[], tracks[], events[], automation[], clips[] }
NoteEvent  { start, length, musicalStart, track, instrument, frequencyOrKey, velocity, articulation, sourceId }
Clip       { start, offset, length, track, assetHash, gain, fades }
Automation { track, parameter, points[] }
```

- `start` and `length` are in flicks. `musicalStart` is retained for MIDI export and the playback cursor.
- `sourceId` lets an editor highlight the note being played.
- Encoded as JSON. FlatBuffers only if loading becomes too slow. The exact format is in the [plan](../spec/plan.md).
- The schema is versioned; the engine refuses versions it does not know.

## Audio engine

```mermaid
flowchart LR
  P["Plan"] --> SCH["Scheduler"]
  SCH --> V1["Sampler: sfizz"]
  SCH --> V2["Test synth"]
  SCH --> V3["Clip player"]
  V1 & V2 & V3 --> TR["Track gain and pan"]
  TR --> BUS["Master bus"]
  BUS --> DEV["Device: miniaudio"]
  BUS --> FILE["File writer"]
```

- **One render path.** Live playback and offline export call the same block function. Only the output differs.
- **Real-time rules.** The audio callback only copies sound that another thread prepared up to 0.7 seconds before. It never allocates, locks, logs or reads files. So a slow disk does not interrupt the music, and playback sounds exactly like the file.
- **Test synth.** A small sine/saw generator gives sound with no downloads and stable output for tests.
- **Determinism.** Offline rendering uses fixed block sizes and seeded randomness. Target: bit-identical on one platform, within a tolerance across platforms.
- **No bar or beat logic.** If the engine needs musical knowledge, the design is wrong.

| Approach | Use in Musica |
|---|---|
| Sample playback | MVP |
| Offline rendering | MVP |
| Real-time playback | MVP |
| Simple synthesis | MVP test synth; richer in phase 5 |
| Effects and buses | Phase 10 |
| Plugin hosting | Phase 10, in its own process |
| Physical modelling | Not planned; possible through Faust |

### Process protocol

One JSON message on each line, over stdin and stdout; logs go to stderr. The messages are in the [protocol](../spec/protocol.md).

If the engine crashes, the CLI reports it and the user's work is unaffected. If the CLI exits, the engine sees its input close and quits.

## Backends

| Backend | Source | Loses |
|---|---|---|
| MIDI | Plan | Spelling, slurs, voices, layout |
| MusicXML | Music IR | Patterns, arrangements, audio clips, engine settings |
| SVG score | MusicXML through Verovio | The same |
| WAV/FLAC | Plan | Everything symbolic |

Each exporter reports what it dropped. MusicXML exports a **piece**, not an arrangement, because pieces with different tempos have no single score.

Repeats are written as repeat signs when they align with bar lines and are otherwise expanded.

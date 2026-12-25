# 08. Folder Structure

The folders for phases 2 to 4 exist as a skeleton. Create the others in the phase that first needs them.

## Musica repository

```text
MusicaLang/
├── README.md
├── LICENSE
├── go.mod
├── docs/
│   ├── README.md                 start here
│   ├── open-checks.md            what is left from finished phases
│   ├── design/                   these documents
│   └── spec/                     language specification (phase 1)
│
├── cmd/
│   └── musica/                     the CLI: arguments and output only
│
├── internal/
│   ├── source/                   files and positions
│   ├── diag/                     diagnostics and how they are printed
│   ├── syntax/                   lexer, parser, syntax tree
│   ├── format/                   musica fmt
│   ├── theory/                   pitch, interval, scale, chord
│   ├── timing/                   fractions, metre map, tempo map
│   ├── ir/                       Music IR and cursor
│   ├── sema/                     names, types, building the IR
│   ├── instrument/               instrument model
│   ├── perform/                  Music IR to Performance Plan
│   ├── plan/                     plan types and encoding
│   ├── engine/                   starts and talks to musica-engine
│   ├── analysis/                 deep check: how the music is built
│   ├── listening/                sound check: who can be heard, too loud, one-sided
│   ├── lint/                     rule runner, theory and arrangement rules
│   │   └── playability/          the search for a fingering: strings, hands, speed
│   ├── export/
│   │   ├── midi/
│   │   └── musicxml/
│   ├── musicxml/                 reads and writes the XML itself
│   ├── engrave/                  draws sheet music with Verovio, printed or handwritten
│   ├── importer/                 MusicXML and MIDI to Musica source
│   ├── project/                  muse.toml
│   ├── packages/                 packages of other people, muse.lock
│   ├── sounds/                   recorded instruments: list and downloads
│   ├── studio/                   what the command line and the editor both do: compile, lint, sounds
│   └── lsp/                      language server
│
├── engine/                       C++ audio engine
│   ├── CMakeLists.txt
│   ├── src/
│   │   ├── protocol/             messages
│   │   ├── schedule/             plan to audio blocks
│   │   ├── voices/               sampler, synth
│   │   ├── effects/              room, tone, limiter, loudness
│   │   ├── media/                reads and writes sound files
│   │   └── output/               device and file
│   ├── tests/
│   └── cmake/                    pinned third-party libraries
│
├── schema/
│   └── README.md                 points to docs/spec/plan.md and protocol.md, the only contract between Go and C++
│
├── library/                      official packages written in Musica
│   ├── orchestra/                strings, winds, brass, percussion
│   ├── band/                     guitars, saxophones, drums
│   ├── keys/
│   ├── voices/
│   ├── world/
│   └── synth/
│
├── examples/                     compiled in CI
├── testdata/
│   ├── syntax/                   valid and invalid source
│   ├── golden/                   expected IR, plans, MIDI, XML
│   ├── playability/              playable and impossible passages
│   └── reference/                public-domain works
│
├── editors/
│   └── vscode/
└── tools/                        release and maintenance scripts
```

## Dependency rules

```mermaid
flowchart BT
  source --> diag
  diag --> syntax
  syntax --> format
  theory --> ir
  timing --> ir
  instrument --> ir
  syntax --> sema
  ir --> sema
  ir --> lint
  ir --> perform
  ir --> export_xml["export/musicxml"]
  plan --> perform
  plan --> engine
  plan --> export_midi["export/midi"]
  sema --> cmd
  lint --> cmd
  perform --> cmd
  engine --> cmd
```

An arrow means "is used by". A CI check enforces these rules:

1. `theory` and `timing` import nothing else from Musica.
2. `ir` never imports `syntax`. Importers must be able to build IR without source text.
3. `lint` and `export/musicxml` never import `plan`; they work on music, not on audio events.
4. Only `internal/engine` starts the C++ process.
5. `engine/` knows nothing about Go. It sees only the plan and the protocol.
6. `cmd/musica` contains no musical logic, so the language server can reuse everything.

## Why this shape

| Choice | Reason |
|---|---|
| `internal/` for all Go code | No public API promises before 1.0 |
| One repository | A plan change touches Go, C++ and the schema in one commit |
| `schema/` at the top level | Belongs to neither side |
| `library/` holds Musica files | Official instruments use the same mechanism as everyone else's |
| Audio samples kept out | Repositories with samples reach gigabytes |

## A user's project

A single `.muse` file works alone, with no project. `musica init` creates:

```text
evening/
├── muse.toml              project settings
├── muse.lock              exact packages (generated, keep it)
├── packages/              packages of other people (musica package fetch gets them again)
├── evening.muse           the music
├── patterns/               optional reusable material
├── instruments/           optional custom instruments
├── assets/                audio clips
└── build/                 output (generated, do not commit)
```

Downloaded packages go to a shared user cache, not into the project.

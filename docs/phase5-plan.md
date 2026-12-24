# Phase 5: Instrument System

| | |
|---|---|
| **Status** | Started on 2026-12-24. Tasks 1, 2, 3 and 7 are done, and layers of task 4 |
| **Complexity** | High |
| **Relative effort** | 2 to 3 |
| **Depends on** | Phase 4 |
| **Unlocks** | Phases 6, 9 and 10 |

## Objective

Let users define instruments in Muse, and move the built-in ones into the same system.

## Scope

Instruments as local files and local packages. Nothing is downloaded from a registry yet.

## Features

- `instrument` with identity, notation, mechanism and sound sections.
- Layered instruments with velocity ranges; simple synth layers.
- Articulation maps with fallback; custom tunings.
- `ensemble`.
- SF2/SF3 playback; Ogg samples.
- Loading only the needed samples; streaming long ones.
- `muse instruments`: list ranges, articulations and sound sources.

## Technical tasks

| # | Task | Where | Needs |
|---|---|---|---|
| 1 | Instrument model with four sections | `internal/instrument` | |
| 2 | Instrument and ensemble syntax and checks | `syntax`, `sema` | 1 |
| 3 | Articulation mapping in the performer | `perform` | 1 |
| 4 | Layers and synth voice | `engine/src/voices` | 1 |
| 5 | FluidSynth as a dynamically linked option | `engine/src/voices` | |
| 6 | Partial loading and streaming | `engine/src/voices` | |
| 7 | Move built-ins to `library/orchestra` and `library/band` | `library/` | 2, 3 |
| 8 | Local package layout and asset manifest | `internal/pkgmgr` | 7 |
| 9 | Validation: missing samples, gaps in range, unknown articulations | `internal/instrument` | 2 |

## Architectural decisions

- Only the identity section is required.
- Instruments are data and never contain code.
- Player limits belong to the player profile, not the instrument.
- Official instruments get no special treatment in the compiler.

## Recommended libraries

FluidSynth 2.6 (LGPL-2.1, dynamic), sfizz, `stb_vorbis` or libvorbis.

## Deliverables

- Instrument reference and authoring guide.
- Official library: every phase 5 instrument and ensemble in the [instrument list](spec/instruments.md), about 50 instruments. An instrument without a good free sound still ships for notation.
- A licence record for every sound.

## Testing strategy

- Render every instrument across its full range and check for silent notes.
- Each articulation either changes the sound or gives a warning.
- Layer boundaries tested at the exact velocities.
- Damaged SFZ and SF2 files, including fuzzing the loaders.
- Compare memory use before and after partial loading.

## Acceptance and exit criteria

- [x] No instrument is hard-coded in Go or C++, apart from the test synth.
- [ ] A user builds a two-layer instrument using only [the guide](making-instruments.md).
- [x] A notation-only instrument compiles, lints and plays with the test synth.
- [x] Phase 4 examples behave as before, apart from two that sound better on purpose (06 and 07).
- [x] A string quartet plays with at least four articulations.
- [x] Every bundled sound has a verified licence.

## What is left

- A person tries the guide.
- SF2 and SF3 files (task 5), and loading only what a piece needs (task 6).
- More recordings from VSCO 2 and VCSL: piccolo, recorders, saxophones, harpsichord, mallets, drum kit and other percussion.
- Untuned percussion other than the drum kit has no names for its drums yet.
- Package layout and manifest (task 8).
- Checks of a user's sound file: missing recordings and silent notes (task 9). A mark that an instrument has no sound for gives no warning yet.

## Milestones

1. One built-in moved. 2. Layers. 3. SF2. 4. All built-ins moved.

## Risks

| Risk | Response |
|---|---|
| Sample libraries name articulations differently | A standard vocabulary plus a map per instrument |
| Uneven loudness between libraries | A level setting for each instrument, checked by measurement |
| LGPL obligations | Dynamic linking, notices, documented replacement |

## Parallel work

Engine work (4 to 6) and language work (1 to 3) are separate after task 1.

## Deferred

Registry, Decent Sampler import, effects, plugins, microtonal notation.

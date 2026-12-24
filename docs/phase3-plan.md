# Phase 3: First Sound

| | |
|---|---|
| **Complexity** | High |
| **Relative effort** | 3 |
| **Depends on** | Phase 2; experiment S2 |
| **Unlocks** | Phase 4 |

**Status (2026-12-24): built** for Windows and Linux. What is left needs a Mac, or people: see the [open boxes](#acceptance-and-exit-criteria).

## Objective

Hear a piece. Prove the whole route from text to speakers, across Go and C++.

## Scope

One piece at a time. Fixed built-in instruments. A minimal engine.

## Features

- `muse export midi`, `muse play`, `muse play --from "bar 12"`, `muse render out.wav`.
- Built-in test synth, which needs no downloads.
- SFZ playback for the 17 core instruments: piano, strings, harp, woodwinds, brass, timpani, guitar and bass guitar ([list](spec/instruments.md)). One sustained sound each; articulation samples come in phase 5.
- Track gain and pan, master level, clipping warning.

## Technical tasks

| # | Task | Where | Needs |
|---|---|---|---|
| 1 | Performer: tempo, dynamics, articulation, ties to timed events | `internal/perform` | |
| 2 | Performance Plan types and JSON form | `internal/plan`, `schema` | |
| 3 | MIDI writer | `internal/export/midi` | 1, 2 |
| 4 | Engine build with pinned dependencies | `engine/` | |
| 5 | Message protocol and version check | `engine/src/protocol`, `internal/engine` | 2 |
| 6 | Scheduler and test synth | `engine/src/schedule`, `voices` | 2, 4 |
| 7 | WAV output | `engine/src/output` | 6 |
| 8 | Device output, play, pause, seek, stop | `engine/src/output` | 6 |
| 9 | sfizz integration | `engine/src/voices` | 6 |
| 10 | Fetch sounds with size shown and SHA-256 checked | `internal/project` | 9 |
| 11 | Installable builds containing both programs | `tools/` | 5 to 9 |

Do task 3 before the engine. MIDI makes the performer testable in any existing player.

## Architectural decisions

- The engine is a separate process using stdin/stdout.
- Start with JSON for the plan. Move to FlatBuffers only if loading a large plan is measurably slow.
- Playback and file rendering share one code path.
- The sampler sits behind an interface, so sfizz can be replaced.

## Recommended libraries

miniaudio, sfizz (pinned commit), FFmpeg, nlohmann/json, Catch2 and `gomidi/midi`. All are set up and tested; see [packages](dependencies.md).

## Deliverables

- `muse` and `muse-engine` for three platforms.
- Protocol and plan format documents.
- Starter sounds: VSCO 2 CE, Salamander, and FreePats guitar and bass, with licences recorded.
- Third-party notices file.

## Testing strategy

- MIDI golden files, read back with a separate library.
- Test-synth output hash on each platform.
- Note onsets measured in rendered audio, within one sample of the plan for the test synth.
- Protocol tests: wrong version, damaged message, engine killed during playback.
- Address and thread sanitizers; a debug build that detects allocation in the audio callback.
- A person listens to each instrument before release.

## Acceptance and exit criteria

- [ ] The Bach invention plays and renders on all three platforms. Windows and Linux do; macOS is not built yet.
- [x] Two renders of the same piece are identical on one platform.
- [ ] MIDI opens correctly in MuseScore and one DAW. So far only checked with another library (mido): right notes, lengths and times in all 11 examples.
- [ ] Ten minutes of playback without a dropout on an ordinary laptop. Ten minutes with 9 recorded instruments had none, on a desktop PC that was also compiling, with a silent output. A laptop with real speakers is not tried yet.
- [x] Killing the engine gives a clear message and a clean exit.
- [ ] A new user can install and hear a piece without building anything. The packages work in an empty Windows folder and on a clean Ubuntu 24.04, but no new user has tried them.

## Results

Measured on 2026-12-24 on one Windows PC, and in Linux containers on the same PC.

| Check | Result |
|---|---|
| Built-in sounds, Windows compared with Linux | Exactly the same |
| MIDI, Windows compared with Linux | Exactly the same |
| Start of each note, built-in synth | Within one sample, at 44.1, 48 and 96 kHz |
| Recorded instruments: every note in Muse's range | All 17 sound. Medium loudness is −28 to −31 dB for all |
| Recorded instruments: delay before a note is heard | Middle 0 to 14 ms, worst 44 ms |
| Requiem passage, 9 recorded players, 28 seconds | Rendered in 1.9 seconds |
| Loading a plan | 10,000 notes in 0.03 s, 1,000,000 in 2.4 s, so JSON stays |
| Checks for memory mistakes and thread mistakes | None in 29 tests |
| Audio callback asks for memory or waits | Impossible: Clang refuses to compile it |

Known limits:

- One held sound for each instrument, as planned. Notes longer than the recording end early.
- Starting in the middle leaves out notes that began before.
- The bass guitar has recordings for one octave only.
- The Linux package needs Ubuntu 24.04 or newer, because it is built there.
- The programs are not signed, so Windows and macOS show a warning.
- FFmpeg makes the packages about 60 MB. A smaller build is planned before the first public release.
- Nobody has listened to the instruments yet.

## Milestones

1. Correct MIDI. 2. Test synth writes WAV. 3. Live playback. 4. Real instruments.

## Risks

| Risk | Response |
|---|---|
| sfizz fails on an instrument | Fallback from S2 |
| Unsigned programs trigger system warnings | Document it; plan signing before public release |
| Playback sounds mechanical | Expected. State it, and do not add automatic expression yet |
| Large downloads put users off | Test synth by default; download only the instruments used |

## Parallel work

After task 2 fixes the plan format, Go (1, 3) and C++ (4, 6 to 9) proceed separately.

## Deferred

Effects, SF2, streaming samples, clips, arrangements, live MIDI input.

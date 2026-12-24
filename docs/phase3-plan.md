# Phase 3: First Sound

| | |
|---|---|
| **Complexity** | High |
| **Relative effort** | 3 |
| **Depends on** | Phase 2; experiment S2 |
| **Unlocks** | Phase 4 |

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

miniaudio, sfizz (pinned commit), nlohmann/json, doctest and `gomidi/midi`. All are set up and tested; see [packages](dependencies.md).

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

- [ ] The Bach invention plays and renders on all three platforms.
- [ ] Two renders of the same piece are identical on one platform.
- [ ] MIDI opens correctly in MuseScore and one DAW.
- [ ] Ten minutes of playback without a dropout on an ordinary laptop.
- [ ] Killing the engine gives a clear message and a clean exit.
- [ ] A new user can install and hear a piece without building anything.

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

Effects, FLAC writing, SF2, streaming samples, clips, arrangements, live MIDI input.

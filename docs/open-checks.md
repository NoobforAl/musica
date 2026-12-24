# Open Checks

Phases 1 to 4 are built. This page keeps what is still to be checked, and what was measured. The old plans are in the git history.

## Still to check

Needs musicians or other people:

- [ ] The [musician test](phase1/README.md) of the language passes. Until then, the language can still change.
- [ ] Musicians agree with the messages for mistakes.
- [ ] At least 5 musicians write a piece of 16 measures for two players, using only the [tutorial](tutorial.md). This decides whether phase 5 starts.
- [ ] Musicians agree with the ranges behind the P101 warnings.
- [ ] Someone listens to each recorded instrument.
- [ ] A musician reads the sheet music test pages.
- [ ] A new user installs a package and hears a piece. The packages work in an empty Windows folder and on a clean Ubuntu 24.04.

Needs a Mac, or the CI files running once:

- [ ] All tests pass on macOS, and the compiler gives the same result there as on Windows and Linux.
- [ ] The Bach invention plays and renders on macOS.

Needs other programs or computers:

- [ ] MIDI opens correctly in MuseScore and one music production program. Another library (mido) reads the first 11 examples correctly.
- [ ] Ten minutes of playback on an ordinary laptop with real speakers have no gaps. On a desktop PC with a silent output there were none.

## Known limits of the sound

- Notes longer than the recording end early.
- Singers sing vowels only, and always as a choir.
- Starting in the middle leaves out notes that began before.
- The bass guitar has recordings for one octave only.
- The Linux package needs Ubuntu 24.04 or newer, because it is built there.
- The programs are not signed, so Windows and macOS show a warning.
- FFmpeg makes the packages about 60 MB. A smaller build is planned before the first public release.
- Nobody has listened to the instruments yet.

## Measurements

Made on 2026-12-24 on one Windows PC, and in Linux containers on the same PC.

| Check | Result |
|---|---|
| Built-in sounds, Windows compared with Linux | Exactly the same |
| MIDI, Windows compared with Linux | Exactly the same |
| Start of each note, built-in synth | Within one sample, at 44.1, 48 and 96 kHz |
| Recorded instruments: every note in Muse's range | All 17 sound. Medium loudness is −28 to −31 dB for all |
| Recorded instruments: delay before a note is heard | Middle 0 to 14 ms, worst 44 ms |
| Requiem passage, 9 recorded players, 28 seconds | Rendered in 1.9 seconds |
| Loading a plan | 10,000 notes in 0.03 s, 1,000,000 in 2.4 s, so JSON stays |
| Checks for memory mistakes and thread mistakes | None in 30 tests |
| Audio callback asks for memory or waits | Impossible: Clang refuses to compile it |
| `main` with different tempos, read as MIDI by mido | Largest difference 0.44 ms |
| Turning pieces by part and by measure and back | 5,393 made-up pieces and all examples: same music, no comment lost, and the same text the second time |
| Random text and random `main` blocks | 420,000 tries in the last run without a crash or a wrong result |

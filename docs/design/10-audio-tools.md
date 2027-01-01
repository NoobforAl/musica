# 10. Audio Tools and Sound Files

Which C++ libraries and sound libraries Musica can use. Licences and activity were checked on 2026-12-24 through the GitHub API and licence files, unless marked otherwise.

## Recommended stack

| Job | Choice | Licence | Phase |
|---|---|---|---|
| Speakers, device access | **miniaudio** | Public domain / MIT-0 | 3 |
| Read and write MP3, AAC, Opus, Ogg, FLAC; change sample rate | **FFmpeg**, LGPL shared build | LGPL-3.0 | 3 |
| Write WAV | **miniaudio** | Same | 3 |
| Play SFZ instruments | **sfizz** | BSD-2-Clause | 3 |
| Play SF2/SF3 | Our own reader (`internal/soundfont`) turns them into SFZ for **sfizz** | | 5 |
| Room, tone, evenness, limiter, loudness | Our own code in `engine/src/effects`, a few hundred lines. The meter is checked against FFmpeg's | | 10 |
| Time stretching | **Signalsmith Stretch** | MIT | 10 |
| Plugin hosting | **CLAP** headers | MIT | 10 |
| Live MIDI input | **libremidi** or **RtMidi** | BSD-2-Clause / MIT-style | 10 |

Phase 3 needs **three** audio libraries: miniaudio, sfizz and FFmpeg. All are set up and [tested](../dependencies.md). Add the rest when their phase needs them.

## Why no single "perfect" library

One framework could cover most of this list. Each has a cost that outweighs the convenience:

| Framework | Problem for Musica |
|---|---|
| **JUCE** 9.0.7 | AGPLv3 or paid licence |
| **Tracktion Engine** 3.2.0 | GPL or paid licence; a DAW engine that would bring its own project model |
| **LabSound** 1.2.0 | Built around interactive audio; last release 2023 |

Small permissive libraries behind our own interface can be replaced one at a time.

## Alternatives compared

### Synthesis and effects

| Library | Licence | Notes |
|---|---|---|
| **DaisySP** (now `daisyaudio/DaisySP`) | MIT | Oscillators, filters, effects. Check any optional modules separately before use |
| **cycfi/q** 1.5.4 | MIT | Modern C++ DSP, very active |
| **STK** 5.0.1 | MIT-style | Physical models of real instruments. Quiet since early 2025 |
| **chowdsp_utils** | **Differs per module**, some GPL-style | Check each module |
| **Faust** 2.95.5 | Compiler is GPL-family; check the library parts used | Generates C++; good for custom effects |
| **KFR** 7.3.0 | GPL-2.0 or commercial | Avoid |

### Convolution reverb

Not used now. If the room of Musica is not good enough for listeners:

**FFTConvolver** is MIT upstream. A copy inside another project carries a GPL header, so take it from the [original repository](https://github.com/HiFi-LoFi/FFTConvolver). It has not changed since 2023, which is acceptable for a small finished algorithm. zita-convolver and freeverb3 are GPL: avoid.

Room recordings (impulse responses) have their own licences. We did not find reliable terms for the OpenAIR collection. Check each one.

### Sample-rate conversion

| Library | Licence | Notes |
|---|---|---|
| miniaudio built-in | MIT-0 | Enough to start |
| **r8brain-free-src** | MIT | First upgrade if quality is not enough |
| **libsamplerate** | BSD-2-Clause | Mature |

### Time stretching

**Signalsmith Stretch** is MIT. **Rubber Band** is GPL-2.0 or commercial: avoid.

### File formats

| Library | Licence | Notes |
|---|---|---|
| **dr_libs** | Public domain / MIT-0 | Same author as miniaudio |
| **libsndfile** 1.2.2 | LGPL-2.1 | Many formats; only if we need unusual ones |
| **libopus** 1.5.2, **libvorbis** 1.3.7 | BSD-style | For compressed previews |

**[Fact]** GitHub labels the FLAC repository GFDL, but that covers its documentation. The README states the libraries use a BSD-style licence, while the command-line tools are GPL. Link the library; do not bundle the tools.

## Which audio formats Musica should handle

| Format | Read | Write | Phase | Use |
|---|---|---|---|---|
| WAV 16/24-bit, 32-bit float | Yes | Yes | 3 | Main export; samples |
| FLAC | Yes | Later | 3 / 10 | Samples at reduced size with no loss; archive export |
| MP3 | Yes | No | 3 | Importing user clips only |
| Ogg Vorbis | Yes | No | 5 | Common in SFZ and SF3 libraries |
| Opus | No | Maybe | 10 | Small previews |

Store and distribute samples as **FLAC**: lossless and smaller than WAV.

## Sound libraries

| Library | Format | Licence | Use in Musica |
|---|---|---|---|
| **VSCO 2 Community Edition** | SFZ, WAV | **CC0** | **Default orchestra.** About 2.3 GB repository |
| **VCSL** | WAV and others | **CC0** | Extra instruments. About 4 GB |
| **Salamander Grand Piano** V3 | SFZ | **CC BY 3.0** | **Default piano**, with attribution. 16 velocity layers, 48 kHz/24-bit |
| **MuseScore General / FluidR3** | SF2, SF3 | MIT according to its licence notes; the SF3 and newer versions need checking | General MIDI fallback |
| **GeneralUser GS** | SF2 | Free for music, including commercial | Users may install it. The author says sample origins cannot be fully verified, so **do not bundle** |
| **Sonatina Symphonic Orchestra** | SFZ | CC Sampling Plus 1.0 | Do not bundle: unusual licence |
| **Virtual Playing Orchestra** | SFZ | Mixed, including CC BY-SA | Do not bundle: share-alike parts |

### Default choice

- VSCO 2 CE for orchestral strings, woodwinds, brass, harp and timpani.
- Salamander for piano, credited in `musica sounds credits` and the documentation. When a key goes up, its strings ring on softly and the key makes a small noise, as loud as in the original SFZ file by kinwie. The noise of the pedal is 6 dB louder than there. The hum of the other strings is not recorded: the engine works it out (`engine/src/effects/strings.cpp`).
- FreePats for guitar and bass guitar (CC0). VSCO 2 and VCSL contain neither.
- Virtuosity Drums (CC0) for the drum kit, MTG SoloSax (CC BY 4.0) for saxophones, jSteelDrum (public domain), and VCSL (CC0) for recorders, keyboards, mallets and other percussion.
- The full mapping is in the [instrument list](../spec/instruments.md).
- Test synth when nothing has been downloaded.

The exact files are in `internal/sounds/catalog.json`, written by `tools/sound_catalog.py`. Musica uses its own SFZ files for all of them. The original VSCO files left the highest or lowest notes of 10 instruments silent, differed by up to 30 dB between notes, and started some clarinet notes 0.2 seconds late. Now every note in Musica's range sounds, and all instruments are equally loud.

A CC BY sample library requires credit when the *samples* are redistributed. How this applies to finished recordings depends on the licence text, so Musica should always offer users a ready-made credits list.

### Rules for adding a sound library

1. Read the original licence, not a forum summary.
2. Confirm it allows redistribution **and** commercial music.
3. Record the licence, author, source address and SHA-256.
4. Prefer CC0, then CC BY. Do not bundle non-commercial, share-alike or unclear terms.

## Tools for making and checking sounds

| Tool | Use |
|---|---|
| **Audacity** | Trimming and inspecting samples |
| **Sforzando** | A second SFZ player to compare with sfizz |
| **REAPER** | Checking exported MIDI and audio |
| **ffmpeg / ffprobe** programs | Inspecting files by hand |

These are development aids, not dependencies. **[Background]**

## Known risks

| Risk | Response |
|---|---|
| sfizz has not had a tagged release since January 2024, although it is actively developed | Pin a commit; run a listening and regression suite before updating; keep liquidsfz as the fallback |
| SFZ files rely on features sfizz lacks | List the opcodes each official instrument uses and test them |
| Large samples exhaust memory | Load only the notes a plan uses; add streaming in phase 5 |
| One sampler voice limit cuts notes | Report dropped voices; never fail silently |

## Sources

[miniaudio](https://github.com/mackron/miniaudio) · [dr_libs](https://github.com/mackron/dr_libs) · [sfizz](https://github.com/sfztools/sfizz) · [FluidSynth](https://github.com/FluidSynth/fluidsynth) · [DaisySP](https://github.com/daisyaudio/DaisySP) · [cycfi/q](https://github.com/cycfi/q) · [STK](https://github.com/thestk/stk) · [chowdsp_utils](https://github.com/Chowdhury-DSP/chowdsp_utils) · [Tracktion Engine](https://github.com/Tracktion/tracktion_engine) · [LabSound](https://github.com/LabSound/LabSound) · [KFR](https://github.com/kfrlib/kfr) · [FFTConvolver](https://github.com/HiFi-LoFi/FFTConvolver) · [r8brain](https://github.com/avaneev/r8brain-free-src) · [libsamplerate](https://github.com/libsndfile/libsamplerate) · [Signalsmith Stretch](https://github.com/Signalsmith-Audio/signalsmith-stretch) · [Rubber Band](https://github.com/breakfastquay/rubberband) · [libebur128](https://github.com/jiixyj/libebur128) · [FLAC](https://github.com/xiph/flac) · [libsndfile](https://github.com/libsndfile/libsndfile) · [libremidi](https://github.com/celtera/libremidi) · [RtMidi](https://github.com/thestk/rtmidi) · [SFZ orchestra list](https://sfzinstruments.github.io/orchestra) · [SFZ piano list](https://sfzinstruments.github.io/pianos) · [VSCO 2 CE](https://versilian-studios.com/vsco-community/) · [Salamander](https://github.com/sfzinstruments/SalamanderGrandPiano) · [MuseScore General licence](https://src.opensuse.org/rpm/musescore/src/branch/factory/MuseScore_General_License.md) · [GeneralUser GS licence](https://scancode-licensedb.aboutcode.org/generaluser-gs-2.0.LICENSE)

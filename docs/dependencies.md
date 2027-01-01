# Packages Musica Uses

Every third-party package in the project, checked on 2026-12-24. None of them needs payment, and none is GPL or AGPL. Two are LGPL, **FFmpeg and Verovio**, and have rules to follow: [FFmpeg](#ffmpeg-rules), [Verovio](#sheet-music).

Each package has a small test that uses it for its real job, so an update that breaks something is noticed.

## Go (`go.mod`)

| Package | Version | Licence | Used for | Phase |
|---|---|---|---|---|
| [gomidi/midi](https://gitlab.com/gomidi/midi) | 2.3.24 | MIT | Writing MIDI files, with sung text and copyright | 3 |
| [BurntSushi/toml](https://github.com/BurntSushi/toml) | 1.6.0 | MIT | Reading `muse.toml`; reports the line of a mistake | 4 |
| [go-muse/musicxml](https://github.com/go-muse/musicxml) | 0.2.2 | MIT | Tests only: checks exported files against the MusicXML rules | 7 |
| [goldmark](https://github.com/yuin/goldmark) | 1.8.8 | MIT | The website only: turns the documents into pages. It is not in the `musica` program | After 10 |
| [google/go-cmp](https://github.com/google/go-cmp) | 0.7.0 | BSD-3-Clause | Tests only: shows what differs | 2 |

Everything else in Go uses the standard library: the parser, the checker, JSON, reading and writing MusicXML, reading MIDI and the command line.

### Fonts of the website

They are in `site/fonts` with their licences, so that no page loads anything from another place. All are under the SIL Open Font License 1.1.

| Font | Used for |
|---|---|
| [Besley](https://github.com/indestructible-type/Besley) | Titles |
| [Atkinson Hyperlegible Next](https://github.com/googlefonts/atkinson-hyperlegible-next) and [Mono](https://github.com/googlefonts/atkinson-hyperlegible-next-mono) | Text and code |
| Leipzig, from [Verovio](https://github.com/rism-digital/verovio) | The small notes in a tempo |

## C++ audio engine (`engine/cmake/dependencies.cmake`)

| Package | Version | Licence | Used for | Phase |
|---|---|---|---|---|
| [miniaudio](https://github.com/mackron/miniaudio) | 0.11.26 | MIT-0 or public domain | Speakers, and plain WAV files | 3 |
| [FFmpeg](https://ffmpeg.org) | 9.1, [LGPL shared build](https://github.com/FFmpeg-Builds/FFmpeg-Builds) of 2026-11-30 | LGPL-3.0 | Reading and writing MP3, AAC, Opus, Ogg, FLAC; sound from video files; changing the sample rate | 3 |
| [ONNX Runtime](https://github.com/microsoft/onnxruntime) | 1.28.3, official build | MIT | Runs the models in `musica-listen` and `musica-judge`. Not 1.29 or later: those builds send usage reports to Microsoft | After 10 |
| [Basic Pitch](https://github.com/spotify/basic-pitch) | 0.4.0, model and method | Apache-2.0 | Finds the notes in a recording | After 10 |
| [Audiobox Aesthetics](https://huggingface.co/OpenVoiceOS-Model-Exports/audiobox-aesthetics-onnx) | Commit `6ed11a0`, 2026-12-24, as ONNX | CC BY 4.0 | Compares two versions of a sound. Not in the package: `musica models get judge` | After 10 |
| [sfizz](https://github.com/sfztools/sfizz) | Commit `d55c538`, 2026-12-23 | BSD-2-Clause | Playing instruments from recorded sounds (SFZ) | 3 |
| [nlohmann/json](https://github.com/nlohmann/json) | 3.12.0 | MIT | Reading the music sent by the Go program | 3 |
| [CLAP](https://github.com/free-audio/clap) | 1.2.11 | MIT | Only headers: how to talk to plugins from other people | 10 |
| [Catch2](https://github.com/catchorg/Catch2) | 3.16.1 | BSL-1.0 | Tests only | 3 |

**sfizz is pinned to a commit** because its last release is from January 2024.

**Why Catch2** and not doctest or GoogleTest: it compares numbers within a tolerance, runs one test over many notes or formats, and measures speed. Sound tests need all three. sfizz uses it too.

### Who does what

| Job | Package |
|---|---|
| Turn notes into sound | sfizz |
| Send sound to the speakers | miniaudio |
| Read or write a sound file | FFmpeg, through `engine/src/media` |

Only `engine/src/media` may use FFmpeg directly.

### Are the sound packages good enough?

Measured on one Windows PC. The tests repeat these checks, except the last three rows.

| Check | Result |
|---|---|
| sfizz: pitch, from E2 to E6 | Within 0.5 cents. People notice about 5 **[Background]** |
| sfizz: a recording moved up a fifth or down a fourth | Same accuracy; unwanted sound at least 60 dB quieter |
| sfizz: same music twice | Exactly the same sound |
| FFmpeg: MP3, M4A, Opus, Ogg, FLAC and WAV, written and read back | Right pitch, length, channels and tags |
| sfizz: 64 notes at once | About 10 times faster than needed |
| miniaudio: real output | Opened the PC's headphones |
| All together: the [guitar exercise](../examples/10-guitar-fingers.muse) on a recorded guitar, saved as MP3 | All 96 notes found at the right pitch |

Numbers cannot say whether an instrument sounds *beautiful*. That depends on the recordings, and people must listen. Tested on Windows and Linux; macOS is not tested yet.

### Sheet music

| Package | Version | Licence | Used for |
|---|---|---|---|
| [Verovio](https://www.verovio.org) | 6.5.0, built from source | LGPL-3.0 | Draws MusicXML as pictures |
| [Petaluma](https://github.com/steinbergmedia/petaluma) | 1.065 | SIL Open Font License 1.1 | The handwritten look: notes, and Petaluma Script for words |

The clef in the icon of the extension is a shape from Leipzig, the music font of Verovio (SIL Open Font License 1.1).

Verovio stays **a program of its own**, `verovio`, which Musica starts, so people can replace it. The packages include its licence and say where its source is. The fonts are included unchanged, with their licence. Without Verovio (`-DMUSICA_VEROVIO=OFF`), everything works but `musica score` and the sheet music in the editor.

### FFmpeg rules

FFmpeg's licence depends on how it was built. For Musica:

1. **Only an LGPL build**, never one made with `--enable-gpl`. A test fails if the licence is wrong. Many ready-made copies, including the common Windows download and probably Homebrew's, are GPL.
2. **Keep it as separate files** (`.dll`, `.so`), so that people can replace it.
3. **When releasing Musica:** include its licence, say that Musica uses it, and offer the source code of that exact build.
4. AAC (`.m4a`) may need a patent licence in some countries for a commercial product **[Background]**. Ask a specialist, or leave AAC out.

FFmpeg opens files from strangers, so Musica accepts only plain sound files. Playlists are refused, because they can open other files or internet addresses; a test checks this.

This build also contains video features that Musica does not need, which makes it large. Before the first release, make a smaller sound-only build. The download used here is kept by its publisher for about two years, so that must happen before late 2028.

### Brought in by sfizz

Abseil, SIMDe, pugixml, WavPack, dr_libs and libaiff are downloaded; the others are part of sfizz's own code. Their notices must also be included when Musica is released.

| Licence | Packages |
|---|---|
| Apache-2.0 | Abseil |
| MIT | SIMDe, pugixml, atomic_queue, mda effects, tunings, libaiff |
| MIT-0 or public domain | dr_libs |
| BSD | WavPack, cpuid, KISS FFT, spline, st_audiofile |
| Boost 1.0 | fmidi, jsl |
| zlib | ThreadPool |
| WTFPL | hiir |
| See note | cephes |

**cephes** (mathematics) has no formal licence. The package includes an email from its author allowing use in BSD-licensed software. sfizz uses it, so a specialist should look at this before a commercial release.

## Editor in the browser (`editors/web/package.json`)

Its page loads them from the website itself. Their licences are in `editor/THIRD-PARTY.txt` there.

| Package | Version | Licence | Used for |
|---|---|---|---|
| [CodeMirror](https://codemirror.net) | 6 | MIT | Writing text, with colours, suggestions and mistakes |
| [Verovio](https://www.npmjs.com/package/verovio) | 6.5.0 | LGPL-3.0 | Draws the sheet music |

Verovio stays an unchanged file of its own, `verovio.mjs`, so that people can replace it. The tools are the same as for the extension: esbuild, TypeScript and Biome.

## VS Code extension (`editors/vscode/package.json`)

Only `vscode-languageclient`, with the packages it brings, is part of the released extension. The build writes all their licences to `dist/THIRD-PARTY.txt`. The others are tools.

| Package | Version | Licence | Used for | Phase |
|---|---|---|---|---|
| [vscode-languageclient](https://github.com/microsoft/vscode-languageserver-node) | 12.0.0 | MIT | Talking to `musica lsp` | 8 |
| [typescript](https://github.com/microsoft/TypeScript) | 7.1.2 | Apache-2.0 | Checking the code | 8 |
| [@biomejs/biome](https://github.com/biomejs/biome) | 2.6.11 | MIT or Apache-2.0 | Linting and formatting the code | 8 |
| [esbuild](https://github.com/evanw/esbuild) | 0.28.2 | MIT | Joining the code into one file | 8 |
| [@vscode/test-electron](https://github.com/microsoft/vscode-test) | 4.0.0 | MIT | Tests in a real VS Code | 8 |
| [@vscode/vsce](https://github.com/microsoft/vscode-vsce) | 4.1.1 | MIT | Making the `.vsix` file | 8 |
| [vscode-textmate](https://github.com/microsoft/vscode-textmate) | 9.4.1 | MIT | Colour tests | 8 |
| [vscode-oniguruma](https://github.com/microsoft/vscode-oniguruma) | 2.0.1 | MIT | Colour tests | 8 |

## Essentia

[Essentia](https://essentia.upf.edu) (AGPL-3.0) is not part of Musica and must never be linked, shipped or downloaded by it. If a person installed it, `musica import` starts it as a separate program for a second opinion on tempo and key. `MUSICA_ESSENTIA` names the program, or it is `essentia_streaming_extractor_music` on the PATH.

## Not added yet

| Package | Why it waits | Phase |
|---|---|---|
| FlatBuffers | JSON comes first. Added only if measurements show JSON is too slow | 3 or later |
| Effects, plugins, live MIDI | See [audio tools](design/10-audio-tools.md) | 10 |

## Check them yourself

You need Go 1.27, CMake 3.28, Ninja and a C++20 compiler.

```sh
# Go
go test ./internal/deps/

# C++ (the first build takes about 4 minutes and uses about 0.6 GB of disk space)
cmake -S engine -B engine/build/release -G Ninja -DCMAKE_BUILD_TYPE=Release -DCMAKE_C_COMPILER=clang -DCMAKE_CXX_COMPILER=clang++
ninja -C engine/build/release

engine/build/release/musica-tests              # all tests
engine/build/release/musica-tests "[speakers]" # opens your speakers, plays silence
engine/build/release/musica-tests "[speed]"    # measures speed

# Convert a sound file
engine/build/release/musica-engine convert song.wav song.mp3
```

On macOS, also give `-DMUSICA_FFMPEG_ROOT=` with the folder of your own LGPL build.

Every C++ download, including the ones for sfizz, is fixed to an exact commit and checked against a SHA-256 sum. If a file changes, the build stops.

## Adding a package

1. Is it really needed now, or can the standard library do it?
2. Read its licence file, not only the label on GitHub.
3. Pin an exact version and add a test here for the job it does.
4. For C++, use an exact commit and a SHA-256 sum. Check whether the package downloads others, and pin those too.
5. Add it to this page.

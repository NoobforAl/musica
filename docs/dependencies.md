# Packages Muse Uses

Every third-party package in the project, checked on 2026-12-24. None of them needs payment, and none is GPL, LGPL or AGPL.

Each package has a small test that uses it for its real job, so an update that breaks something is noticed.

## Go (`go.mod`)

| Package | Version | Licence | Used for | Phase |
|---|---|---|---|---|
| [gomidi/midi](https://gitlab.com/gomidi/midi) | 2.3.24 | MIT | Writing MIDI files, with sung text and copyright | 3 |
| [BurntSushi/toml](https://github.com/BurntSushi/toml) | 1.6.0 | MIT | Reading `muse.toml`; reports the line of a mistake | 4 |
| [google/go-cmp](https://github.com/google/go-cmp) | 0.7.0 | BSD-3-Clause | Tests only: shows what differs | 2 |

Everything else in Go uses the standard library: the parser, the checker, JSON and the command line.

## C++ audio engine (`engine/cmake/dependencies.cmake`)

| Package | Version | Licence | Used for | Phase |
|---|---|---|---|---|
| [miniaudio](https://github.com/mackron/miniaudio) | 0.11.26 | MIT-0 or public domain | Speakers; reading and writing audio files | 3 |
| [sfizz](https://github.com/sfztools/sfizz) | Commit `d55c538`, 2026-12-23 | BSD-2-Clause | Playing instruments from recorded sounds (SFZ) | 3 |
| [nlohmann/json](https://github.com/nlohmann/json) | 3.12.0 | MIT | Reading the music sent by the Go program | 3 |
| [doctest](https://github.com/doctest/doctest) | 2.5.3 | MIT | Tests only | 3 |

**sfizz is pinned to a commit** because its last release is from January 2024.

### Brought in by sfizz

Abseil, SIMDe, pugixml, WavPack, dr_libs and libaiff are downloaded; the others are part of sfizz's own code. Their notices must also be included when Muse is released.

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

## Not added yet

| Package | Why it waits | Phase |
|---|---|---|
| FlatBuffers | JSON comes first. Added only if measurements show JSON is too slow | 3 or later |
| go-muse/musicxml | Must pass the W3C test files first | 7 |
| Verovio | Runs as a separate program (LGPL) | 7 |
| FluidSynth | LGPL, so it must stay a replaceable library | 5 |
| Effects, plugins, live MIDI | See [audio tools](design/10-audio-tools.md) | 10 |

## Check them yourself

You need Go 1.27, CMake 3.28, Ninja and a C++20 compiler.

```sh
# Go
go test ./internal/deps/

# C++ (the first run takes a few minutes and uses about 200 MB of disk space)
cmake -S engine -B engine/build/deps -G Ninja -DCMAKE_BUILD_TYPE=Release -DCMAKE_C_COMPILER=clang -DCMAKE_CXX_COMPILER=clang++
ninja -C engine/build/deps
engine/build/deps/muse-deps-test
```

Every C++ download, including the ones for sfizz, is fixed to an exact commit and checked against a SHA-256 sum. If a file changes, the build stops.

## Adding a package

1. Is it really needed now, or can the standard library do it?
2. Read its licence file, not only the label on GitHub.
3. Pin an exact version and add a test here for the job it does.
4. For C++, use an exact commit and a SHA-256 sum. Check whether the package downloads others, and pin those too.
5. Add it to this page.

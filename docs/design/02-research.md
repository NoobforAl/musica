# 02. Research

Repository data (licence, last activity, release) was read from the GitHub API on 2026-12-24. Lessons marked **[Background]** come from general knowledge of the tool and were not re-verified.

## 1. Existing music languages and tools

| Project | What it is | Adopt | Avoid |
|---|---|---|---|
| **Alda** | Text language for musicians. **[Fact]** Go client plus a separate Kotlin player process; EPL-2.0 | The closest precedent for our architecture: Go front end, separate player | Embedding a host language. **[Fact]** Alda 1 allowed inline Clojure, which tied it to that runtime. Alda 2 was a rewrite that dropped it |
| **LilyPond** | Text to engraved scores | Bar checks, notes with sticky durations, keeping content separate from layout | Scheme as the extension language; backslash-heavy syntax **[Background]** |
| **TidalCycles / Strudel** | Live-coded patterns. **[Fact]** A pattern is a function from a time span to events, with fractional time | Exact fractions; querying a time range instead of expanding everything | Cycle-based time as the main model: scores need bars and changing metres |
| **SuperCollider** | **[Fact]** `sclang` language controls a separate `scsynth` server; GPL-3.0 | Process split between language and audio | Exposing synthesis detail to composers |
| **Csound** | Orchestra/score separation; LGPL-2.1, 7.0.0 released October 2026 **[Fact]** | Keeping instruments independent from scores | Numeric parameter fields **[Background]** |
| **Sonic Pi** | Teaching-oriented live coding | Friendly errors, examples as documentation | Imperative `sleep` timing, which hides musical structure **[Background]** |
| **ChucK** | Strongly timed language; GPL-2.0 | Time as a first-class type | Concurrency as a user concept **[Background]** |
| **Faust** | Functional DSP language that compiles to many targets | If users ever need custom DSP, reuse Faust | Writing our own DSP compiler |
| **ABC notation** | Compact folk-tune text format | Brevity for simple tunes; possible import | Context-dependent shorthand at orchestral scale **[Background]** |
| **OpenMusic / Common Music** | Algorithmic composition in Lisp | Musical transformations as pure operations | Requiring programming skill **[Background]** |
| **music21** | Python analysis toolkit; BSD-3-Clause, v10.5.3 | An independent oracle for our theory and MusicXML tests | A runtime dependency on Python |
| **MuseScore Studio** | Notation editor, 4.7.8 **[Fact]** | Import target for checking our MusicXML | Embedding it |
| **Ardour** | DAW. **[Fact]** Separates audio time (superclock) from musical time (beats at 1920 ticks per quarter) | Two explicit time domains joined by a tempo map | A fixed tick grid: 1920 is not divisible by 7, so septuplets are inexact |
| **REAPER, Rosegarden** | DAW, and sequencer with notation | Track items that need no notation | Building a DAW **[Background]** |

**[Fact]** TidalCycles moved development to Codeberg and its GitHub repository is archived. Use <https://codeberg.org/uzu/tidal>.

### What this means for Musica

1. **Separating the language from the audio process is proven.** SuperCollider and Alda both do it.
2. **Never embed a general-purpose language in scores.** Alda paid for that with a rewrite.
3. **Use exact fractions, not ticks**, as Tidal and Strudel do. Convert to ticks only at the MIDI boundary.
4. **No surveyed tool combines a text score with physical playability checks.** This is an absence in what we reviewed, not proof that none exists.

### Usability evidence

Research on this is thin. We found the Cognitive Dimensions framework adapted to music notation, a text system (LOLC) designed for musicians without programming experience, and a claim that text notations are more error-prone than staff notation. We found **no** measured study of musicians making errors in LilyPond-style input. Assumption A1 therefore has to be tested by us.

## 2. Audio libraries

This section covers the main engine choices. [Audio tools](10-audio-tools.md) adds effects, codecs, resamplers and sound libraries.

| Library | Licence | Activity | Verdict |
|---|---|---|---|
| **miniaudio** | Public domain or MIT-0 | 0.11.26, October 2026 | **Use.** Device I/O, decoding WAV/FLAC/MP3, node graph. Encodes WAV only |
| **sfizz** | BSD-2-Clause | Commits in December 2026, but last tagged release 1.2.3 is from January 2024 | **Use**, pinned to a tested commit. SFZ playback |
| **liquidsfz** | MPL-2.0 | 0.4.2, October 2026 | Fallback for sfizz |
| **FluidSynth** | LGPL-2.1 | 2.6.4, December 2026 | Not used: Musica reads SF2/SF3 itself |
| **TinySoundFont** | MIT | November 2026 | Fallback for SF2. Upstream refuses AI-written contributions |
| **PortAudio** | MIT-style | Active; last release 2021 | Not needed; overlaps miniaudio |
| **RtAudio** | MIT-style | Active; last release 2023 | Not needed; overlaps miniaudio |
| **JUCE** | AGPLv3 or commercial | 9.0.7, December 2026 | **Avoid.** Its strengths are GUI and plugins, which Musica does not need early |

### Plugin formats

| Format | Licence | Verdict |
|---|---|---|
| **CLAP** | MIT | First plugin format to host, in phase 10 |
| **VST3** | **MIT since 3.8 (October 2025)** | Second. The old GPLv3/proprietary objection no longer applies |
| **LV2** | ISC | Only if Linux users ask |
| **ASIO SDK** | GPLv3 or proprietary | Do not bundle. Use WASAPI through miniaudio |

**[Fact]** Much online advice still says VST3 requires GPLv3 or a signed agreement. That is out of date. Hosting is still deferred, now because of complexity and safety and not licensing.

### JUCE cost, if it were ever adopted

JUCE staff posts for version 8 list Starter up to $20,000 yearly revenue, Indie up to $300,000, and Pro with no limit. A later post says version 9 keeps the same tiers and prices. The version 9 licence text itself was not checked. Read it before relying on this.

## 3. Instrument and sample formats

| Format | Plan |
|---|---|
| **SFZ** | Native, first. Text-based, supports velocity layers and articulation switching |
| **SF2 / SF3** | Load in phase 5 |
| **General MIDI** | Program numbers as fallback metadata only |
| **Decent Sampler** | Possible import later |

**Free sample libraries**

| Library | Licence | Repository size |
|---|---|---|
| VSCO 2 Community Edition | CC0-1.0 | about 2.3 GB |
| VCSL | CC0-1.0 | about 4.0 GB |
| Salamander Grand Piano | CC BY 3.0 (attribution required) | about 0.7 GB |

The VSCO 2 authors reportedly ask that the samples not be resold. CC0 does not enforce that request, but Musica should respect it.

These sizes are the reason audio assets are never bundled with instrument metadata.

## 4. Notation and interchange

MusicXML is covered in depth in [its own document](11-musicxml.md).

| Format | Status | Import | Export |
|---|---|---|---|
| **MusicXML** | 4.0 is final (June 2021). 4.1 is in active development | Phase 7 | Phase 7, target 4.0 |
| **MIDI (SMF)** | Stable and universal | Phase 7 | Phase 3 |
| **MIDI 2.0 Clip File** | Published. The multi-track container was still described as in progress in 2026 | No | Watch |
| **MEI** | 5.1, January 2025 | No | Only if scholars ask |
| **MNX** | Draft 1.0, very active | No | Watch: likely long-term successor |
| **LilyPond** | Text input | No | Phase 7, optional |
| **ABC** | Informal standard | Maybe | No |

**No existing format can be the internal format.** MusicXML has no parameterised patterns or arrangements. MIDI cannot tell C♯ from D♭ and has no slurs, voices or layout **[Background]**.

**Engraving.** Verovio (LGPL-3.0, 6.5.0 December 2026) reads MusicXML and MEI and writes SVG. Use it as an external program. MuseScore and LilyPond stay optional tools that the user installs. VexFlow and alphaTab suit a future browser preview.

## 5. Playability research

| Source | Contribution |
|---|---|
| Sayegh (1989) | Guitar fingering as a shortest path through a layered graph |
| Radicioni | Extends Sayegh with pattern segmentation and biomechanical comfort |
| Hori and Sagayama | Minimises the *hardest* transition instead of the total. A better match for "can this be played?" |
| Parncutt et al. (1997) | Piano fingering from twelve ergonomic rules, including maximum finger spans |
| ISMIR 2007, paper 355 | Dynamic programming for polyphonic piano, adjustable to hand size |
| arXiv 1904.10237 | Statistical piano fingering with a dataset; shows players differ |
| arXiv 2203.13010 | Estimates piano difficulty from fingering |

**Conclusion.** Guitar and piano have a solid algorithmic basis. We did not find equivalent work for flute breath or drum limbs, though our search did not target them. Those checks start as simple rules labelled `likely` or `hint`.

## 6. Go and C++ interoperability

| Option | Crash isolation | Simple Go builds | Overhead | Verdict |
|---|---|---|---|---|
| CGO | No | No: needs a C toolchain per target | Low | Reject |
| Shared library with C ABI | No | Partly | Low | Keep as a future embedding option |
| **Separate process over stdin/stdout** | **Yes** | **Yes** | Small, and not on the audio path | **Choose** |
| Sockets or RPC | Yes | Yes | Small | Reject: ports and firewall prompts |

Messages between processes are not time-critical, because the engine receives the plan ahead of time and runs its own clock.

**Encoding.** FlatBuffers (Apache-2.0) suits the plan: large read-only arrays with schema evolution. Protocol Buffers also works but parses into objects. JSON is kept for debugging and golden tests.

## 7. LLVM

**[Decision] Not used.** Musica compiles to data, not machine code. LLVM would help only with user-written DSP or very heavy real-time generation, and Faust already covers the first.

## 8. Tooling and packages

| Need | Candidate | Note |
|---|---|---|
| Parser | Hand-written recursive descent | Best control over errors and recovery |
| Highlighting | TextMate grammar first, tree-sitter (MIT) later | |
| Language server | `tliron/glsp` (Apache-2.0) | Last push June 2025. Compare with a small in-house JSON-RPC layer |
| MIDI files | `gomidi/midi` (MIT) | Or a small writer of our own |
| Package storage | OCI registries through `oras-go` (Apache-2.0) | Built for non-container artefacts, content-addressed |
| Signing | `sigstore-go` (Apache-2.0) | Not used: [why](05-instruments-packages.md#packages) |

## Sources

**Licensing**: [VST 3 licence](https://steinbergmedia.github.io/vst3_dev_portal/pages/VST+3+Licensing/VST3+License) · [VST3 SDK LICENSE](https://github.com/steinbergmedia/vst3sdk/blob/master/LICENSE.txt) · [Sound on Sound on VST3](https://www.soundonsound.com/news/steinberg-adopt-mit-license-vst3) · [heise on ASIO and VST](https://heise.de/-10963451) · [JUCE LICENSE](https://github.com/juce-framework/JUCE/blob/master/LICENSE.md) · [JUCE 8 terms](https://forum.juce.com/t/important-changes-to-the-juce-end-user-licence-agreement-for-juce-8/61265) · [JUCE 9: no pricing or EULA changes](https://forum.juce.com/t/juce-9-no-pricing-or-eula-changes/69000) · [FluidSynth licensing FAQ](https://github.com/FluidSynth/fluidsynth/wiki/LicensingFAQ)

**Audio**: [miniaudio](https://github.com/mackron/miniaudio) · [sfizz](https://github.com/sfztools/sfizz) · [liquidsfz](https://github.com/swesterfeld/liquidsfz) · [FluidSynth](https://github.com/FluidSynth/fluidsynth) · [TinySoundFont](https://github.com/schellingb/TinySoundFont) · [CLAP](https://github.com/free-audio/clap) · [SFZ format](https://sfzformat.com/) · [VSCO 2 CE](https://github.com/sgossner/VSCO-2-CE) · [VCSL](https://github.com/sgossner/VCSL) · [Salamander](https://github.com/sfzinstruments/SalamanderGrandPiano)

**Languages**: [Alda](https://github.com/alda-lang/alda) · [Alda 2 migration guide](https://github.com/alda-lang/alda/blob/master/doc/alda-2-migration-guide.md) · [Strudel patterns](https://strudel.cc/technical-manual/patterns/) · [Tidal](https://codeberg.org/uzu/tidal) · [SuperCollider](https://github.com/supercollider/supercollider) · [LilyPond pitches](https://lilypond.org/doc/v2.24/Documentation/notation/writing-pitches) · [Csound](https://github.com/csound/csound) · [Faust](https://github.com/grame-cncm/faust) · [music21](https://github.com/cuthbertLab/music21)

**Time**: [Representing Time in Ardour](https://ardour.org/representing-time.html)

**Notation**: [MusicXML 4.0](https://www.w3.org/2021/06/musicxml40) · [MusicXML 4.1 progress, August 2026](https://www.w3.org/community/music-notation/2026/08/11/musicxml-progress-update-august-11-2026/) · [MNX draft](https://w3c-cg.github.io/mnx/docs/) · [MIDI Clip File](https://midi.org/midi-clip-file-specification-smf-midi-2-0-2) · [SMF2 container](https://midi.org/smf2-container-format-for-data-exchange) · [MEI](https://github.com/music-encoding/music-encoding) · [Verovio](https://github.com/rism-digital/verovio)

**Playability**: [Parncutt 1997](https://static.uni-graz.at/fileadmin/_Persoenliche_Webseite/parncutt_richard/Pdfs/PaSlClRaDe97_FingeringModel.pdf) · [ISMIR 2007](https://archives.ismir.net/ismir2007/paper/000355.pdf) · [1904.10237](https://arxiv.org/abs/1904.10237) · [2203.13010](https://arxiv.org/abs/2203.13010) · [Path Difference Learning, 2004](https://www.mistic.ece.uvic.ca/publications/2004_icmc_pdl.pdf) · [ISMIR 2016, on Hori and Sagayama's approach](https://archives.ismir.net/ismir2016/paper/000285.pdf)

**Usability**: [LOLC](https://distributedmusic.gatech.edu/jason/publications/pdf_files_of_publications/sleo_lolc_proceeding.pdf) · [Code Scores in Live Coding Practice](https://www.academia.edu/12919936/Code_Scores_in_Live_Coding_Practice)

**Packages and interop**: [cgo](https://pkg.go.dev/cmd/cgo) · [OCI 1.1](https://opencontainers.org/posts/blog/2024-03-13-image-and-distribution-1-1/) · [Cosign, other artefact types](https://docs.sigstore.dev/cosign/signing/other_types/) · [FlatBuffers](https://github.com/google/flatbuffers)

**Name**: [Muse Group](https://en.wikipedia.org/wiki/Muse_Group) · [MUSESCORE trademark](https://trademarks.justia.com/876/52/musescore-87652143.html) · [MUSE GROUP application](https://trademarks.justia.com/907/06/muse-90706386.html) · [Hack Club Muse](https://github.com/hackclub/muse) · [khonsulabs/muse](https://github.com/khonsulabs/muse)

Several of these were read through search summaries, not in full. Re-read the primary text before any legal or contractual decision.

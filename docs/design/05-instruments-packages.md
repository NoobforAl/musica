# 05. Instruments and Packages

## Instrument structure

An instrument has four independent sections. Only the first is required.

| Section | Contains | Used by |
|---|---|---|
| **Identity** | Name, family, sounding range | Everything |
| **Notation** | Clef, staves, written transposition, percussion map | MusicXML, score |
| **Mechanism** | Strings, frets, hand span, breath, limbs | Playability |
| **Sound** | SFZ/SF2/synth sources, layers, articulation map | Performer, engine |

This separation gives useful behaviour when something is missing:

- No sound: notation and analysis work. Playback uses the test synth, with an info message.
- No mechanism: only range is checked.
- No notation: a treble or bass clef is chosen from the range.

One definition can have several sounds. A project can swap the sample library without changing the music.

## Mechanism families

Playability algorithms live in the Muse core. Packages supply only numbers.

| Family | Parameters | Instruments |
|---|---|---|
| `fretted` | String tunings, frets, scale length, capo | Guitar, bass, ukulele |
| `keyboard` | Hands, key range, pedals | Piano, organ, harpsichord |
| `bowed` | String tunings, body size | Violin, viola, cello, bass |
| `wind` | Breath model, tonguing speed, register breaks | Flute, oboe, brass |
| `limbs` | Pieces of the kit, reach groups, hands and feet | Drum kit, percussion |
| `singer` | Range, comfortable range, breath | Singers |

**Why not let packages define algorithms?** Then linting would run other people's code, and results would vary in quality. A new family needs a change to Muse, which is acceptable because families are few.

Human limits (hand span, stretch, speed) belong to the **player profile**, not the instrument. A guitar has 22 frets whoever holds it.

## Articulations

Muse defines a standard vocabulary: `staccato`, `tenuto`, `accent`, `legato`, `pizzicato`, `bowed`, `tremolo`, `muted` and others. Each instrument maps the names it supports to a sample switch or a gate change.

An unsupported articulation falls back to the plain sound with a warning. It still appears in the score.

## Package types

| Type | Contents |
|---|---|
| `instruments` | Instrument definitions, ensembles |
| `sounds` | Sample references and SFZ files |
| `patterns` | Reusable musical material |
| `template` | Starter projects |

**Packages contain data only.** No install scripts, native code or plugins. This removes the largest supply-chain risk outright.

## Naming, versions and resolution

- Names are `owner/name`. `muse/` is reserved for official packages.
- Semantic versioning. For sound packages, a change that alters the sound of existing music is a **major** version.
- **[Decision]** Minimal version selection: choose the lowest version that satisfies every requirement. It is simple, needs no solver and does not change results when something new is published. The cost is that upgrades are explicit.
- `muse.lock` records the exact version and SHA-256 of each package and asset.

## Large assets

VSCO 2 CE is about 2.3 GB and VCSL about 4 GB, so metadata and audio are separate.

```mermaid
flowchart LR
  M["Package metadata<br/>small, always fetched"] --> A["Asset manifest<br/>hash, size, licence"]
  A --> B1["Blob: violin"]
  A --> B2["Blob: cello"]
  A --> B3["Blob: timpani"]
```

- `check`, `lint` and `score` never download audio.
- `play` and `render` fetch only the instruments in use, after showing the size.
- Blobs are stored by hash in one shared user cache, so projects share them.
- `muse package fetch` prepares a project for offline work.

## Registry

| Stage | Design |
|---|---|
| Phase 5 | Local folders only |
| Phase 9a | A public Git index of metadata; blobs in any OCI registry or on HTTPS |
| Phase 9b | Hosted search, publishing accounts and signatures, if usage justifies it |

Starting with a static index avoids running a service before there are users.

## Package manifest

```toml
[package]
name = "example/chamber-strings"
version = "1.0.0"
type = "sounds"
license = "MIT"               # definitions
description = "Small string section"

[[asset]]
file = "violin.tar.zst"
sha256 = "…"
size = 214000000
license = "CC0-1.0"           # audio, may differ from the definitions
source = "https://…"
```

Licences are required for definitions **and** for each asset. Publishing without one is rejected. `muse package licenses` lists every licence used by a project so that composers can check before releasing music.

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

Playability algorithms live in the Musica core. Packages supply only numbers.

| Family | Parameters | Instruments |
|---|---|---|
| `fretted` | String tunings, frets, scale length, capo | Guitar, bass, ukulele |
| `keyboard` | Hands, key range, pedals | Piano, organ, harpsichord |
| `bowed` | String tunings, body size | Violin, viola, cello, bass |
| `wind` | Breath model, tonguing speed, register breaks | Flute, oboe, brass |
| `limbs` | Pieces of the kit, reach groups, hands and feet | Drum kit, percussion |
| `singer` | Range, comfortable range, breath | Singers |

**Why not let packages define algorithms?** Then linting would run other people's code, and results would vary in quality. A new family needs a change to Musica, which is acceptable because families are few.

Human limits (hand span, stretch, speed) belong to the **player profile**, not the instrument. A guitar has 22 frets whoever holds it.

## Articulations

Musica defines a standard vocabulary: `staccato`, `tenuto`, `accent`, `legato`, `pizzicato`, `bowed`, `tremolo`, `muted` and others. Each instrument maps the names it supports to a sample switch or a gate change.

An unsupported articulation falls back to the plain sound with a warning. It still appears in the score.

## Packages

**Built** on 2026-12-24, in `internal/packages`. The [guide](../packages.md) tells how to use and make one. The design became much smaller than the first plan:

| Question | First plan | Built | Why |
|---|---|---|---|
| Where are packages? | A shared cache | `packages/owner/name` beside the piece | `use` and the sound files keep their rule that nothing outside the folder is read. No internet is needed, and a copied folder is complete |
| What is a package? | Small metadata, and sounds as separate downloads | One zip file or folder | Anyone can make and host one. The big sounds of Musica itself are already fetched one by one |
| Which version? | Minimal version selection | The one that you add | Packages cannot use other packages, so there is nothing to solve |
| What proves the contents? | Signatures | A SHA-256 sum in `muse.lock` | It proves that nothing changed since the first time. Who made it is the word of the address |

Rules for safety, because packages come from strangers:

- Only music, sounds and texts are copied. Programs are left out, and nothing in a package is ever run.
- A name that leads out of the folder, a link, a device name of Windows, or two names that differ only in capital letters makes the whole package invalid.
- Sizes and the number of files are limited before and while unpacking.
- Only `https://` addresses, also after a redirect, and none with a password.
- `muse.lock` can also come from a stranger, so it is checked in the same way. It never names a folder of a computer.
- Everything is unpacked beside its place, checked, and then moved. A stop in the middle leaves the old package.
- Musica never deletes or replaces files that a person changed.

The sum counts the names and contents of the files, not the zip file. So a folder and its zip have the same sum.

**Not built:** a public list of packages, so that `musica package add anna/oud` works without an address. It needs a public home and the final name of the project. Then it can be one file with names, versions, addresses and sums.

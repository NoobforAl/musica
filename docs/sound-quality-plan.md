# Sound Quality Plan

| | |
|---|---|
| **Status** | Proposed on 2026-12-24. Nothing here is started or decided |
| **Next step** | Task 1: listen to the 17 instruments |
| **Touches** | [Phase 5](phase5-plan.md) (playing styles, sources) and [phase 10](phase10-plan.md) (reverb) |

## Objective

Make the recorded instruments sound better, mostly by using more of the recordings Muse already has.

## What limits the sound now

| Limit | Detail |
|---|---|
| Nobody has listened yet | We do not know which instruments are actually bad |
| One held sound for each instrument | Short, plucked and tremolo notes do not use their own recordings |
| Long notes end early | A note cannot last longer than its recording |
| Piano uses 5 of 16 loudness layers | It also has no pedal or key noises |
| Bass guitar has one octave of recordings | The other notes are stretched from it |
| Viola and cello are sections | A string quartet needs solo players |
| No reverb | Planned for phase 10 |

## Recordings we have but do not use

Counted on 2026-12-24 in the VSCO 2 CE commit that `internal/sounds/catalog.json` uses. The licence is CC0.

| Instrument | Unused styles (number of recordings) |
|---|---|
| Solo violin | Pizzicato (44), spiccato (60), tremolo (27) |
| Viola section | Pizzicato (46), spiccato (48), tremolo (24) |
| Cello section | Pizzicato (52), spiccato (52), tremolo (25) |
| Solo contrabass | Pizzicato (40), spiccato (42), tremolo (16) |
| Flute, oboe, clarinet, bassoon | Staccato (48, 51, 64, 46) |
| Horn, trumpet, trombone, tuba | Staccato (54, 66, 56, 64) |
| Horn, trumpet | Muted: horn (17), trumpet straight (16) and harmon (16) |
| Timpani | Rolls (10) |

## Tasks

| # | Task | Where | Needs |
|---|---|---|---|
| 1 | Render a test piece for each of the 17 instruments: low, middle and high notes, soft and loud, one long note. Listen, and write down what is bad | `examples` or `testdata` | |
| 2 | Let long notes last, by looping the held recordings | `tools/sound_catalog.py` | 1 |
| 3 | Pizzicato, short notes and tremolo from VSCO 2 | `perform`, `tools/sound_catalog.py` | Phase 5, task 3 |
| 4 | A bass guitar with a full range. First candidate: Karoryfer | `tools/sound_catalog.py` | 1 |
| 5 | Optional large piano with all 16 layers. Compare it with Accurate Salamander | Sound package | 1 |
| 6 | Find a solo viola and a solo cello, CC0 or CC BY | Research | 1 |
| 7 | Decide whether a simple reverb should come before phase 10 | `engine` | 1 |
| 8 | Let users load their own SFZ libraries | Phase 5 instruments | Phase 5 |

Task 1 may change the order of the others.

## Sound libraries that were suggested

| Library | Decision |
|---|---|
| VSCO 2 CE, Salamander | Already used |
| VCSL (CC0) | For new instruments in phase 5 |
| Accurate Salamander | Compare by listening. Check its licence first; reported as CC BY |
| MuseScore General, FluidR3 | Only a fallback for missing instruments; some versions still need a licence check |
| GeneralUser GS, Sonatina | Do not bundle. See [audio tools](design/10-audio-tools.md) |
| JUCE effects | Not used: AGPL or paid |

## Done when

- [ ] Someone has listened to all 17 instruments, and the problems are written down.
- [ ] A 20-second held note does not stop early on bowed and wind instruments.
- [ ] Pizzicato and staccato use their own recordings.
- [ ] The bass guitar has recordings across its range.
- [ ] Every new sound has a verified licence and is in the credits.
- [ ] Loudness, tuning and delay still meet the measurements in [open checks](open-checks.md).

## Risks

| Risk | Response |
|---|---|
| Loops can be heard as a pulse | Crossfade, and check each one by listening |
| More styles make downloads larger | Load only the styles a piece uses; keep large sets optional |
| No free solo viola or cello is good enough | Keep the sections and say so in the instrument list |

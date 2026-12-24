# Phase 10: Advanced Production

| | |
|---|---|
| **Complexity** | Very High |
| **Relative effort** | 5 or more, in separate releases |
| **Depends on** | Phase 5. Plugin work also needs a stable engine protocol |
| **Unlocks** | Finished productions without leaving Muse |

## Objective

Raise audio quality from a good preview to something releasable, **guided by what users ask for**.

## Scope

Five independent releases. Choose the order from user demand; the order below is the default. Each can be dropped.

| Release | Contents | Effort |
|---|---|---|
| **10A: Mixing** | Audio tracks and clips, fades, buses, automation, reverb, EQ, compressor, limiter, loudness report, FLAC and separate track export | 2 |
| **10B: Expression** | Swing, seeded humanisation, phrase shaping, better legato | 1 to 2 |
| **10C: Plugins** | CLAP instruments and effects, then VST3 | 2 to 3 |
| **10D: Live** | Re-evaluating while playing, endless repeats, MIDI input | 2 to 3 |
| **10E: Singing** | Real sung words for `human` voices, starting with one or two languages | 3 or more |

## Technical tasks

**10A**
1. Track and clip syntax, IR nodes and playback.
2. Buses, sends and automation in the plan and engine.
3. Effects, each behind one interface.
4. Loudness and peak measurement.
5. FLAC writing and separate track export.

**10B**
1. Seeded timing and velocity variation in the performer.
2. Phrase shaping driven by slurs and dynamics.
3. An option to turn everything off and play exactly as written.

**10C**
1. Security review and consent design.
2. Host process, separate from the engine.
3. CLAP instruments, then effects and saved state.
4. VST3 on the same host interface.

**10D**
1. Rules for changing music at bar boundaries.
2. Replacing part of a plan during playback.
3. Live-only endless repeats, refused by export and by normal checking.

**10E**
1. Try the Latin words of the [Requiem example](../examples/07-requiem.muse) with an Italian voice. No Latin support was found in OpenUtau. If it fails, start with a supported language.
2. Compare OpenUtau, DiffSinger and NNSVS.
3. Turn sung text into speech sounds for each language.
4. Run the singer as a separate program that returns audio; place it on the timeline as a clip.
5. Voices as optional downloads, each with a clear licence and the singer's consent.

## Architectural decisions

- Effects are fixed building blocks, not a DSP language. Consider Faust if users need custom DSP.
- Expression is applied by the performer, so MIDI and audio benefit equally.
- Plugins run in their own process. That contains crashes but is not a security sandbox.
- Projects using plugins are marked as not reproducible.
- Live mode uses the ordinary cursor, asking for the next few bars repeatedly.

## Recommended libraries

FFTConvolver, DaisySP or cycfi/q, libebur128, libFLAC, Signalsmith Stretch, CLAP, VST3 SDK 3.8 or later (MIT), libremidi. See [audio tools](design/10-audio-tools.md).

## Deliverables

One release per part, each with documentation and examples.

## Testing strategy

- Effects: known input compared with expected output within tolerance.
- Loudness compared with published test signals.
- Separate tracks add up to the full mix when the master has no effects.
- The same seed always gives the same performance.
- Plugins that crash, hang or return invalid audio.
- Live: hours of random edits without a dropout or crash.

## Acceptance and exit criteria

- [ ] **10A:** a musician finishes a piece they would publish without using a DAW; loudness is within 0.1 LU of a reference meter.
- [ ] **10B:** in a blind comparison, listeners prefer the expressive version; exact mode is unchanged.
- [ ] **10C:** a crashing plugin never stops Muse; at least 10 popular plugins work.
- [ ] **10D:** changes take effect at the next bar without a gap.
- [ ] **10E:** listeners can write down most of the sung words, and every voice offered has a licence that permits sharing the result.
- [ ] Ordinary pieces still render identically to earlier versions unless the user opts in.

## Milestones

One per release, after a short review of user requests.

## Risks

| Risk | Response |
|---|---|
| Muse turns into a DAW | Ask whether each feature helps *composing*; prefer good export |
| Plugin compatibility is endless work | A tested list; no promise for the rest |
| Plugins run untrusted code | Clear consent; never installed through Muse packages |
| Effects break real-time limits | Measure cost; keep the allocation checks |

## Parallel work

10A and 10B are independent. 10C benefits from 10A's buses. 10D and 10E need neither.

## Deferred or not planned

Recording, a graphical mixer, video sync, surround sound, physical modelling engines, machine-learned composition, native code generation.

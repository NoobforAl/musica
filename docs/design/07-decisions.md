# 07. Architectural Decisions

Answers to the brief's critical questions, followed by decisions that arose during the work.

| # | Question | Alternatives | Decision | Main trade-off |
|---|---|---|---|---|
| 1 | Custom AST and Music IR? | Use MusicXML or MIDI internally | **Yes, both custom** | More work, but no existing format holds patterns, exact time and arrangements |
| 2 | Immutable IR? | Edit in place | **Yes** | Slightly more memory; safe caching and concurrency |
| 3 | Patterns symbolic or expanded? | Expand at compile time | **Symbolic in Music IR, expanded in the Plan** | Consumers need a cursor |
| 4 | How do functions work? | Embedded scripting; macros | **Pure patterns evaluated by the compiler, no recursion** | Less power; guaranteed termination |
| 5 | How are loops represented? | Copy events | **A `Repeat` node with a finite count** | Exporters must handle repeats |
| 6 | How do pieces synchronise? | One global tempo; all independent | **The arrangement's tempo if it has one, with `own tempo` to opt out** | Following pieces lose their own tempo changes; Musica reports this |
| 7 | How do tempo changes affect absolute time? | Convert early | **Notes keep musical time; the tempo map converts at performance.** Clips placed in seconds do not move | Absolute and musical items can drift apart when tempo is edited; intended |
| 8 | Scores and audio tracks together? | Two project types | **Parts hold notes, tracks hold clips, and both meet in the Plan** | Clips never appear in the score |
| 9 | How are playability limits modelled? | Rules as code in packages | **Fixed algorithm families, with data from packages** | New families need a Musica release |
| 10 | Is playability deterministic? | Machine-learned scoring | **Output always is; certainty is labelled** | Difficulty remains approximate |
| 11 | Separate audio process? | CGO; shared library | **Yes** | Two binaries to ship |
| 12 | VST3 or CLAP in the first release? | Either | **Neither. CLAP first, in phase 10** | Producers wait |
| 13 | Which standards to reuse? | Invent | **SFZ, SF2, SMF, MusicXML, SemVer, TOML, LSP, OCI** | We inherit their quirks |
| 14 | What is not in the first release? | | See [the MVP list](09-mvp-risks-review.md#not-in-the-mvp) | |

## Further decisions

| # | Topic | Decision | Reason |
|---|---|---|---|
| 15 | Musical time | Exact fractions | Ticks cannot represent every tuplet |
| 16 | Absolute time | Integer flicks | Exact at all common sample rates |
| 17 | Engine input | Performance Plan only | Keeps musical concepts out of C++ |
| 18 | Transport | stdin/stdout | No ports or firewall prompts |
| 19 | Encoding | FlatBuffers, plus JSON for tests | Fast to read, easy to compare |
| 20 | Audio I/O | miniaudio | Permissive, small, active |
| 21 | Sampler | sfizz, pinned | Permissive; its long gap between releases needs a fallback |
| 22 | JUCE | Not used | AGPL or paid, and its strengths are not needed |
| 23 | LLVM | Not used | Musica outputs data, not machine code |
| 24 | Engraving | Verovio as an external program | Avoids building an engraver; keeps LGPL code separate |
| 25 | Source pitch | Sounding pitch | One meaning for a note everywhere |
| 26 | Parser | Hand-written | Better messages for musicians |
| 27 | Dependency resolution | Minimal version selection | Predictable without a solver |
| 28 | Packages | Data only | Safe by construction |
| 29 | Repository | One repository for Go and C++ | The plan format and both its users change together |

## Changing a decision

Phase 1 may overturn numbers 20, 21, 24 and any syntax choice. After phase 1, record a change by adding a dated entry here with the evidence. Do not rewrite the earlier row.

### Changes

| Date | Change | Reason |
|---|---|---|
| 2026-12-24 | New syntax: `{ }` blocks, `measure`, `use … as …`, `vi.D5`, lengths as words. Replaces `C4:q`, `import`, `phrase`, `piece` and `arrangement` | The owner found the first version too close to programming |
| 2026-12-24 | A layout with rows and `\|` was tried and rejected | Too many unfamiliar signs |
| 2026-12-24 | Singing added: `human(woman, high)` and sung text on notes | Requested by the owner. Real sung words come in phase 10E |
| 2026-12-24 | By measure and by part are two views of one Music IR, stored as cells (player × measure). By measure is the default | Owner's request; conversion tested on four examples. [Details](12-views-and-model.md) |
| 2026-12-24 | A second line for one player needs `then` or `also` | It was unclear whether they sound together |
| 2026-12-24 | Loudness covers the block, line or note where it is written; the latest start wins | Its scope was undefined |
| 2026-12-24 | Words are syllables attached to notes | They must be checked, printed and later sung |
| 2026-12-24 | No sung Latin is promised. Phase 10E tests an Italian voice first | No Latin support was found in OpenUtau |
| 2026-12-24 | Credits and licences are part of the piece, the project and every export | Owner's request; the Requiem's source gives two different licence statements |
| 2026-12-24 | `pluck D 4 3 2 1 2 3`: a guitar chord and the order of its strings | Requested by the owner; it is how guitarists learn finger-picking |
| 2026-12-24 | nlohmann/json reads the plan in the engine; `gomidi/midi` and `BurntSushi/toml` in Go | JSON comes before FlatBuffers (row 19), so the engine needs a reader. [Packages](../dependencies.md) |
| 2026-12-24 | FFmpeg reads and writes sound files, as LGPL shared libraries. Replaces miniaudio's readers and the planned libFLAC | Requested by the owner; covers far more formats. [Rules](../dependencies.md#ffmpeg-rules) |
| 2026-12-24 | Catch2 for C++ tests | Tolerances, many inputs for one test, and speed measurement |
| 2026-12-24 | Rows 15, 16, 20, 21 and 24 confirmed: exact fractions, flicks, miniaudio, sfizz and Verovio | [Phase 1 experiments](../phase1/experiments.md) |
| 2026-12-24 | `go-muse/musicxml` reads and writes MusicXML | It passed the W3C test suite |
| 2026-12-24 | On piano, held notes cannot prove that something is impossible | The pedal can hold them |
| 2026-12-24 | Proposed: the key signature and earlier sharps never change a note; `F4` is always F natural | Each note can be read alone. It differs from paper, so the musician test checks it |
| 2026-12-24 | Proposed: a repeat for everyone counts its measures once, a repeat in one part counts them each time | The first matches printed music; the second cannot be printed with repeat signs |
| 2026-12-24 | Phase 2 starts before the musician test | The owner's decision: finish the program first, then revise the grammar. Rows marked "proposed" stay open |
| 2026-12-24 | Test pack changed after a review: key questions before any answer is visible, equal cards, longer sheet 4, larger scores, more writing lines, guide examples that are full measures | A musician's review found that the pack gave away one answer and did not teach `instrument` |
| 2026-12-24 | From the same review, kept for after the test: one-letter lengths, `f` next to `F`, and whether the key changes notes | Only musicians can answer these |
| 2026-12-24 | `musica fmt` keeps the spaces between notes | Musicians line up columns with them |
| 2026-12-24 | A note tied from the measure before takes no syllable | It is still the same sung note |
| 2026-12-24 | The plan and the messages are JSON, one message on each line | Loading is fast enough, and people can read it |
| 2026-12-24 | Playback prepares sound 0.7 seconds ahead in its own thread | No gaps, and the speakers get exactly what a file gets |
| 2026-12-24 | Own SFZ files, made from the original recordings | The original ones had silent, uneven and late notes |
| 2026-12-24 | Recorded sounds are downloaded only when asked for: `musica sounds get` | They are 3 to 230 MB for each instrument |
| 2026-12-24 | A piece with few players is played louder | A single guitar was hard to hear |
| 2026-12-24 | Hidden control signs in a piece are a mistake (E104) | A piece from someone else could otherwise control the terminal |
| 2026-12-24 | A `tempo` in `main` is for all its pieces, and the measures of `main` are those of its first piece | Simple for the usual case; `own tempo` and `meter` change it |
| 2026-12-24 | `musica view` and `musica fmt --by` compare the music of both versions, sound included, and refuse if anything differs | Changing the layout must never change a piece |
| 2026-12-24 | What stands below parts comes after them | A `key` or `tempo` there used to count from the start of the parts |
| 2026-12-24 | `musica lint` only warns about what is certain, or nearly so; fingering came with phase 6 | A false warning costs more trust than a missing one |
| 2026-12-24 | SF2 and SF3 files are read in Go and played by sfizz; FluidSynth is not used | No LGPL library to ship, and Go checks the tables of files from strangers. Modulators and LFOs of a font are left out |
| 2026-12-24 | `musica sounds get song.muse` downloads only the ways of playing and the loudness that a piece uses, for every key | 409 MB instead of 1,085 MB for the Requiem, and changing a note needs no new download |
| 2026-12-24 | The package manifest waits for phase 9 (now built) | Nothing reads it before; folders can already be shared by copying them |
| 2026-12-24 | The language server has its own small protocol layer, not `glsp` | It is about 200 lines, and leaves the control of threads and cancelling to us |
| 2026-12-24 | The server checks the whole text again after each pause in typing | 10,000 notes take about 60 ms. Checking only changes would be harder and could be wrong |
| 2026-12-24 | The help for each word is one page, [help](../spec/help.md), which the program contains | Tests compile every example in it, and no word can be missing |
| 2026-12-24 | The extension includes `musica`, `musica-engine` and FFmpeg | A musician installs one thing |
| 2026-12-24 | Musica reads and writes MusicXML itself; `go-muse/musicxml` only checks it in tests | A tree of elements is about 300 lines, also reads imperfect files, and the check stays independent |
| 2026-12-24 | MIDI is imported by our own reader | The library reserves as much memory as a damaged file asks for |
| 2026-12-24 | A slur goes from the first `legato` note to the note after the last one | `legato` joins a note to the next one |
| 2026-12-24 | `musica import` never overwrites a file, and says what it left out, with the measure | Someone may have changed the music since |
| 2026-12-24 | `musica score` makes a page for a browser, which prints it or saves it as PDF | No PDF library to ship |
| 2026-12-24 | The editor first shows a handwritten page; printed notes and blocks are a choice | The owner's wish: like notes that someone wrote on paper |
| 2026-12-24 | The unevenness of the handwriting is made from the shapes themselves, not by chance | The page must not tremble while someone types |
| 2026-12-24 | The fingering search keeps all possible ways instead of the cheapest one | It cannot miss a fingering, and needs no invented costs |
| 2026-12-24 | The usual player is advanced; hints about taste are off | Few false alarms on published music |
| 2026-12-24 | A chord by name is `pluck Em half`, not `chord Em` | `chord A7` already means the note A7, and `pluck` always has a chord name after it |
| 2026-12-24 | Packages are copied into the folder of the piece | Simple, safe and offline; costs disk space when many pieces use the same big sounds |
| 2026-12-24 | Packages cannot use other packages | No versions to solve; what is inside is all there is |
| 2026-12-24 | No OCI, no Zstandard, no signatures | A zip file on any web site is enough. `muse.lock` notices every change |
| 2026-12-24 | Expression is one word, `feel natural`, and off without it | A composer must be able to hear exactly what is written. Listeners have not compared both yet |
| 2026-12-25 | Mixing uses words of an amplifier, `bass up 20%`, `even 30%`, not Hz, ratios and thresholds | Musica is for musicians. Whoever needs more takes one file for each player into another program |
| 2026-12-25 | Room, tone, limiter and loudness meter are our own code | Each is small, a standard formula, and tested against known values; no new licences |
| 2026-12-25 | The limiter is always on, and says when it had to turn down 3 dB or more | A beginner must never get distorted sound |
| 2026-12-25 | The small differences of `feel natural` follow the place of a player in the piece, not its name | A new name must not change the music |
| 2026-12-24 | Every rule for `feel natural` must hold in most of 1036 real performances | A rule from four pieces looked perfect and was wrong for the others |
| 2026-12-25 | Effects use the units of a studio, Hz, dB and ms, and stand in blocks of their own | Experts know these units. The simple words such as `bass up 20%` stay, and nobody else meets the new ones |
| 2026-12-25 | All tracks of a player come together in a bus before the effects | A compressor must hear the whole player, not each recording alone |
| 2026-12-25 | An effect that changes must already stand in `use` | There is one place that says how a player sounds at the start |
| 2026-12-25 | Packages stand in `muse.toml`, exact checksums in `muse.lock` | The owner's wish: like Cargo. A person writes one file, and Musica the other |
| 2026-12-25 | Musica shows the corrected line, but never changes a file by itself | The owner's choice: like Rust |
| 2026-12-25 | Plugins: only CLAP, each in a program of its own, and only after the person allowed that file on this computer | A plugin is a program from someone else. A crash must not stop the music, and a piece must not be able to start one. It is no protection for the computer, and Musica says so |
| 2026-12-25 | Musica compares the checksum of a plugin before every use | Another file under the same name must not inherit the permission |
| 2026-12-25 | Sounds can be downloaded all at once, updated and removed, and Musica offers it when a piece needs them | The owner's wish. Nothing is downloaded without a yes, and an update only follows the list inside the installed Musica, because there is no public home yet |
| 2026-12-25 | `musica sounds remove unused` only looks in folders of Musica's own sources, and asks first | People may keep their own files beside them |
| 2026-12-25 | Held notes repeat their steady part. The place is chosen by a tool, once, and stands in the catalogue | A note must not stop early, and playing needs no more work |
| 2026-12-25 | Bass guitar from Karoryfer, and new recordings for electric guitar, banjo, ukulele and accordion | All CC0 or CC BY, with fixed versions. A banjo under GPL and a mandolin without a licence were left out |
| 2026-12-25 | The panel shows whole A4 pages, the same as on paper, with buttons to turn them. Every line has two measures or more where that is possible | The owner's wish: like printed music. Musica tries up to five sizes and takes the best |
| 2026-12-25 | One player alone also shows the instrument and how to play each note. Musica works out the fingers itself in `internal/hands`; what the composer wrote always wins | The owner's wish. Most pieces have no finger numbers, and a beginner needs them. A piece with one player opens this way |
| 2026-12-25 | A note without a known fingering gets a question mark, never a guess | Wrong fingerings are worse than none. Charts of rare instruments disagree |
| 2026-12-25 | Notes from recordings come from the Basic Pitch model in a C++ program of its own, without Python. Essentia is only used if people install it themselves | The owner's wish. A strange file cannot disturb the audio engine, and the AGPL does not fit inside Musica |
| 2026-12-25 | Values with a name say their kind first: `rhythm tap = 1 1 1 1`. There are five kinds: `note`, `notes`, `chord`, `rhythm`, `number`. They never change | The owner's wish. Whoever reads the line knows what it is. `:=` was proposed, but `=` is a sign that everyone knows |
| 2026-12-25 | A value can say who it is for: `notes riff for Guitar = …` | The owner's wish. Some notes and rhythms make sense for one instrument only |
| 2026-12-25 | `use "folder"` brings every file of a folder, each behind its own name. `use Motif from "file"` brings single names | Short for whoever writes, and a reader still sees where a name comes from |
| 2026-12-25 | The deep check gives six ratings and no total. They say how usual the music is for a style, never how good | The owner's wish. A single number for beauty would be false |
| 2026-12-25 | A measurement counts only if it tells real scores from spoiled ones. The results are published, also the bad ones | Otherwise a number only looks exact |
| 2026-12-25 | The deep check is written in Go, in one package, and reads the music model without changing it | It needs no sound, and the same piece must always give the same result |
| 2026-12-25 | The sound check hears each player apart, from files that the engine writes to a temporary folder. The check itself is Go | The engine did not have to change, and a masked player can be named |
| 2026-12-25 | Tablature is written only when asked for, and import skips it | It shows the same notes a second time |
| 2026-12-26 | The language is called Musica; before, it was Muse. The file ending `.muse`, `muse.toml` and `muse.lock` stay | A friendly word in many languages, and no clash with Muse Group. Old pieces work without a change |
| 2026-12-31 | A model may compare two versions of a sound: `musica compare`. It gives no total and no winner, and it never judges the music. Each of its scales is shown only if it tells clean sound from spoiled sound in 80% of pairs | The owner's wish. No model is proven for the sound of instruments, so it gives a hint and ears decide |
| 2026-12-31 | Large models are not in the package. `musica models get` brings them, with a fixed version and a SHA-256 sum. The model runs in a program of its own, never in `play`, `check` or `render` | 416 MB is more than all the rest, and rendering must stay repeatable |
| 2027-01-01 | Each line of a player has its own loudness. A word in the top line is for all lines; a word in an `also` line is for that line. The latest start wins, and at the same moment the line's own word | Two hands on one piano must be able to play `f` and `p`. In the Étude by Chopin, 29 of 2,082 notes got another strength, which the owner accepted |
| 2027-01-01 | Lines are matched by their order: the first `also` with the first `also`. They have no names. A note, I105, tells where this may be unclear | Enough for most piano music, and no new word. The musician test will ask about names |
| 2027-01-01 | `at measure 5 to 6` with one value counts only in these measures, for tempo, meter and key as for volume. A slow change lasts over all of them, and then stays | Before, `to 6` was ignored without a word |
| 2027-01-01 | `reversed` keeps ties and slurs between the same two notes, moves loudness with its notes, and turns `cresc` into `dim` | The same music backwards, and not only its pitches |
| 2027-01-01 | `mirrored` keeps the distance in letters: E4 around C4 is Ab3, not G#3 | It sounds the same, and the page is right |
| 2027-01-01 | A tie may lead into another line of the same player | When three voices become two, the bass has another place. The pitch says enough |
| 2027-01-01 | A pattern may be called M or V1 if the file has it. From another file, write `M()` | `main` accepted such names already |
| 2027-01-01 | After a pickup, the last measure may lack what the pickup has, if all who play there end together | Every printed score does this |
| 2027-01-01 | A `cresc` without an end sounds as before, but gets a note, I104 | It may be wanted, and is more often forgotten |
| 2027-01-01 | The piano has the sounds of its keys and strings when a key goes up, as loud as in the original. Who has an older download keeps the old sound, and is told how to get the new ones | The owner listened and agreed. Nobody must download anything |
| 2027-01-01 | The piano has a pedal: `pedal` and `pedal up`, between notes, one for all lines. It makes notes longer and never cuts a key that is held. Two lines that disagree at one moment are a mistake, E410. In a file that uses `pedal` as a name, it stays that name | The owner approved these words. The plan for the engine did not change, and old pieces work as before |
| 2027-01-01 | While the pedal of a piano is down, the strings that nobody plays hum along, and the pedal makes its noise. The engine works the hum out; the noise is recorded, and only who wants it downloads it. The plan has a new field, `pedals`, and stays version 3 | The owner chose the loudness by listening. An engine that does not know the field plays as before, and a piece without a pedal sounds exactly as before |

## Decisions the project owner must make

| Question | Recommendation | Needed by |
|---|---|---|
| Licence of Musica itself | **Decided 2026-12-24: Apache-2.0** | Done |
| Final name | The language is called Musica since 2026-12-26; check trademarks | Public release |
| Which musicians will test the syntax? | Five to eight, mixed backgrounds | Phase 1 |

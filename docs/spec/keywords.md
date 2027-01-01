# Keywords

Every word with a special meaning in Musica. **Draft:** the phase 1 user test may change it. See [grammar](grammar.md) for how they fit together.

**To write a first piece you need only:** `composition`, `instrument`, `measure` and note names.

"Phase" is the [roadmap](../README.md#phases) phase that adds the word.

## Blocks

Each of these is followed by `{ }`.

| Word | Meaning | Example | Phase |
|---|---|---|---|
| `composition` | A piece of music | `composition Nocturne { }` | 2 |
| `part` | Everything one instrument or singer plays | `part vi { }` | 2 |
| `measure` | One bar; the number is optional | `measure 1 { }` | 2 |
| `repeat` | Play again | `repeat 4 { }` | 2 |
| `ending` | A different ending for each repeat | `ending 1 { }` | 4 |
| `section` | A named part of the piece | `section Chorus { }` | 4 |
| `pattern` | Music to reuse | `pattern Arpeggio(root) { }` | 4 |
| `main` | Plays compositions together | `main { }` | 4 |
| `play` | Plays a composition or pattern | `play Melody { }` | 4 |
| | Plays a sound file | `play "rain.wav" { }` | 10 |
| `instrument` | Makes an instrument | `instrument SevenString like Guitar { }` | 5 |
| `layer` | One of several sounds in an instrument | `layer Cello { }` | 5 |
| `ensemble` | A group of players | `ensemble StringTrio { }` | 5 |

## Short names

| Write | Meaning | Phase |
|---|---|---|
| `use Violin as vi` | Then `vi.D5` is a violin note | 2 |
| `use Soprano as so` | The same for a singer | 2 |
| `use Violin as vi { label "Violin I" }` | Printed name; also `volume`, `pan`, `room`, `bass`, `middle`, `treble`, `even` and `effects` | 4 |
| `players StringTrio` | In a composition: use the names from an ensemble | 5 |
| `use "patterns/basic" as te` | Another file; then `te.Arpeggio(C4)` | 4 |
| `use "patterns"` | Every file of a folder; then `basic.Arpeggio(C4)` | |
| `use Arpeggio, tap from "patterns/basic"` | Only these names; then simply `Arpeggio(C4)` | |
| `use "maria/oud"` | A package made by someone else | 9 |

## Values with a name

They stand at the top of a file. First the kind, then the name, then `=`. They never change.

| Kind | Holds | Example | Use it as |
|---|---|---|---|
| `note` | One note | `note home = D3` | `home half`, `home + perfectFifth half` |
| `notes` | Notes in a row, with or without lengths | `notes theme = D4 F4 A4 D5` | `theme`, `theme each quarter`, `theme up octave` |
| `chord` | Notes together | `chord bright = D4 F#4 A4` | `chord bright half` |
| `rhythm` | Lengths and rests | `rhythm tap = 1 1 1 1` | `C4 D4 E4 F4 each tap` |
| `number` | A number or a percentage | `number fast = 140` | `tempo fast`, `vi. volume quiet` |

**For some instruments only:** `notes riff for Guitar = E2 G2 A2 E2`. Drums always need it: `notes beat for DrumKit = kick hihat snare hihat`.

## About the piece

| Word | Meaning | Example | Phase |
|---|---|---|---|
| `instrument` | Who plays, if there is only one | `instrument Piano` | 2 |
| `tempo` | Quarter notes per minute, or another length | `tempo 90`, `tempo half = 90` | 2 |
| `to` | Gradual change over the next measure, or over the measures of `at measure` | `tempo 90 to 120` | 2 |
| `meter` | Beats in a measure | `meter 3/4` | 2 |
| `key` | `major` or `minor`, for the printed page. It never changes a note | `key D minor` | 2 |
| `pickup` | A short first measure | `pickup quarter` | 2 |
| `volume`, `pan` | Change while the music plays; see [mixing](playing.md#mixing) | `at measure 5 to 8 vi. volume 40% to 90%` | 10 |
| `room` | `none`, `small`, `hall` or `church` | `room church` | 10 |
| `fade` | `in` or `out`, for the whole piece | `fade out 5 seconds` | 10 |
| `feel` | `natural`: played like a person. `swing`: eighth notes long and short, as in jazz | `feel natural` | 10 |
| `by` | Composer | `by "W. A. Mozart"` | 2 |
| `language` | Language of the words | `language Latin` | 2 |
| `at measure` | A setting or loudness from outside the measure. With `to`, only in these measures | `at measure 9 tempo 120`, `at measure 5 to 6 key G major` | 2 |
| `order` | Order of the sections | `order Verse, Chorus, Verse` | 4 |

## Lines in a measure

| Word | Meaning | Example |
|---|---|---|
| `then` | Continues the same player's line above | `then piano. C4 half` |
| `also` | The same player, at the same time | `also piano. C3 half` |
| `same` | The same as this player's last measure, or another one | `violin. same as measure 1` |

## Notes

| Write | Meaning |
|---|---|
| `C4`, `F#4`, `Bb3` | Note, sharp, flat |
| `Do4`, `Mi4`, `Sol4` | The same with Do Re Mi. Do is always C |
| `rest` | Silence |
| `chord D4 F4 A4 half` | Notes together |
| `D4 x3` | The same note three times |
| `pluck Em half` | Guitar: the whole chord. Add `strum` to spread it |
| `pluck D 4 3 2 1 2 3` | Guitar: hold a D chord and play these strings in this order |
| `{ C5 D5 E5 } quarter` | Three notes in the time of one quarter |

## Lengths

| Word | Letter | Beats in 4/4 | Word | Letter | Beats in 4/4 |
|---|---|---|---|---|---|
| `whole` | `w` | `4` | `eighth` | `e` | `0.5` |
| `half` | `h` | `2` | `sixteenth` | `s` | `0.25` |
| `quarter` | `q` | `1` | `thirtysecond` | `t` | `0.125` |

A dot makes a note half as long again: `quarter.` or `q.`

`each` gives one length to many notes: `D5 F5 A5 F5 each eighth`.

## Singing

| Write | Meaning |
|---|---|
| `human(woman, high)` | A voice: `woman` or `man`, and `high`, `middle` or `low` |
| `Soprano` `MezzoSoprano` `Alto` `Tenor` `Baritone` `Bass` | The same voices by name |
| `A4 "Haaa" 2` | Sing "Haaa" on A4 for two beats |
| `"Mi-" "o"` | A hyphen: the word continues |
| `sings "Di-es i-rae"` | Words for the line above, one syllable for each note |
| `_` | In `sings`: hold the syllable for one more note |
| `sings verse 2 "…"` | Another verse |

## Loudness

`ppp` `pp` `p` `mp` `mf` `f` `ff` `fff`, from softest to loudest. Write one before a note; it stays until the next.

Alone on a line, it covers everyone in that composition, section or measure. `A5 with f` covers one note.

`cresc` grows louder and `dim` grows softer, until the next loudness word.

## Pedal

| Write | Meaning |
|---|---|
| `pedal C3` | The pedal goes down with this note, and the notes ring on |
| `pedal` again | The old notes stop, and the pedal goes down again: for a new harmony |
| `pedal up` | The pedal goes up |

There is one pedal for the whole piano, whichever line it is written in.

## How to play a note

Written after the length: `D5 quarter staccato`.

| Word | Meaning | Word | Meaning |
|---|---|---|---|
| `staccato` | Short | `pizzicato` | Plucked |
| `accent` | Stronger | `bowed` | Bowed again |
| `tenuto` | Full length | `tremolo` | Repeated in sixteenths |
| `legato` | Smooth | `trill` | Quick change with the note above |
| `hold` | Wait on this note | `muted` | Muted |
| `tie` | Join to the next note | `strum` | Chord spread quickly |

## Patterns

| Word | Meaning | Example |
|---|---|---|
| `+` `-` | Higher or lower | `root + perfectFifth`, `root + 7` |
| `up`, `down` | Move the whole pattern | `Motif up perfectFifth` |
| `reversed` | Backwards, with its ties and loudness | `Motif reversed` |
| `mirrored` | Upside down around a note | `Motif mirrored D4` |
| `stretched` | Longer | `Motif stretched 2` |

**Distances:** `minorSecond` `majorSecond` `minorThird` `majorThird` `perfectFourth` `perfectFifth` `minorSixth` `majorSixth` `minorSeventh` `majorSeventh` `octave`. Short forms also work: `m3`, `M3`, `P5`. A plain number counts semitones.

## Inside `play`

| Word | Meaning | Example |
|---|---|---|
| `on` | Choose the instrument | `play Arpeggio(C4) on Piano` |
| `start` | When to begin | `start measure 3`, `start 2.5 seconds` |
| `after` | Begin when another ends, repeats included | `after Melody` |
| `pan` | `left`, `right` or `center` | `pan left 40%` |
| `volume` | Loudness | `volume 80%` |
| `repeat` | Play again | `repeat 2` |
| `for` | Repeat up to a length, complete times only | `for 30 seconds`, `for 8 measures` |
| `cut` | Stop exactly at that length | `for 30 seconds cut` |
| `own tempo` | Ignore the tempo in `main` | `own tempo` |
| `fade` | `in` or `out` | `fade in 3 seconds` |
| `room` | How much of the room, or another one | `room 150%`, `room church` |
| `bass`, `middle`, `treble` | The tone, `up` or `down` | `treble up 20%` |
| `even` | Loud and soft closer together | `even 40%` |

A sound file is played in the same way: `play "sounds/rain.ogg" { volume 60% }`.

Everything starts together unless you say otherwise.

## Credits

Inside `credits { }` in a composition. Each is followed by text in quotes.

| Word | Meaning |
|---|---|
| `composer`, `words`, `completed`, `arranger` | People who made the work |
| `based on "…" { }` | The edition or file it was copied from |
| `editor`, `typesetter`, `publisher`, `source`, `address` | About that edition |
| `license` | Its licence, such as `"CC0-1.0"` |
| `changes`, `remark` | What was changed, and anything else to know |

## Making instruments

The guide is [making instruments](../making-instruments.md).

| Word | Meaning | Example |
|---|---|---|
| `like` | Start from another instrument | `instrument SevenString like Guitar { }` |
| `range` | Lowest and highest note | `range B1 to D6` |
| `clef` | Clef | `clef treble` |
| `written` | Printed higher or lower than it sounds | `written up octave` |
| `kind` | `fretted`, `keyboard`, `bowed`, `wind`, `fixed`, `drums` or `singer` | `kind fretted` |
| `strings`, `frets` | For string instruments | `strings E2 A2 D3 G3 B3 E4` |
| `names` | The drums of a kit | `names kick snare` |
| `tone` | A simple built-in sound | `tone plucked` |
| `midi` | General MIDI number, from 1 | `midi 41` |
| `sound` | A sound file | `sound "guitar.sfz"` |
| `technique` | A sound file for a way of playing | `technique muted "palm.sfz"` |
| `synth` | Your own sound; its words are below | `synth { wave saw }` |
| `plugin` | A CLAP plugin of this computer that plays the notes; see [plugins](../expert-sound.md#plugins-from-other-people) | `plugin "Surge XT" { "Filter 1 Cutoff" 40% }` |
| `octave` | Move a layer | `octave -1` |
| `loudness` | When a layer plays | `loudness ppp to mf` |

### Between the braces of `synth`

These words count only there, so they can be names elsewhere. The guide is [sound for experts](../expert-sound.md).

| Word | Meaning | Example |
|---|---|---|
| `wave` | `sine`, `triangle`, `saw`, `square` or `noise`, up to 8 together | `wave saw 100% octave -1` |
| `detune` | Makes a wave wider, 0 to 100 cents | `wave saw detune 8 cents` |
| `attack`, `decay`, `sustain`, `release` | How a note begins, settles, stays and ends | `attack 20 ms  decay 300 ms  sustain 70%` |
| `lowpass`, `highpass` | Take away high or low sounds, 20 to 20,000 Hz | `lowpass 1200 Hz sharp 30%` |
| `vibrato` | Moves the pitch, 0.1 to 20 Hz and up to 200 cents | `vibrato 5 Hz 20 cents` |

Units: `Hz` and `kHz`, `ms` and `seconds`, `cents`, and `%`.

### Between the braces of `effects`

`effects { }` can stand in `use`, in `play` and in `main`, with up to 16 effects. They work in the order in which they are written.

| Word | Meaning | Example |
|---|---|---|
| `lowpass`, `highpass` | Take away high or low sounds | `highpass 80 Hz` |
| `boost` | Louder or softer around a frequency, up to 24 dB | `boost 300 Hz -4 dB` |
| `compressor` | Turns loud moments down. `ratio`, `attack`, `release` and `gain` are optional | `compressor -18 dB ratio 4 attack 10 ms release 120 ms` |
| `distortion` | A rough sound | `distortion 30%` |
| `chorus` | Like several players | `chorus 30%` |
| `plugin` | A CLAP plugin of this computer | `plugin "My Reverb" { "Mix" 30% }` |
| `as` | A name, if a player has two of a kind | `lowpass 300 Hz as sweep` |
| `delay` | Echoes, up to 4 seconds apart. `feedback` below 100% | `delay eighth 35% feedback 40%` |

## Accepting a warning (phase 4)

`allow P201 "two guitarists"` accepts a warning in the next measure. The reason is required.

## Names

- Names of compositions, patterns and instruments **start with a capital**: `Arpeggio`.
- Short names, values, pattern inputs and drums start with a small letter: `vi`, `tap`, `root`, `kick`.
- A name cannot be a word from this page, or look like a note or length, such as `A4` or `q`.

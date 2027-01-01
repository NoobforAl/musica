# Messages

What Musica says when something is wrong. **Version 0.1, draft:** the wording is a proposal, and the [musician test](../phase1/README.md) checks whether people understand it.

Every message below has an example in [mistakes.toml](mistakes.toml), wrong and corrected. The compiler must give the same code on the same line.

## How a message looks

```text
error[E301]: Measure 2 has 5 beats for the flute, but 4/4 has 4.
 --> song.muse:6:53
  |
4 |     meter 4/4
  |     --------- 4 beats in a measure
5 |     measure 1 { C4 D4 E4 F4 }
6 |     measure 2 { G4 quarter  A4 quarter  B4 quarter  C5 half }
  |                                                     ^^^^^^^ 1 beat too many
  |
help: Remove 1 beat.
  |
6 |     measure 2 { G4 quarter  A4 quarter  B4 quarter  C5 quarter }
  |                                                        +++++++
  |
  = more: musica explain E301
```

1. **Say what is wrong in the user's own words:** measures, beats, the piano. Never "token", "parse" or "expression".
2. **Show the place,** with the line and `^` under it. Another place that has to do with it gets `-`, such as where the meter is written.
3. **Suggest one thing to try.** If a word is misspelled, offer the closest one. If one change takes the mistake away, show the line as it would be, with `+` under what is new. Musica never changes the file; the editor does it with one click.
4. **One mistake, one message.** After a mistake in a measure, Musica checks the other measures normally.
5. Codes never change meaning, so people can search for them. `musica explain E301` shows a wrong and a corrected example.
6. **Colours only help.** They appear in a terminal, not in a file or with `NO_COLOR`. `--color always` or `never` decides otherwise.
7. For other programs, `musica check --json` writes each message on one line.

## Letters

| Letter | About | Stops the music? |
|---|---|---|
| `E` | The text cannot be understood | Yes |
| `P` | People may not be able to play it. See [playability](../design/06-linter-playability.md) | No |
| `T` | Style and theory, off by default | No |
| `A` | The whole arrangement | No |

## Reading the text

| Code | Message | Suggestion |
|---|---|---|
| E101 | This composition is never closed. | Add } at the end. |
| E102 | This } closes nothing. | Remove it, or check whether a { is missing above. |
| E103 | This text has no closing quote. | Write "Di-es". |
| E104 | Musica does not use the sign \|. | Give each measure its own { }. |
| E105 | Musica does not know the word "mesure". | Did you mean measure? |
| E105 | Musica has no sfz yet. | Write accent after the note: C4 quarter accent |
| E105 | Musica has no grace notes yet. | Leave it out for now. |
| E105 | In Musica, a chord that is played note after note is called strum. | Write strum after the chord: chord C4 E4 G4 half strum |
| E106 | There is no note H. | Notes are A to G. The German H is B, and the German B is Bb. |
| E107 | Musica does not know the length "quater". | Did you mean quarter? |
| E107 | Musica does not know the length "sixtyfourth". | The shortest word is thirtysecond. In 4/4, write each 0.0625 |
| E108 | C12 is too high to exist. | The number after a note is the octave, 0 to 9. For a length, leave a space: C4 2. |
| E109 | tempo needs a number. | Write tempo 90 |
| E109 | A meter has no groups in Musica yet. | Write meter 5/8 |
| E110 | "tempo" does not belong in a line of notes. | Put it on its own line, outside the measure. |
| E110 | "staccato" comes after its note. | Write C4 staccato |
| E110 | "up" changes a pattern, or notes that have a name. | At the top of the file, write notes tune = C4 quarter D4 quarter. Here, write tune up octave |

## Names

| Code | Message | Suggestion |
|---|---|---|
| E201 | "vi" is not known. | Add this line at the top: use Violin as vi |
| E202 | "vi" already means Violin, from line 1. | Choose another short name for Viola, such as va. |
| E203 | "q" cannot be a short name, because it means quarter. | Choose another, such as vi. |
| E204 | Musica does not know the instrument Violinn. | Did you mean Violin? |
| E205 | There is no file "patterns/missing.muse". | The place is counted from the file you are writing. For a package, run: musica package fetch |
| E206 | There is no pattern called Arpegio. | Write pattern Arpegio { }, or check the spelling. |
| E207 | There is no composition called Melodie. | Did you mean Melody? |
| E208 | There is no ensemble called StringTrio. | Write ensemble StringTrio { }, or use the file that has it. |
| E209 | Musica only uses files in the folder of this piece, or in folders inside it. | Copy the file there, then write its name: use "patterns/basic" |
| E210 | Duet says in each line who plays, so "on Flute" changes nothing. | Remove it, or write those lines without a short name. |
| E211 | main plays no other piece called Melodie. | Did you mean Melody? |
| E212 | One waits for itself, so it would never start. | Give one of the pieces a start. |
| E213 | There is no sound file "rain.wav". | The place is counted from the file you are writing. |
| E214 | volume is written twice. | Keep one of them. |
| E215 | Musica does not understand range A7 to G3. | Write the lowest note first: range G3 to A7 |
| E216 | Two would be made from itself. | Start from an instrument of Musica, such as Violin. |
| E217 | Musica does not know what the layer Magic sounds like. | Name an instrument, such as layer Violin { }, or write tone bowed inside it. |
| E218 | Both would be silent at mf, because no layer plays then. | Let one layer reach further, such as loudness ppp to mf. |
| E219 | Musica cannot read piano.sf2 as an instrument. | Use an SFZ file, such as sound "guitar.sfz" |
| E220 | "me/scales" is a file of yours and also a package. | Give your file another name, or write use "packages/me/scales/scales" for the package. |
| E221 | lowpass cannot be 5 Hz. | Write a value from 20 Hz to 20000 Hz. |
| E222 | pad has no effect called lowpass. | Write it where the player is made: use Piano as pad { effects { lowpass 300 Hz } } |
| E231 | There is no rule P999. | Write the code of the message that you accept, such as P201. |
| E230 | "patterns" is a folder, so it cannot have one short name. | Leave out as te. Each file keeps its own name, such as basic. |

## Values

| Code | Message | Suggestion |
|---|---|---|
| E223 | The kind of tap is missing. | Write rhythm tap = … |
| E224 | tap is a rhythm, which needs lengths and rests, such as quarter eighth eighth. | If you mean this, change its kind: notes tap = … |
| E225 | The file "patterns/basic" has nothing called Arpegio. | Did you mean Arpeggio? |
| E226 | tap is a rhythm, but a note belongs here. | Write each before it, after the notes: C4 D4 E4 F4 each tap |
| E227 | riff is only for Guitar, and Piano plays here. | Choose another value, or add Piano after for. |
| E228 | beat has drums, so only a drum instrument can play it. | Write who it is for: notes beat for DrumKit = … |
| E229 | theme has several notes, so it is not clear what quarter is for. | For each note: theme each quarter. For all of them together: { theme } quarter. |

## Patterns

| Code | Message | Suggestion |
|---|---|---|
| E251 | The pattern Endless uses itself, so it would never end. | Use repeat 4 { } to play something several times. |
| E252 | Arpeggio needs 1 note, but was given none. | Write Arpeggio(C4). |
| E253 | Notes in a pattern need a length. | Add one for all of them: each eighth |
| E254 | root needs a note here, but was given quarter. | Give it a note, such as C4. |
| E255 | Musica does not know the distance "perfectSixth". | Write perfectFifth, P5 or a number of semitones. |
| E256 | A pattern does not say who plays it. | Remove vi. here, and write it where the pattern is used. |

## Measures and lengths

| Code | Message | Suggestion |
|---|---|---|
| E301 | Measure 1 has 5 beats for the piano, but 4/4 has 4. | Remove 1 beat, or move the last note to measure 2. |
| E302 | Measure 1 has 3 beats for the piano, but 4/4 has 4. | Add 1 beat, such as rest quarter. |
| E302 | Measure 1 has 1 beat for the piano, but 4/4 has 4. | Add 3 beats, such as rest half. (with the dot). |
| E303 | 3 notes cannot share 4 beats evenly. | Add a note, write the lengths, or write { C4 D4 E4 } whole for a triplet. |
| E304 | D4 has no length, and measure 1 is already full. | Shorten C4, or move D4 to measure 2. |
| E305 | Measure 1 comes after measure 2. | Put the measures in order. |
| E306 | The last measure of this part has 3 beats, but 4/4 has 4. | Add 1 beat, such as rest quarter. |
| E307 | Notes outside a measure need a length. | Write C5 quarter, or put the notes in measure { }. |
| E308 | These notes are not in a measure. | Write measure 1 { C4 D4 E4 F4 }. |
| E309 | "each" has no notes before it. | Write the notes first: C4 D4 E4 F4 each quarter |
| E310 | This tie leads to a different note. | A tie joins two notes of the same pitch. For a smooth change, write legato. |
| E311 | The length quarter has no note before it. | Write the note first: C4 quarter |
| E311 | The length quarter comes before staccato. | Write C4 quarter staccato |
| E312 | There is no measure 5. | The last one is measure 1. |
| E313 | Only some of these notes have a length. | Write a length for every note in { }, or for none. |

## Players and lines

| Code | Message | Suggestion |
|---|---|---|
| E401 | The piano has two lines in measure 1. | Write "then" if this comes after the line above, or "also" if both sound together. |
| E402 | This line has two players, vi and vc. | Give each player their own line. |
| E403 | "then" has nothing before it. | Remove "then". |
| E404 | Who plays this? | Add instrument Piano to the composition, or start the line with a short name. |
| E405 | tempo is for everyone, so it cannot be inside a part. | Move it out of part vi. |
| E405 | meter is for everyone, so it cannot be inside a part. | Move it out of part vi. For notes that do not fit the bar lines, write them in the part without measure { }. |
| E406 | Loudness for the whole measure must come before the notes. | Move ff to the first line, or write it before a note: vi. ff D5 |
| E407 | The violin plays nothing in measure 1, so there is nothing to copy. | Check the measure number. |
| E408 | The piano is still playing Long from measure 1. | Long lasts 2 measures. Start this in measure 3. |
| E409 | The violin already has notes in measure 1. | Write each measure of a player only once. |
| E410 | Here one line presses the pedal of pf, and another line lets it go at the same moment, in measure 1. | There is one pedal for all lines. Keep only one of the two words. |

## Words

| Code | Message | Suggestion |
|---|---|---|
| E501 | There are 3 syllables but only 2 notes. | Add a note, or remove a syllable. |
| E502 | These words have no notes above them. | Write the singer's notes first, then sings. |
| E503 | The word "Di-" is never finished. | Write the rest of the word, or remove the hyphen. |

## Guitar chords

| Code | Message | Suggestion |
|---|---|---|
| E601 | String 6 is not played in a D chord. | A D chord uses strings 4, 3, 2 and 1. |
| E602 | Musica does not know the chord G#m9. | It knows chords such as D, Dm, D7, Dm7, Dmaj7, Ddim and Dsus4. For others, write the notes. |
| E603 | Only a guitar can pluck a chord shape. | Write the notes instead: D4 A4 D5 |

## Settings and repeats

| Code | Message | Suggestion |
|---|---|---|
| E701 | A repeat needs a number of times, 1 or more. | Write repeat 2 { }. |
| E702 | There is no third time: this repeat plays 2 times. | Write repeat 3, or ending 2. |
| E703 | 4/3 is not a meter. | The second number is 1, 2, 4, 8, 16 or 32. |
| E704 | The tempo must be more than 0. | A calm piece is around 70, a lively one around 130. |
| E705 | There is no section called Bridge. | This composition has: Verse. |
| E706 | pickup must come before the first measure. | Move it to the top of the composition. |
| E707 | Some measures are in no section, so this order would leave them out. | Put every measure in a section. |
| E708 | One is longer than 1 second, so it does not fit once. | Write for 1 second cut, or allow more time. |
| E709 | The tempo already changes slowly from measure 1 to 3. | Write only one tempo for these measures, or start this one at measure 4. |
| E801 | The lengths here are too complicated to calculate exactly. | Use smaller repeats, or fewer different tuplets in one line. |
| E802 | This composition has too many measures. | Musica allows 100000. Check the numbers and repeats. |
| E901 | A setting in `muse.toml` is wrong. | See the line that is marked. |
| E902 | The package anna/oud is in `muse.toml`, but it is not here yet. | Run: musica package fetch |

E801 has no example file: it needs a very unusual line, such as twelve different unfinished tuplet sizes.

## Notes

Musica also gives notes, which never stop the music:

| Code | Message | Suggestion |
|---|---|---|
| I101 | No note was given, so Musica chose E3, a comfortable one. | To choose yourself, write E3 before the text. |
| I102 | Song follows the tempo of main, so its own tempo changes are not heard. | To keep them, write own tempo in play Song { }. |
| I103 | "patterns" is a file and also a folder, so Musica uses the file. | For the folder, name a file in it: use "patterns/basic" |
| I104 | This cresc has no end, so it grows until the end of the piece. | Write where it leads, such as f. |
| I105 | Here Piano has 2 lines, and before there were 3. Loudness stays with the order of the lines. | If a line has another place now, write its loudness here again. |

## Warnings about playing

`musica lint` gives these. They never stop the music. `musica explain P201` gives the reason and an example.

| Code | About |
|---|---|
| P101 | A note is outside the range of the instrument |
| P201 | Notes need the same string |
| P202 | Several notes at once on an instrument that plays one |
| P203 | Too many notes at once for one person: hands, fingers, or a drummer's sticks |
| P204 | The notes are too far apart for the hand |
| P205 | There is no time to move the hand |
| P206 | The notes follow each other too quickly |
| P207 | There is no place to breathe |
| P208 | The pedal is needed, and it is not written (a note, not a warning) |
| P209 | A way of playing that the instrument does not have, such as `pizzicato` on a piano or `pedal` on a violin. Musica ignores the word and plays the note as usual |

P204 to P207 depend on the player. Musica thinks of an advanced one, unless you choose another: `musica lint --profile beginner`.

These are about taste. They are off until [muse.toml](../design/06-linter-playability.md#controlling-the-linter) asks for them:

| Code | About |
|---|---|
| A101 | Low notes are close together |
| T101 | Two parts move in parallel fifths or octaves |
| T102 | A note does not belong to the key |
| T103 | A wide leap for a singer |
| T104 | A high voice is below a lower one |

To accept one, write `allow P201 "two players"` before the measure. To change a rule for a whole project, use [muse.toml](../design/06-linter-playability.md#controlling-the-linter).

## How the music is built

`musica check --deep` gives notes with codes from M101 to M601. They are not mistakes. The page about the [deep check](../deep-check.md#all-findings) lists them.

`musica check --sound` gives notes with codes from S101 to S105, about the [finished sound](../deep-check.md#the-finished-sound).

## Tested

All examples in `mistakes.toml` give exactly the message shown, on the right line, and no other message. `go test ./internal/sema` checks this. Similar mistakes share a code: E109 is "something is missing here" and E110 is "this does not belong here".

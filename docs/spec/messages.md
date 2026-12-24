# Messages

What Muse says when something is wrong. **Version 0.1, draft:** the wording is a proposal, and the [musician test](../phase1/README.md) checks whether people understand it.

Every message below has an example in [invalid.toml](../../testdata/syntax/invalid.toml). The compiler must give the same code on the same line.

## How a message looks

```text
error E301: Measure 1 has 5 beats for the piano, but 4/4 has 4.
  song.muse, line 3

    measure 1 { C4 half  D4 half  E4 quarter }
                                  ^^^^^^^^^^ this no longer fits

  Try: Remove 1 beat, or move the last note to measure 2.
```

1. **Say what is wrong in the user's own words:** measures, beats, the piano. Never "token", "parse" or "expression".
2. **Show the place,** with the line and a mark under it.
3. **Suggest one thing to try.** If a word is misspelled, offer the closest one.
4. **One mistake, one message.** After a mistake in a measure, Muse checks the other measures normally.
5. Codes never change meaning, so people can search for them. `muse explain E301` tells more.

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
| E104 | Muse does not use the sign \|. | Give each measure its own { }. |
| E105 | Muse does not know the word "mesure". | Did you mean measure? |
| E106 | There is no note H. | Notes are A to G. The German H is B, and the German B is Bb. |
| E107 | Muse does not know the length "quater". | Did you mean quarter? |
| E108 | C12 is too high to exist. | The number after a note is the octave, 0 to 9. For a length, leave a space: C4 2. |

## Names

| Code | Message | Suggestion |
|---|---|---|
| E201 | "vi" is not known. | Add this line at the top: use Violin as vi |
| E202 | "vi" already means Violin, from line 1. | Choose another short name for Viola, such as va. |
| E203 | "q" cannot be a short name, because it means quarter. | Choose another, such as vi. |
| E204 | Muse does not know the instrument Violinn. | Did you mean Violin? |
| E205 | There is no file "patterns/missing.muse". | The place is counted from the file you are writing. |
| E206 | There is no pattern called Arpegio. | Write pattern Arpegio { }, or check the spelling. |

## Patterns

| Code | Message | Suggestion |
|---|---|---|
| E251 | The pattern Endless uses itself, so it would never end. | Use repeat 4 { } to play something several times. |
| E252 | Arpeggio needs 1 note, but was given none. | Write Arpeggio(C4). |
| E253 | Notes in a pattern need a length. | Add one for all of them: each eighth |

## Measures and lengths

| Code | Message | Suggestion |
|---|---|---|
| E301 | Measure 1 has 5 beats for the piano, but 4/4 has 4. | Remove 1 beat, or move the last note to measure 2. |
| E302 | Measure 1 has 3 beats for the piano, but 4/4 has 4. | Add 1 beat, such as rest quarter. |
| E303 | 3 notes cannot share 4 beats evenly. | Add a note, write the lengths, or write { C4 D4 E4 } whole for a triplet. |
| E304 | D4 has no length, and measure 1 is already full. | Shorten C4, or move D4 to measure 2. |
| E305 | Measure 1 comes after measure 2. | Put the measures in order. |
| E306 | The last measure of this part has 3 beats, but 4/4 has 4. | Add 1 beat, such as rest quarter. |
| E307 | Notes outside a measure need a length. | Write D5 quarter, or put the notes in measure { }. |
| E308 | These notes are not in a measure. | Write measure 1 { C4 D4 E4 F4 }. |
| E309 | "each" has no notes before it. | Write the notes first: C4 D4 E4 F4 each quarter |
| E310 | This tie leads to a different note. | A tie joins two notes of the same pitch. For a smooth change, write legato. |

## Players and lines

| Code | Message | Suggestion |
|---|---|---|
| E401 | The piano has two lines in measure 1. | Write "then" if this comes after the line above, or "also" if both sound together. |
| E402 | This line has two players, vi and vc. | Give each player their own line. |
| E403 | "then" has nothing before it. | Remove "then". |
| E404 | Who plays this? | Add instrument Piano to the composition, or start the line with a short name. |
| E405 | tempo is for everyone, so it cannot be inside a part. | Move it out of part vi. |
| E406 | Loudness for the whole measure must come before the notes. | Move ff to the first line, or write it before a note: vi. ff D5 |
| E407 | The violin plays nothing in measure 1, so there is nothing to copy. | Check the measure number. |
| E408 | The piano is still playing Long from measure 1. | Long lasts 2 measures. Start this in measure 3. |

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
| E602 | Muse has no guitar shape for the chord G#m7. | Write the notes instead: chord G#2 B3 D#4 F#4 |

## Settings and repeats

| Code | Message | Suggestion |
|---|---|---|
| E701 | A repeat needs a number of times, 1 or more. | Write repeat 2 { }. |
| E702 | There is no third time: this repeat plays 2 times. | Write repeat 3, or ending 2. |
| E703 | 4/3 is not a meter. | The second number is 1, 2, 4, 8, 16 or 32. |
| E704 | The tempo must be more than 0. | A calm piece is around 70, a lively one around 130. |
| E705 | There is no section called Bridge. | This composition has: Verse. |
| E801 | The lengths here are too complicated to calculate exactly. | Use fewer different tuplets in one line. |

E801 has no example file: it needs a very unusual line, such as twelve different unfinished tuplet sizes.

## Tested so far

The throwaway parser rejects 40 of the 48 examples. The other 8 are checks it does not have, such as misspelled instruments and a tempo of 0. One of them, `C4 quater`, showed a gap in the language rules, now closed by [rule 3 of names](meaning.md#names). The real compiler must pass all 48 in phase 2.

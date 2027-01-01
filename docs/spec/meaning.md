# Meaning

What Musica source means, exactly. [Grammar](grammar.md) says how to write it, and [messages](messages.md) lists what can go wrong. **Version 0.1, draft:** it is frozen after the [musician test](../phase1/README.md).

For whoever builds the compiler. Musicians do not need this page.

## Kinds of values

| Kind | Holds | Example |
|---|---|---|
| Pitch | Letter, sharp or flat, octave | `F#5`. F# and Gb stay different, though they sound the same |
| Length | An exact fraction of a whole note, above zero | `quarter.` is 3/8 |
| Position | An exact fraction, counted from the start of the composition | Measure 3 in 4/4 starts at 2 |
| Distance | Semitones, and how many letters it spans | `perfectFifth` is 7 semitones, 4 letters |
| Percent | 0 to 100, for `volume` and `pan` | `80%` |
| Text | Unicode | `"Süssmayr"` |

A pattern's input is a pitch, distance, length, text or a [value with a name](#values-with-a-name). The way it is used decides which one it needs.

## Pitch

1. C4 is middle C. A4 is 440 Hz. Octaves run from 0 to 9 and change at C, so B3 is just below C4.
2. **A note is exactly what is written.** The key signature never changes it: in G major, `F4` is F natural, and F sharp is `F#4`. `key` only decides how the score is printed.
3. A sharp or flat covers one note. It does not last until the end of the measure, as it does on paper.
4. `root + 7` counts semitones and picks the usual spelling for the key. `root + perfectFifth` always moves four letters: from B it gives F#, never Gb.

Rule 2 differs from printed music, so the musician test checks it.

## Length

1. `whole` is 1, and each next word is half of it. One dot multiplies by 3/2, two dots by 7/4.
2. A number counts beats. A beat is one over the lower number of the meter: in 6/8 the number `1` is an eighth.
3. `{ … } length` scales everything inside to fill the length. It can be nested.
4. Notes without a length share what is left of the measure equally. Each share must be a plain length: `whole` to `thirtysecond`. A single note that fills the rest may also be dotted. In a meter with 8 at the bottom, every share may be dotted.

## Measures

1. A measure is as long as its meter: 3/4 is three quarters.
2. Every player who has something written in a measure must fill it exactly. Other players are silent.
3. A measure without a number follows the one before it. The first is 1.
4. With `pickup quarter`, the first measure is number 0 and lasts a quarter. The last measure of the piece may then lack a quarter, as in printed music, if everyone who plays there writes lengths and ends at the same place. At the end of a repeat it must still be full.
5. A skipped number is silence for everyone in that block.
6. `meter` applies from the place where it is written until the next `meter`.
7. A pattern made of measures, or longer than one, may run into the next measures if it is alone there. It must end at the end of a measure. The piece, section, repeat or part around it lasts at least as long.

## Repeats

1. `repeat 3 { … }` plays its contents three times, one after the other. The number is 1 or more, so every piece ends.
2. `ending 2 { … }` is played only the second time. If a time has no ending of its own, it uses the closest earlier one. With `repeat 4`, `ending 1` and `ending 2`, the times 2, 3 and 4 all use ending 2.
3. Endings come last in the repeat, in order.
4. Each time starts with the loudness and tempo it had the first time.
5. In a part, only that player repeats. Repeats of different lengths may run beside each other.
6. **Measure numbers follow the printed score.** A repeat for everyone is printed once, so its measures count once: after `repeat 2 { measure 3 { … } }` comes measure 4. Musica says "measure 3, second time" when it matters.
7. A repeat inside one part cannot be printed with repeat signs while others play on, so its measures count every time: after `repeat 2 { measure 1 { … } }` in a part comes measure 3. A number inside it means the first time.

## Changes of a pattern

The same holds for notes with a name. Changes are made one after the other, from left to right.

| Write | What happens |
|---|---|
| `Motif up P5`, `Motif down 2` | Every note moves by the same distance, also away from the key |
| `Motif mirrored C4` | Upside down around C4. What was a third above is a third below: E4 becomes Ab3. Musicians call it inversion |
| `Motif reversed` | The last note comes first |
| `Motif stretched 2` | Every length is multiplied, exactly |

Lengths and marks stay with their notes. For `reversed`:

1. A `tie` or `legato` still joins the same two notes: `C4 legato D4` becomes `D4 legato C4`. A tie that leads out of the pattern then has no second note ([E310](messages.md)).
2. Loudness stays with its notes, and `cresc` and `dim` change places: `p C4 cresc D4 E4 f F4` becomes `f F4 dim E4 D4 p C4`.
3. The pedal stays with its notes too: `pedal C4 D4 pedal E4 F4` becomes `pedal F4 E4 pedal D4 C4`. If the pattern ends with `pedal up`, the reversed one does as well.
4. Notes before the first loudness word have no loudness of their own. In reversed music they follow the word that now stands before them.

## Together or in order

| Written | Meaning |
|---|---|
| Measures, repeats, sections | One after the other |
| Lines for different players in a measure | Together |
| `also` | Together with the line above, same player |
| `then` | After the line above, same player |
| Parts in one composition | Together, all from its start |
| Compositions in `main` | Together, unless `start` or `after` says otherwise |

The composition is as long as its longest part. **What stands below parts comes after them:** measures without a number, repeats, sections, `tempo`, `key`, `meter` and loudness. Only parts begin together.

## Main

1. All pieces begin together, unless `start` or `after` says otherwise. `after Song` means the closest `play Song` above, or below if there is none above. It waits for the end of the last repeat.
2. A `tempo` in `main` is for every piece. Tempo changes inside a piece are then not heard, and Musica says so (I102). With `own tempo`, a piece keeps its own.
3. Without a `tempo` in `main`, each piece keeps its own.
4. `start measure 3` counts the measures of `main`. They are those of the first piece in the list, as played: a repeat counts each time. A `meter` in `main` replaces them.
5. `for 30 seconds` counts seconds as they are heard, and plays complete times only. If not even one fits, that is a mistake (E708). With `cut`, the piece stops exactly there, also in the middle of a note.
6. `play Broken(C4) on Piano` plays a pattern as a piece.
7. A file with `main` is played as `main` says. `--piece Name` plays one piece alone.

## Loudness

See [the rules](../design/12-views-and-model.md#loudness). Without any, it is `mf`.

## Lines

The lines of a player are known by their order: the first line, then each `also`. Lines inside a pattern come after those of the measure. So the second line of one measure goes on in the second line of the next.

1. A loudness word in the top line is for all lines. In an `also` line it is for that line only. Right hand `f`, left hand `p`:

   ```musica
   composition Hands {
       instrument Piano
       measure 1 {
           f C5 D5 E5 F5
           also p C3 whole
       }
   }
   ```

2. The word that started last wins. If two start together, the one of the line itself wins. So a later `ff` in the top line is for both hands.
3. If a player goes on with fewer lines, and one of them still has its own loudness, Musica says so (I105), because that loudness may now belong to other music.
4. A `tie` joins the same pitch of the same player that begins exactly where it ends. Its own line comes first, then the others. So it does not matter if the bass moves from the third line to the second.

## Time in seconds

1. Without `tempo`, it is 120 quarter notes per minute. `tempo 90` always counts **quarter notes**, in every meter. Use `tempo quarter. = 50` to count others.
2. Where a `tempo`, `meter` or `key` counts:

   | Write | Counts |
   |---|---|
   | `at measure 5 tempo 60` | From measure 5 on |
   | `at measure 5 to 6 tempo 60` | Only in measures 5 and 6. Then what counted without it |
   | `at measure 5 to 8 tempo 90 to 60` | Slowly, over these measures. Then it stays at 60 |

   A few measures win over what goes on. Of two for a few measures, the later start wins, then the one written later. While the tempo changes slowly, no other tempo may count ([E709](messages.md)).
3. `tempo 90 to 120` changes evenly over the next measure, and `at measure 5 to 8 tempo 90 to 120` over all these measures. It is measured along the written music, not the clock. From position 0 to *L* (in quarter notes) and tempo *a* to *b*, position *q* sounds after

   `60 · L / (b − a) · ln(1 + (b − a) · q / (a · L))` seconds.
4. Seconds are calculated from the exact position each time. Lengths in seconds are never added up, because small errors would add up too. For comparison, a common shortcut ended 1,333 samples late in the [time experiment](../phase1/experiments.md#s4-exact-time).
5. Results are rounded to flicks (1/705,600,000 s). A note lasts from its rounded start to its rounded end, so joined notes never leave a gap.

### Limits

Positions and lengths use 64-bit fractions. Every calculation checks for overflow and reports [E801](messages.md); it never gives a wrong answer silently. Real music does not come close: in measure 10,000, a line with ten *different* unfinished tuplet sizes (3 to 31) still fits; one with twelve (3 to 41) is reported.

## Names

1. Order in a file does not matter: `main` can play a composition written below it.
2. Short names from `use` cover the whole file. Pattern inputs cover their pattern and win over other names.
3. **In a line, a small-letter word must be a pattern input, the name of a value or a drum of that instrument.** Anything else is an error. Without this rule, `C4 quater` would quietly play C4 and then look for a drum called "quater".
4. A pattern may use other patterns, in any order, but never itself, directly or through another.

### Values with a name

1. A value belongs to its file and never changes. `rhythm tap = 1 1 1 1` can stand above or below its uses.
2. A name stands for exactly what is written behind the `=`. The octave of a `note` without a number comes from the place of use; `notes` start in the usual octave of the instrument, like a pattern.
3. `each tap` gives the lengths to the notes without one, in order. When the rhythm ends, it starts again. A rest in it becomes a rest before the next note. Rests at its end belong to it, so they follow the last note.
4. Beats in a rhythm count in the meter of the place that uses it: `1` is a quarter in 4/4 and an eighth in 6/8.
5. If all `notes` of a value have lengths, it behaves like a pattern. If not, each note takes part in the line like any other.
6. An input of a pattern wins over a value with the same name.
7. `for Guitar` allows a Guitar, instruments made from it, and those with the same strings. For drums, the same drums count.
8. From another file, a value needs that file's short name, `te.tap`, or `use tap from "file"`.

## Not decided yet

| Question | Decided by |
|---|---|
| Is one beat in 6/8 an eighth (as now) or a dotted quarter? | Musician test |
| Does `F4` in G major stay F natural (as now)? | Musician test |
| Do people understand notes that share a measure? | Musician test |

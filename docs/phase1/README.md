# The musician test

For the person who runs the test. It answers the question everything else depends on: **can musicians read and write Musica?**

**Status:** ready, not run yet. It needs 5 to 8 musicians.

## Before

1. Find 5 to 8 musicians. Mix instruments, ages and experience. At most two of them should write computer programs.
2. Print [test-pack.html](test-pack.html) once for each person: open it in a browser and print on A4, **on one side only**: some sheets show answers to others. It is 12 pages.
3. Give each person a number, and never write down names.
4. Write on sheet 3 which card comes first, so that no card always has the advantage:

| Person | 1, 4, 7 | 2, 5, 8 | 3, 6 |
|---|---|---|---|
| Order | A, B, C | B, C, A | C, A, B |

5. Write on sheet 4 which way comes first: way 1 for people with odd numbers, way 2 for even numbers.

## During

- One person at a time, about an hour.
- Hand out one sheet at a time. Give the guide (sheet 2) only after sheet 1.
- **Do not explain and do not help.** If someone asks, say: "What would you expect?" Write the question down; it is a result.
- After two minutes stuck on one thing, say "let's go on" and mark it as not finished.
- Write down the start and end time of sheet 7.
- On sheet 3, watch for people who read `1` as a whole note. Some music programs mean that by `1`.
- Do not defend the language. Friends are kind, so count finished tasks, not compliments.

## Answers

| Sheet | Answers |
|---|---|
| 1 | 1. Violin and cello. 2. A half note, two beats. 3. Together. 4. Rests. 5. A quarter. 6. G2 and D3 together, for the whole measure. 7. Four |
| 3 | A: dotted quarter, eighth, half. B: half, dotted quarter, eighth. C: eighth, dotted quarter, half |
| 4 | Way 1: E3. Way 2: D3 |
| 5 | No right answers. Musica now does this: 1. F. 2. F |
| 6 | Length: the last note of measure 2 is `D5 quarter`. Note: the last note of measure 3 is `F4` |
| 8 | No right answers. Musica now does this: 1. A quarter. 2. An eighth. 3. Both players, measure 5 only. 4. Any of the three suggestions |

### Sheet 7

Other lengths and layouts are fine, if the music is the same.

```musica
use Violin as vi
use Cello as vc

composition "Evening Walk" {
    tempo 96
    meter 4/4
    key G major

    p

    measure 1 {
        vi.D5 quarter  B4 quarter  G4 half
        vc.G2 whole
    }
    measure 2 {
        vi.A4 quarter.  B4 eighth  C5 half
        vc.D3 whole
    }
    measure 3 {
        vi.B4 D5 G5 D5
        vc.G2 half  B2 half
    }
    measure 4 {
        vi.E5 half  rest quarter  D5 quarter
        vc.C3 whole
    }
    measure 5 {
        vi.C5 B4 A4 G4 each eighth  F#4 half
        vc.A2 half  D3 half
    }
    measure 6 {
        vi.G4 quarter.  A4 eighth  B4 half
        vc.E3 whole
    }
    measure 7 {
        vi.A4 quarter  A4 quarter  F#4 half
        vc.D3 D3 D3 D3
    }
    measure 8 {
        vi.G4 whole
        vc.chord G2 D3 whole
    }
}
```

## Scoring

Fill in one row for each person.

| Person | Sheet 1, of 7 | Sheet 3, of 3 | Sheet 4, of 2 | Sheet 6: length found | Sheet 6: note found | Sheet 7: correct measures, of 8 | Sheet 7: F4 for F#4 | Minutes |
|---|---|---|---|---|---|---|---|---|
| 1 | | | | | | | | |

A measure on sheet 7 is correct if both instruments have the right notes and lengths. Small slips, such as a missing `}`, do not count against it, but write them down. **Count F4 in place of F#4 separately:** it shows whether people expect the key signature to change notes.

The two mistakes on sheet 6 are different. The wrong length can be found by counting, and the wrong note only by reading the sheet music, so score them apart.

| Result | Needed |
|---|---|
| **Reads** | At least 10 of 12 on sheets 1, 3 and 4 together |
| **Writes** | At least 7 of 8 correct measures, with only the guide |
| **The test passes** | At least 80% of people read, and more than half write |

80% means 4 of 5, 5 of 6, 6 of 7 or 7 of 8 people.

## After

1. If it passes, freeze version 0.1 of the [grammar](../spec/grammar.md), [meaning](../spec/meaning.md) and [messages](../spec/messages.md).
2. If not, change what confused people and test again, with new people. If a second round fails, reconsider the product.
3. Decide each open question below, and record it in [decisions](../design/07-decisions.md).

| Question | Sheet | Change Musica if |
|---|---|---|
| Words, letters or beats? | 3 | One is clearly disliked: remove it from the guide, not from the language |
| By measure or by part? | 4 | Most prefer parts: use parts in the first examples |
| Does the key change notes? | 5, 7 | Half or more expect F sharp: **warn** when a note does not fit the key |
| Do sharps last for the measure? | 5 | The same warning covers it |
| One beat in 6/8 | 8 | Most say dotted quarter: allow only words and letters in 6/8, 9/8 and 12/8 |
| Notes that share a measure | 1, 8 | More than one in five get it wrong: always require a length |
| Loudness for one measure | 8 | Most expect it to continue: make it continue |

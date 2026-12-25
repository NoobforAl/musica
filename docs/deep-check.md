# Deep Check

`musica check` tells whether a piece is written correctly. `musica lint` tells whether people can play it. The deep check looks at how the music is *built*: harmony, melody, rhythm, structure, tension and coherence.

```sh
musica check song.muse --deep
musica check song.muse --deep --style jazz
musica check song.muse --deep --verbose       # every measurement, and the tension of each measure
musica check song.muse --deep --json          # for other programs; --format json means the same
```

It has two parts: the written music, and [the finished sound](#the-finished-sound). It never changes the piece, and it needs no internet. The same piece always gives the same result.

In VS Code, run **Musica: Deep Check** and choose a style. The findings are underlined in the text. Below the paper you see the ratings, the tension of each measure as a curve, and the list of findings. Click a measure or a finding to go there. After a change in the music, Musica says that the result is an old one, until you check again. The finished sound can be checked only with the command `musica check --sound`.

## What it tells, and what it does not

- It tells what is **usual** and what is **unusual** for a style. It does not tell whether music is good. Great music is often unusual.
- Each finding says what it is:

| Kind | Meaning | Example |
|---|---|---|
| Fact | Anybody can see it in the notes | "Measures 1 to 4 come again" |
| Observation | A named rule of music finds it | "Violin I and Violin II move in parallel fifths" |
| Interpretation | Others can hear it in another way | "The tension is highest here" |

- Findings are notes, not mistakes. `musica explain M101` tells more about one.
- `allow M101 "on purpose"` before a measure accepts a finding. It then does not lower a rating either.
- At most five findings of the same kind are shown. The last one says how many more there are.

## The six ratings

Each subject gets a number from 0 to 100, or "not enough music to say". There is no total, on purpose.

A rating is made of measurements. Each has a usual range for the style. Inside the range it counts fully. Outside, it falls evenly to 0. The rating is the mean, with the weights below.

| Measurement | What is measured | Usual range, general style | Weight |
|---|---|---|---|
| `harmony.chords` | Share of the sound that belongs to a chord | 0.88 to 1 | 1 |
| `harmony.dissonance` | How much the notes rub, 0 to 1 | 0 to 0.14 | 1 |
| `harmony.motion` | Chords in a measure | 0.4 to 4 | 0.5 |
| `harmony.key` | Share of the notes that belong to the key | 0.85 to 1 | 1 |
| `harmony.loose` | Dissonances that come and go by leap, in 100 notes | 0 to 0.6 | 1 |
| `harmony.parallels` | Parallel fifths and octaves, in 100 notes | 0 to 0.2 | 0; 1 in classical and baroque |
| `melody.reach` | Semitones from the lowest to the highest note, without the outermost 5% | 6 to 29 | 0.5 |
| `melody.steps` | Share of the moves that are steps | 0.4 to 0.82 | 2 |
| `melody.tones` | Variety of the notes, in bits | 1.9 to 4.6 | 0.5 |
| `melody.turning` | How often the direction changes | 0.35 to 0.6 | 1 |
| `melody.leaps` | Large leaps in a row, and wide leaps that are not balanced, in 100 notes | 0 to 1.3 | 1 |
| `rhythm.variety` | Variety of the lengths, in bits | 0.8 to 2.7 | 1 |
| `rhythm.syncopation` | How strongly the accents fall between the beats | 0 to 0.2 | 1 |
| `rhythm.density` | How many notes start in a second | 1 to 7.2 | 0.5 |
| `rhythm.flow` | How much the number of notes changes from measure to measure | 0 to 1 | 0.5 |
| `structure.return` | Share of the measures that are much like an earlier one | 0.1 to 0.76 | 1 |
| `structure.passages` | Share of the measures in a passage much like an earlier one | 0.05 to 0.7 | 1 |
| `structure.endings` | Share of the phrases that end with a cadence | 0.28 to 1 | 1 |
| `tension.spread` | Distance between calm and tense measures | 0.16 to 0.4 | 1 |
| `tension.release` | How far the tension falls from its highest place to the end | 0.1 to 0.46 | 1 |
| `tension.arc` | How evenly the tension moves from measure to measure | 0.35 to 1 | 2 |
| `coherence.ideas` | Share of the melody notes in ideas that come back | 0.25 to 0.9 | 2 |
| `coherence.balance` | How much each measure is like the nearest earlier one | 0.66 to 0.95 | 1 |

"Variety in bits" is the entropy: 0 if all are equal, 1 for two kinds that are equally common.

**The least amount of music:** harmony needs 12 notes and 3 chords; melody 8 notes in a melody; rhythm 16 notes; structure 8 measures; coherence 8 measures and 16 notes in a melody; tension 32 measures. With fewer, Musica gives no number.

## Styles

| Style | What is different |
|---|---|
| `general` | Parallel fifths and crossing voices are not mentioned |
| `classical` | Clear keys, few dissonances; parallels and crossing count |
| `baroque` | More chords in a measure, more ideas that return; parallels and crossing count |
| `romantic` | More dissonance, wider melodies |
| `jazz` | Dissonance and accents between the beats are normal |
| `contemporary` | No key is expected |
| `minimalist` | Much repetition and few notes are normal |
| `experimental` | Hardly anything is expected |

In `muse.toml`:

```toml
[deep]
style = "jazz"

[deep.weights]              # 1 is usual, 0 leaves a measurement out, 10 is the most
harmony.dissonance = 0.5

[lint.severity]
M204 = "off"                # or "warning", or "error"
```

With `"error"`, `musica check --deep` ends with exit code 1.

## Each instrument in its own way

| Instrument | What is different |
|---|---|
| Drums | Only rhythm and structure. No key, chords or melody |
| Guitar, bass guitar | Parallel fifths are normal, such as power chords |
| Singers | A leap is large from a minor sixth. Punctuation in the text, and rests, end a phrase |
| Piano, organ, harp, marimba | A leap is large from more than an octave |
| Others | A leap is large from a major sixth |
| Winds and brass | A rest to breathe ends a phrase |
| An instrument that plays along with another | Its octaves are doubling, not parallels |

First, Musica finds out what each line does: melody, chords, bass, held notes, middle voice or drums. Melody is judged only where there is a melody.

## All findings

| Code | About | Kind |
|---|---|---|
| M101 | A dissonance comes and goes by leap | Observation |
| M102 | The music moves to another key | Interpretation |
| M103 | Two parts move in parallel fifths or octaves | Observation |
| M104 | A high voice is below a lower one | Observation |
| M105 | The chord stays the same for a long time | Observation |
| M106 | The end does not come to rest | Interpretation |
| M107 | The notes fit another key better than the written one | Interpretation |
| M201 | Large leaps follow each other | Observation |
| M202 | A wide leap is not balanced | Observation |
| M203 | The melody uses only a few notes | Observation |
| M204 | An idea comes back | Fact |
| M301 | Everybody keeps the same rhythm for long | Observation |
| M302 | Three against two | Fact |
| M303 | The accents fall between the beats | Observation |
| M304 | The number of notes changes suddenly | Observation |
| M401 | A passage returns | Fact |
| M402 | A new part seems to begin | Interpretation |
| M501 | The tension is highest here | Interpretation |
| M502 | The tension hardly changes | Interpretation |
| M601 | A section has little in common with the others | Interpretation |

## How it works

The piece is read as it is written, without playing repeats. All places and lengths are exact fractions.

**Chords.** The time is cut wherever a note starts or ends. For every possible group of slices, Musica compares the notes with twelve chord shapes, and takes the best division of the whole piece (after Pardo and Birmingham, 2002). Each slice gives a point for notes in the chord and takes one for the others, but counts at most as a quarter note. These cost something: a missing chord note (0.4), a new chord (0.1), a change inside a beat (0.3), a bass that is not the root (0.05), and rare shapes (0.1 to 1.05). The written names decide between chords with the same keys, such as G# B D F and B D F Ab. A melody alone gets no chords.

**Key.** The notes are compared with what listeners found usual in each key (Krumhansl and Kessler, 1982). The written key counts first. A change of key must be worth its cost (0.3), so one strange chord is no modulation, and four measures are needed to mention it.

**Dissonance.** Two different notes rub by their distance: a semitone 1, a major seventh 0.8, a tritone 0.6, a whole tone 0.5, a minor seventh 0.4, a fourth 0.1. The mean of all pairs counts. These numbers are our judgement. Each note outside the chord is named: passing, neighbour, suspension, anticipation and so on. Only one without a step before or after it is mentioned.

**Cadences.** They are looked for at the ends of phrases: to the home chord from the fifth (full) or from the fourth (plagal), on the fifth (half), and to the sixth (deceptive).

**Phrases.** They end where steps, lengths and rests change most (Cambouropoulos, 2001; weights 0.25, 0.5 and 0.25).

**Ideas.** Groups of 4 to 12 notes with the same steps and the same proportions of lengths. The groups that cover the most notes come first, at most four. Then the same idea is looked for upside down, backwards, in another rhythm, and with one note changed.

**Rhythm.** A note is syncopated if it lasts over a stronger place than the one where it starts (Longuet-Higgins and Lee, 1984).

**Structure.** Every measure is compared with every other: notes 0.4, places where notes start 0.4, chords 0.2. For a melody alone it is half notes, half rhythm. If the piece has no sections, borders are placed where both sides differ by 30% or more over four measures (Foote, 2000).

**Tension.** For each measure, from 0 to 1:

| Part | How | Weight |
|---|---|---|
| Dissonance | As above, doubled, at most 1 | 0.2 |
| Key | Half: notes outside the key. Half: distance of the chord on the circle of fifths | 0.1 |
| Height | Of the highest note, in the range of the piece | 0.2 |
| Density | 1 − e^(−notes in a second / 6) | 0.2 |
| Loudness | As written, `ppp` 0 to `fff` 1. `cresc` and `dim` move evenly | 0.25 |
| Chords | Changes in the measure, divided by 4, at most 1 | 0.05 |

A cadence takes away 0.15 (full), 0.1 (plagal) or 0.05 (half). Some styles have other weights. This is a formula, not a measurement of feelings.

## Does it work?

Measured on 2026-12-25 with 485 real scores that come with music21. They were used on one computer only and are not part of Musica.

**Real music against spoiled music.** Each piece was spoiled in four ways. A useful rating must fall. The table shows the middle rating, general style:

| Subject | Real | Notes mixed | Measures mixed | Lengths mixed | Wrong notes |
|---|---|---|---|---|---|
| Harmony | 100 | 59 | **100** | 83 | 29 |
| Melody | 100 | 71 | **100** | **100** | **100** |
| Rhythm | 100 | **100** | **100** | 67 | **100** |
| Structure | 100 | 72 | 98 | 76 | 42 |
| Tension | 100 | 93 | 68 | **100** | **100** |
| Coherence | 100 | 53 | **100** | 98 | 61 |

Bold means: the rating does not notice it. Some of that is right, because mixed notes keep their rhythm. Some is a real weakness:

- **When whole measures change places, only tension notices it clearly.** Each measure is still fine in itself. Musica hardly judges whether measures follow each other well.
- **Melody does not notice notes that are wrong by one or two semitones** in the general style. Harmony does.
- **Tension is the weakest rating.** In pieces of fewer than 32 measures it could not tell real from mixed music, so it gives no number there. In baroque music it hardly works: real 64, lengths mixed 99. Baroque scores have few loudness words, and the tension moves less evenly.

**Be careful with these numbers.** 416 of the 485 pieces are chorales by Bach. The usual ranges come from the middle 80% of the same scores, so real music does well by design. Only the difference to the spoiled music says something. Measurements that showed no difference were removed.

**Chords and keys against musicians.** Musicians wrote down the chords of 20 chorales by Bach. In 12 of them, the score was the same version:

| Question | Agreement |
|---|---|
| Root of the chord, 696 places | 93% |
| Key of the piece | 10 of 12 |
| Key at each place | 64% |

The costs of the chord search were chosen with these 12 chorales, so expect less in other music. Musicians change the key more often than Musica, sometimes for three chords. So a missing M102 does not mean that the key stays the same.

**Speed**, on one PC: 10,000 notes in 0.11 seconds, 100,000 in 1.2 seconds.

## The finished sound

```sh
musica check song.muse --sound
musica check song.muse --sound --verbose     # how well each player is heard
```

Musica plays the piece without speakers, each player apart, and listens to the result. It works together with `--deep` too. It downloads nothing: if recorded instruments are missing, it judges the built-in sounds and says so.

| Code | About | When |
|---|---|---|
| S101 | The piece is very loud, or very quiet | The loudest moments were turned down by 3 dB or more, or the piece is above −9 or below −30 LUFS |
| S102 | One player can hardly be heard | For 2 seconds or more, the others cover 90% of the player's sound in most of the time |
| S103 | Much sound of several players is between 100 and 300 Hz | For 2 seconds or more it is 75% of all sound, and at least two players each give a fifth of it |
| S104 | One side is much louder | 3 dB in the whole piece, or 6 dB for 8 seconds |
| S105 | Sound disappears on one loudspeaker | A player gets softer by 6 dB or more, for 2 seconds or more |

**Who covers whom.** The sound is divided into the 24 bands of the ear (Zwicker, 1961). A loud sound also covers the bands beside its own (Schroeder, Atal and Hall, 1979). A player is covered in a band if it is 10 dB softer than that. Only moments in which the player has notes count. A player who plays the same notes as another, in any octave, doubles it and is not mentioned.

**Does it work?** Made-up sounds with known answers are all judged correctly, and so are pieces with deliberate problems. The 18 examples give no finding. The limits in the table are our own judgement, and nobody has compared them with what listeners say.

The sound of all players together may take 2 GB on the disk for a short time. That is about 13 minutes for ten players. For longer pieces, Musica gives no result.

## Limits

- The ranges for jazz, contemporary, minimalist and experimental music are our judgement. No scores were measured. Musicians must [check them](open-checks.md).
- Chords with a ninth or more are named by their inner chord.
- Each piece is judged alone, also when `main` plays several together.
- Up to 200,000 notes are read, and the first 2,000 measures are compared with each other. Musica says when it stops there. If more than 3,000,000 tones sound together, counted for each slice, it gives no result.
- Words of songs are used only for the ends of phrases.

## Sources

- E. Cambouropoulos: The Local Boundary Detection Model, 2001
- J. Foote: Automatic Audio Segmentation Using a Measure of Audio Novelty, 2000
- C. Krumhansl, E. Kessler: Tracing the Dynamic Changes in Perceived Tonal Organization, 1982
- M. Schroeder, B. Atal, J. Hall: Optimizing Digital Speech Coders by Exploiting Masking Properties of the Human Ear, 1979
- E. Zwicker: Subdivision of the Audible Frequency Range into Critical Bands, 1961
- C. Longuet-Higgins, C. Lee: The Rhythmic Interpretation of Monophonic Music, 1984
- B. Pardo, W. Birmingham: Algorithmic Analysis of Tonal Music, 2002

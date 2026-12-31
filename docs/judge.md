# Can the judge be trusted?

`musica compare` can ask a model what it thinks of two sounds. This page says how well that works. The model is [Audiobox Aesthetics](https://huggingface.co/OpenVoiceOS-Model-Exports/audiobox-aesthetics-onnx) by Meta. Nobody has proven that it can judge the sound of instruments, so we tested it.

**The test.** Musica played its 18 examples. The loudest 20 seconds of each were spoiled on purpose, in a mild and in a strong way. All versions were equally loud. A scale is right if the clean version gets the higher score; the same score counts as wrong. The rule stood before the first run: a scale that is right in fewer than 80% of the pairs is not shown.

| Spoiled by | Enjoyment | Usefulness | Complexity | Quality |
|---|---|---|---|---|
| Hiss, 35 dB below the music | 14 of 18 | 16 of 18 | 5 of 18 | 17 of 18 |
| Hiss, 20 dB below | 17 of 18 | 18 of 18 | 5 of 18 | 18 of 18 |
| Pitch of the loudest player wavers by 25 cents | 5 of 18 | 7 of 18 | 8 of 18 | 7 of 18 |
| By 60 cents | 4 of 18 | 6 of 18 | 9 of 18 | 7 of 18 |
| Waves cut off, 9 dB too loud | 13 of 18 | 14 of 18 | 8 of 18 | 15 of 18 |
| 18 dB too loud | 18 of 18 | 18 of 18 | 12 of 18 | 18 of 18 |
| Dull: little above 3,000 Hz | 10 of 18 | 12 of 18 | 14 of 18 | 17 of 18 |
| Little above 1,200 Hz | 14 of 18 | 15 of 18 | 16 of 18 | 18 of 18 |
| **Together** | **66%** | **74%** | **53%** | **81%** |
| Ten clicks, not part of the rule | 11 of 18 | 16 of 18 | 0 of 18 | 12 of 18 |

**What follows.**

- Only quality is shown, as "Clean recording". It passed narrowly. With the clicks it would have 79.6%.
- It hears hiss, distortion and dull sound: 103 of 108 pairs. It does **not** hear wrong tuning: 14 of 36, no better than guessing.
- Wrong tuning alone moved the score by up to 0.15, up or down. So a difference below 0.2 says nothing.
- The test is about damage. It does not show that a higher score means a more beautiful sound.

**The plain measurements**, on the same sounds:

| Damage | Noticed |
|---|---|
| Ten clicks: at least five are found | 17 of 18, and none in the clean versions |
| Mild and strong dullness: brightness falls by a tenth | 15 and 18 of 18 |
| Mild and strong hiss: steady noise rises by 3 dB | 9 and 16 of 18. Mild hiss is hidden by music without pauses |

To repeat it: `python -I tools/judge_check.py`. The file says what it needs.

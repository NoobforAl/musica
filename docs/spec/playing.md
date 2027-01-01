# Playing

How Musica turns written music into sound. Without the word `feel`, it plays like a careful but plain player: exactly what is written, with no expression of its own.

## Loudness

| Word | `ppp` | `pp` | `p` | `mp` | `mf` | `f` | `ff` | `fff` |
|---|---|---|---|---|---|---|---|---|
| Strength, 1 to 127 | 20 | 34 | 48 | 62 | 76 | 92 | 108 | 122 |

- `cresc` and `dim` change evenly until the next loudness word, or until the next `cresc` or `dim`.
- `cresc` and then `dim` is a swell: the second begins where the first one ended. The same word again only continues.
- If that word does not fit, such as `cresc` followed by a softer word, or if there is none, the change is 30 steps.
- In `cresc C4 f p D4`, it leads to `f`, the first word that fits.
- Without any word, the music is `mf`.

## How long a note sounds

| Written | Sounds for |
|---|---|
| No mark | 95% of its length, so that two equal notes are heard as two |
| A sung syllable | All but a 1/32 note, and at least 5/6 of its length, so that the next syllable is heard. Notes of one syllable are joined |
| `staccato`, `muted` | Half |
| `tenuto`, `legato` | All of it |

## Pedal

- `pedal` goes down just before the next note, and `pedal up` goes up at its place. `pedal` while it is down goes up and down again at once.
- While it is down, a note goes on after its key is let go, until the pedal goes up or the same key is struck again.
- A key that is still held when the pedal goes up, or up and down again, keeps its note for its full length.
- A key that is let go exactly when the pedal changes belongs to the old harmony: its note ends there.
- Without `pedal up`, it stays down until the end of the piece. At a repeat it stays as it is.
- It works on `Piano`, `UprightPiano`, `ElectricPiano`, `Celesta` and `Vibraphone`, and on instruments made like them. Others ignore the word, and `musica lint` warns (P209).
- On `Piano` and `UprightPiano`, the strings that nobody plays hum along softly while it is down. `Piano` also has the noise of the pedal itself, if its new recordings are there: `musica sounds get Piano`.
- For this, the foot comes 0.1 seconds before the note, as a pianist does it. Where the pedal changes, it comes down again 0.1 seconds after the new note, so that the old harmony is gone.

## Other words

| Word | Effect |
|---|---|
| `accent` | 16 steps stronger |
| `muted` | 16 steps softer, and short |
| `tremolo` | Repeated in sixteenths, or a recording of a real tremolo if there is one |
| `trill` | Changes with the next note of the key, in thirty-seconds |
| `strum` | Each string a 1/128 note after the one before, taking at most half the chord |
| `tie` | One long note |
| `pizzicato` | Uses plucked recordings if there are any; otherwise no effect |
| A word that the instrument does not have, such as `pizzicato` on a piano or `strum` on a violin | Ignored in the sound and in the score. `musica lint` warns (P209). On a violin, `pizzicato strum` works |
| `bowed`, `hold` | No effect on the sound yet; planned for phases 5 and 10 |

## Feel

Two words in a composition change how it is played. `musica play --feel exact`, `natural` or `swing` chooses for one time.

**`feel natural`** plays like a careful person:

| What | How much | Real pianists |
|---|---|---|
| Keyboards: the melody is louder than the other notes | 10 steps | 10 steps; in 1003 of 1028 performances it is louder |
| Higher notes are louder than the notes around them | 1 step for 2 semitones, at most 8 | The same; in 1034 of 1036 performances |
| Keyboards: the melody comes first | 6 ms | 5 ms; in 909 of 1028 performances |
| Slower into the last note | The last three beats at 97, 90 and 78% of the tempo | The last beat at 70%; slower in 210 of 234 pieces |
| Slower in the beat before a long note or a silence | 95% | 93 to 97%; in 3 of 4 pieces |
| Nothing is exactly together | Up to 20 ms, and 3 steps of loudness | |

- The melody is the highest note, unless a higher one still sounds.
- With drums, or together with `feel swing`, the tempo stays steady.
- If silences or long notes come all the time, they are a rhythm, and the tempo stays steady too.
- What the composer writes wins: a gradual tempo is not changed, and a tempo in the last four measures replaces the slower end.
- In `main`, the tempo moves only if `main` has no tempo and every piece in it has `feel natural`. So pieces stay together.
- Nothing is left to chance. The same file always gives the same sound.

**`feel swing`** plays the second eighth of each beat where the last note of a triplet would come: long, short. Beats in which anyone has sixteenths stay straight, and so do triplets and meters such as 6/8. The page shows "Swing".

The numbers were measured on 2026-12-24 in the [ASAP](https://github.com/fosfrancesco/asap-dataset) performances, from Bach to Prokofiev. Only these results are used here, not the data. As a check with other data, Musica was compared with 22 pianists playing four pieces ([Vienna 4x22](https://github.com/CPJKU/vienna4x22), CC BY 4.0). The loudness of the notes became more like theirs in all four: from 0.05, 0.09, 0.25 and 0.60 (as written) to 0.23, 0.23, 0.70 and 0.71, where 1 is the same.

**Tried and left out:** a slower end for every fourth measure. It fits those four pieces very well, but not the 234 others.

## Details

- Tempo changes are exact. In MIDI, a gradual change becomes 16 small steps that take the same time.
- If a key is played again while it still sounds, the first note ends there. If both hands play the same key at once, it is one note.
- The strings of a chord are strummed in the order they are written.
- `volume 50%` halves the size of the sound wave. `pan` keeps the strength of a sound the same while moving it.
- To leave room for many players, the whole piece is played at 2.5 divided by the square root of the number of players. With `main`, it is the most players at the same time. Each layer of an instrument counts as a player. `--volume` changes this.
- Starting in the middle, such as `--from "bar 12"`, leaves out notes that began before.
- Percussion other than the drum kit has no own sounds yet, and sounds like a stick.
- Recorded singers are a choir, not one person. They sing the vowels of the words (ah, eh, ee, oh, oo) but no consonants yet.

## The room

Players sit in a room with a soft echo. One to four players get a small room, and more get a hall. `room church` in a composition or in `main` chooses another one: `none`, `small`, `hall` or `church`. `--room` does the same for one time. MIDI files have no room.

If `main` has no room, each piece keeps its own.

## Mixing

| Word | What it does | Exactly |
|---|---|---|
| `volume 50%` | How loud a player or a piece is | Half the size of the wave |
| `pan left 30%` | The side it comes from | The strength stays the same |
| `room 150%` | More of the room, or less: 0% to 300% | The size of the echo |
| `room church` | A room of their own | |
| `bass`, `middle`, `treble` | The tone, `up` or `down` | Below 200 Hz, around 1000 Hz, above 4000 Hz; 100% is 12 dB |
| `even 40%` | Loud and soft notes closer together | At 100%, three quarters of the difference goes; at most 12 dB |

These stand after `use Violin as vi`, or in `play` for a whole piece. In `play` they are added to those of each player.

**Effects** stand in `effects { }`, after `use Violin as vi`, in `play` for a whole piece, or in `main` for everything. They work in the order in which they are written, on the whole player: a compressor hears all layers and techniques together. Bass, middle, treble and `even` come before them; fades, the volume, the side and the room come after them. The limiter is always last.

- `delay eighth` follows the tempo. When the tempo changes slowly, the echo changes at the start of each measure.
- The music ends when the last echo is gone, but at most a minute after the last note.
- A piece without effects sounds exactly as if there were none in Musica.
- A [plugin](../expert-sound.md#plugins-from-other-people) that needs time to work gets the music earlier, so it is never late.

**While the music plays,** `volume` and `pan` can change:

| Written in a composition | Meaning |
|---|---|
| `vi. volume 40%` | The violin, from here on |
| `volume 40%` | Everyone, from here on |
| `at measure 5 vi. pan left 30%` | From measure 5 on |
| `at measure 5 to 8 vi. volume 40%` | Only in these measures |
| `at measure 5 to 8 vi. volume 40% to 90%` | Slowly, over these measures. Then it stays at 90% |

- A new volume of a player replaces the one from `use`. A volume for everyone is multiplied with it.
- After `at measure` it is the same for everything else: `at measure 5 to 8 vi. lowpass 300 Hz to 4000 Hz`, `vi. delay feedback 60%`, `vi. bass down 30%`, `vi. room 200%`. The player needs the effect in `use` already. Frequencies move by the same number of octaves in the same time, which sounds even. Only the time of a `delay` stays.
- If a player has two effects of a kind, a name tells them apart: `lowpass 300 Hz as sweep`, then `vi. sweep 4000 Hz`.
- A repeat plays the changes again, as they stand in the measures.
- `volume` is the hand of the sound engineer. For how strongly people play there are `p`, `f`, `cresc` and `dim`: a soft trumpet sounds different, not only less loud.
- `fade in 3 seconds` and `fade out 5 seconds` in a composition or in `main` are for everything in it.

**Sound files:** `play "sounds/rain.ogg"` in `main` plays a recording: `.wav`, `.flac`, `.mp3`, `.ogg`, `.opus` or `.m4a`, from the folder of the piece, and all together at most 20 minutes long. It takes the same options as a piece, apart from measures and tempo. It is as loud as it was recorded, and has no echo unless you write `room`.

## Loud enough, not too loud

- Nothing is ever distorted. Where the music would be too loud, Musica turns it down for a moment, and stays 1 dB below the limit. From 3 dB on it says so.
- `musica loudness song.muse` tells how loud the piece and each player are, and where the loudest place is.
- `musica render song.muse --loudness streaming` makes the file as loud as music on Spotify or YouTube, −14 LUFS. A number such as `-16` works too. The result is within 0.1.
- `musica render song.muse --players` also writes one `.wav` for each player, for other music programs. Played together, these files are exactly the whole piece.

LUFS is the usual measure for how loud people hear music (ITU-R BS.1770, EBU R 128).

## Two versions of a sound

`musica compare before.wav after.wav` measures two sound files and shows the difference. It helps when you change a sound and want to know what really changed. It never says which one is better.

| Line | What it means |
|---|---|
| Loudness, highest wave | As the files are. Everything below is measured after both were made equally loud |
| Clicks | Sudden jumps in the sound. Jumps that come again within 50 ms are not counted, because low notes of a synthesizer are made of them |
| Steady noise | Hiss above 750 Hz that never stops, next to the music. Hum and whistles are not counted. Full music without pauses counts too, so only the difference between two versions says something. `-` if the sound is shorter than a second |
| Brightness | The middle of all frequencies |
| Width | 0 is the same on both sides |

A model can also judge both files: [Audiobox Aesthetics](https://huggingface.co/OpenVoiceOS-Model-Exports/audiobox-aesthetics-onnx) by Meta, CC BY 4.0. Musica does not contain it. `musica models get judge` downloads it once (416 MB); if that is stopped, the same command goes on. Afterwards it needs no internet. It hears 10 seconds at a time, in mono, and nothing above 8,000 Hz. Musica shows only one of its four scales, how clean the recording is, because the others [failed our test](../judge.md). It does not notice wrong tuning. So it is only a hint: your ears decide.

| Command | What it does |
|---|---|
| `musica compare before.wav after.wav` | Shows what is different. `--json` writes it for other programs |
| `musica models` | Lists the models, their authors and licences, and what is on this computer |
| `musica models get judge` | Downloads the model, or checks the one that is here and repairs it |
| `musica models remove judge` | Deletes it |

The models are in the [folder for downloads](#where-downloads-are).

## Pieces together

`main` never changes a piece. The rules for time are in [meaning](meaning.md#main).

- `volume` and `pan` in `play` are added to those of each player.
- `fade in 3 seconds` grows evenly from silence. Two fades that do not both fit share the time.
- In MIDI, a fade or a change of volume is controller 11 (expression), and a change of side is controller 10. Tone, `even`, rooms and sound files are not in MIDI.

## Recorded sounds

`musica sounds` lists the recorded instruments. Musica uses them when they have been downloaded, and simple built-in sounds otherwise. `musica sounds get song.muse` downloads only what that piece needs. `--simple` always uses the built-in ones.

- Each instrument has a held sound. Some have more ways to play:

| Players | Own recordings for |
|---|---|
| Violin, violins, viola, cello, contrabass | `staccato`, `pizzicato`, `tremolo` |
| Flute, oboe, clarinet, bassoon, horn, trumpet, trombone, tuba | `staccato` |
| Timpani | `tremolo` (a roll) |
| Singers | Five vowels |

- Notes that sound for less than 0.18 seconds use the `staccato` recordings too, unless they are `legato` or `tenuto`. The held recordings are too slow for them.
- `Violins`, `Viola` and `Cello` are recordings of several players. `Violin` and `Contrabass` are one player.
- `MezzoSoprano` uses the alto recordings, and `Baritone` the bass ones.
- Music made with the recorded singers, saxophones or the piano must name who recorded them (CC BY). `musica sounds credits` shows the text.
- Held notes last as long as you write: Musica repeats the steady part of the recording. Instruments that fade by themselves, such as a piano or a guitar, still fade.
- The banjo has recordings up to A#4. Its higher notes are made from them.
- The piano also has a large version with 16 strengths of touch in place of 5: `musica sounds get Piano --large`. Musica uses it as soon as all of it is there.
- When a key of the piano goes up, you hear the strings ring on for a moment, and a small noise of the key. Who downloaded the piano before 2027 keeps the old sound until `musica sounds get Piano` (20 MB).

| Command | What it does |
|---|---|
| `musica sounds` | Lists the recorded instruments, and what is still to download |
| `musica sounds get song.muse` | Downloads only what a piece needs |
| `musica sounds get Violin Cello`, `get all` | Downloads whole instruments. If it is stopped, the same command goes on |
| `musica sounds update` | Checks every file, repairs damaged ones, and brings what is new for the instruments that you wanted |
| `musica sounds remove Violin` | Deletes an instrument from this computer |
| `musica sounds remove unused` | Deletes files of older versions, after asking you |

### Where downloads are

Musica keeps what it downloads in one folder for all your projects: `musica` in your home folder, such as `C:\Users\Anna\musica` or `/home/anna/musica`.

| Folder | What is in it | Another place for it |
|---|---|---|
| `sounds` | Recorded instruments | `MUSICA_SOUNDS` |
| `models` | Models | `MUSICA_MODELS` |
| `packages` | [Packages](../packages.md), as they were downloaded | `MUSICA_PACKAGES` |

To move all of it, for example to another disk, set `MUSICA_HOME=D:\musica` and move the folder there. You can delete any part; Musica downloads it again when you ask for it. Keep your own files in another place.

Older versions used the folder for caches: `AppData\Local\musica` or `muse`, and `~/.cache` on Linux. What is there still works. To move it, close Musica and VS Code, and move the folders `sounds` and `models` into the new one.

`musica play` and `musica render` offer to download what a piece needs. They only ask in a terminal, and never download without a yes. An update brings the recordings that belong to your version of Musica; newer ones come with a newer Musica.

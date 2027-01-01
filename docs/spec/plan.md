# The Performance Plan

What `musica` sends to `musica-engine`: one piece as a list of timed notes. The engine needs no knowledge of music. This is version 3, written as JSON.

```json
{
  "version": 3,
  "title": "Song",
  "length": 3386880000,
  "gain": 2.5,
  "room": {"seconds": 1.6, "amount": 0.2},
  "tracks": [
    {"name": "Violin", "instrument": "Violin", "synth": "bowed", "sfz": "/sounds/vsco/musica/Violin.sfz", "sfzGain": 2, "gain": 1, "pan": -0.3, "echo": 1}
  ],
  "notes": [
    {"start": 0, "length": 670320000, "track": 0, "key": 69, "velocity": 76, "line": 12}
  ]
}
```

| Name | Meaning |
|---|---|
| `version` | The engine refuses any other version |
| `length`, `start` | Time in units of 1/705,600,000 second. They fit every usual sample rate exactly |
| `gain` | Size of the sound wave; 1 changes nothing |
| `room` | Optional echo around all tracks: `seconds` until it has died away (60 dB; 0 to 10), and `amount`, its size next to a held sound (0 to 1). Sounds below about 250 Hz get little echo |
| `pan` | −1 is left, 1 is right |
| `fades` | Optional, in a track: lists of points with `at` (time) and `value` (0 to 1). Between two points the value changes evenly. All lists are multiplied |
| `pans` | Optional, in a track: one list of such points, added to `pan` |
| `bass`, `middle`, `treble` | Optional: the tone in decibels, −24 to 24 |
| `even` | Optional: 0 to 1, how much loud and soft are brought together |
| `echo` | How much of the track goes into the room; 1 is as usual, at most 10 |
| `room` in a track | Optional: another room, in place of the one for everyone. With `seconds` 0 there is none |
| `clip` | A sound file, used in place of `synth` and `sfz` |
| `clips` | Optional, beside `notes`: when the tracks with a `clip` sound: `start`, `length` and `track` |
| `synth` | Built-in sound: `struck` `plucked` `bowed` `blown` `reed` `brass` `organ` `voice` `drums` |
| `design` | Optional: a synth that someone described, used in place of `synth`. `waves` (1 to 8) with `shape` (`sine` `triangle` `saw` `square` `noise`), `level` (0 to 1, next to the others), `octave` (−4 to 4) and `detune` (0 to 100 cents). `attack`, `decay` and `release` in seconds, `sustain` from 0 to 1. Optional: `lowpass` and `highpass` with `hertz` (20 to 20,000) and `sharp` (0 to 1), and `vibrato` with `hertz` and `cents` |
| `effects` | Optional, in a track and beside `tracks` (on everything, before the limiter): up to 16, used in this order, before `fades`, `gain` and `pan`. Each has a `kind`, its `values`, and optional `changes`: lists of points by the name of a value, used in place of it. Between two points a value changes evenly, and `hertz` by octaves |
| `kind`, `values` | `lowpass` and `highpass`: `hertz` (20 to 20,000), `sharp` (0 to 1). `boost`: `hertz`, `decibels` (−60 to 24). `compressor`: `decibels`, `ratio` (1 to 20), `attack` (0 to 1 second), `release` (0 to 5), `gain` (0 to 24 dB). `distortion` and `chorus`: `amount` (0 to 1). `delay`: `seconds` (0.001 to 4), `amount`, `feedback` (0 to 0.95) |
| `changes` | Optional, in a track or bus: lists of points for `bass`, `middle`, `treble`, `even` and `echo`, used in place of them, as for the values of an effect |
| `plugin` | Optional, in a track in place of its instrument, and in an effect of the kind `plugin`: `name`, `file` with its full name, `id`, and `params`, up to 64, each with an `id`, a `value` in the units of the plugin, and optional `changes`. The musica command only writes files that the person has allowed. If it cannot be used, a track plays its `design` or `synth`. At most 32 plugins run, counted once for each room that goes through an effect |
| `loud` | Optional: what the sound of the track is multiplied with later. `compressor` and `distortion` depend on it. 1 if it is missing |
| `buses` | Optional, beside `tracks`: like tracks, but their sound is the sum of the tracks and earlier buses that name them. What goes into a room stays apart on the way, and gets the same effects |
| `bus` | Optional: the bus that a track goes into, counted from 1, in place of the whole |
| `pedals` | Optional, in a track: when the strings of a piano are free, because its pedal is down. Each has a `start` and a `length`, and none begins before the one before it ends. The strings that nobody plays hum along then. The engine also sends controller 300 to the `sfz` file, 127 for down and 0 for up, for the noise of the pedal. It does not make notes longer: their `length` has that already |
| `sfz` | File of a recorded instrument, used in place of `synth` |
| `texts` | Optional, beside `tracks`: the content of some `sfz` files, by path. The engine then does not read those files. Musica uses it for files that come with a piece, after checking them |
| `sfzGain` | Makes recordings from different places equally loud |
| `track` | Place in `tracks`, counted from 0 |
| `key` | MIDI key; 60 is middle C |
| `velocity` | Strength, 1 to 127 |
| `line` | Line in the source file, for showing the note while it plays |

A player who plays in several ways, such as bowed and plucked, has one track for each.

`title`, `name`, `instrument` and `line` are only for people. The engine ignores names it does not know.

**Limits:** 1,000,000 notes, as many pedals for each track, 256 tracks and buses, 120 seconds for all delays together, 100,000 clips, 20 minutes of sound files, 12 hours. A plan that breaks a rule is refused as a whole.

**Rounding:** a note begins at the sample nearest to `start` and ends at the one nearest to `start + length`. It lasts at least one sample. At the same sample, notes end before others begin.

**Why JSON and not FlatBuffers:** loading is fast enough; see the [measurements](../open-checks.md#measurements). FlatBuffers stays possible.

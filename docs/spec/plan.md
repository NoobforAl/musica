# The Performance Plan

What `muse` sends to `muse-engine`: one piece as a list of timed notes. The engine needs no knowledge of music. This is version 1, written as JSON.

```json
{
  "version": 1,
  "title": "Song",
  "length": 3386880000,
  "gain": 2.5,
  "room": {"seconds": 1.6, "amount": 0.2},
  "tracks": [
    {"name": "Violin", "instrument": "Violin", "synth": "bowed", "sfz": "/sounds/vsco/muse/Violin.sfz", "sfzGain": 2, "gain": 1, "pan": -0.3}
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
| `fade` | Optional, in a track: a list of `at` (time) and `gain`. Between two points the gain changes evenly |
| `synth` | Built-in sound: `struck` `plucked` `bowed` `blown` `reed` `brass` `organ` `voice` `drums` |
| `sfz` | File of a recorded instrument, used in place of `synth` |
| `texts` | Optional, beside `tracks`: the content of some `sfz` files, by path. The engine then does not read those files. Muse uses it for files that come with a piece, after checking them |
| `sfzGain` | Makes recordings from different places equally loud |
| `track` | Place in `tracks`, counted from 0 |
| `key` | MIDI key; 60 is middle C |
| `velocity` | Strength, 1 to 127 |
| `line` | Line in the source file, for showing the note while it plays |

A player who plays in several ways, such as bowed and plucked, has one track for each.

`title`, `name`, `instrument` and `line` are only for people. The engine ignores names it does not know.

**Limits:** 1,000,000 notes, 256 tracks, 12 hours. A plan that breaks a rule is refused as a whole.

**Rounding:** a note begins at the sample nearest to `start` and ends at the one nearest to `start + length`. It lasts at least one sample. At the same sample, notes end before others begin.

**Why JSON and not FlatBuffers:** loading is fast enough; see the [measurements](../open-checks.md#measurements). FlatBuffers stays possible.

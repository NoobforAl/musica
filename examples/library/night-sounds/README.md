# night-sounds

Two synth sounds for quiet music: `NightPad` for long notes, and `NightBell` for single ones. The pattern `Waves` plays a broken chord from any note.

```musica
use "examples/night-sounds" as night
use NightPad as pad
use NightBell as bell

composition Song {
    measure 1 {
        pad. chord A2 E3 C4 whole
        bell. night.Waves(A4)  night.Waves(E5)
    }
}
```

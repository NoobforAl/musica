# Sound for Experts

You can write music without anything on this page. It is for people who want to build sounds of their own. The example [16 Expert sound](../examples/16-expert-sound.muse) uses all of it except plugins.

| You want | Write | Where |
|---|---|---|
| Your own synth sound | `synth { }` | In `instrument`, or in a `layer` |
| Effects | `effects { }` | In `use` for one player, in `play` for a whole piece, in `main` for everything |
| A sound that changes | `at measure 5 to 8 pad. lowpass 300 Hz to 4000 Hz` | In a composition |
| A plugin from someone else | `plugin "Surge XT" { }` | In `instrument`, `layer` or `effects` |

Units are words after the number: `Hz` and `kHz`, `dB`, `ms` and `seconds`, `cents`, and `%`. Every word and its limits are in the [list of words](spec/keywords.md).

## Your own synth

```musica
instrument WarmPad {
    range C2 to C7
    synth {
        wave saw 100%
        wave square 40% octave -1
        wave noise 5%
        attack 20 ms  decay 300 ms  sustain 70%  release 600 ms
        lowpass 1200 Hz sharp 30%
        vibrato 5 Hz 20 cents
    }
}
```

1. **Waves** are the raw sound: `sine`, `triangle`, `saw`, `square` and `noise`, up to 8 of them. `octave -1` moves one down, and `detune 8 cents` makes it wider.
2. **Attack, decay, sustain, release** say how loud a note is over time: how long it takes to come, to fall to the level of `sustain`, and to go after its end.
3. **`lowpass`** takes away the bright part, and `highpass` the deep part. `sharp` makes the edge ring.

Inside a `layer`, a synth plays together with recorded instruments: `layer Piano { }` and `layer { synth { … } }`.

## Effects

```musica
use WarmPad as pad {
    effects {
        highpass 80 Hz
        compressor -18 dB ratio 4 attack 10 ms release 120 ms
        chorus 30%
        delay eighth 35% feedback 40%
    }
}
```

They work from top to bottom. A `delay` can be a note length, which follows the tempo, or a time such as `250 ms`. An effect hears the player just as loud as a single player is played, so `-18 dB` means the same in every piece. The limiter of Musica always comes last.

## Sounds that change

```musica
at measure 1 to 4 pad. lowpass 300 Hz to 4000 Hz
at measure 5 pad. delay feedback 60%
at measure 5 to 8 pad. bass up 0% to up 40%
```

- It works for every number of an effect except the time of a `delay`, and for `volume`, `pan`, `bass`, `middle`, `treble`, `even` and `room`.
- The effect must stand in `use` already. That is where the sound begins.
- If a player has two effects of a kind, give one a name: `lowpass 300 Hz as sweep`. Then write `pad. sweep 4000 Hz`.

## Plugins from other people

Musica can use **CLAP** plugins that are installed on your computer, such as synths, reverbs and amplifiers.

```text
musica plugins                      what is on this computer
musica plugins allow "Surge XT"     lets Musica use one
musica plugins show "Surge XT"      its settings
musica plugins forget "Surge XT"    takes the permission back
```

```musica
instrument Lead like Piano {
    plugin "Surge XT" { "Filter 1 Cutoff" 40% }
}
use Lead as lead {
    effects { plugin "My Reverb" as space { "Mix" 20% } }
}
composition Song {
    at measure 1 to 2 lead. space "Mix" 20% to 60%
    measure 1 { lead. C4 whole }
    measure 2 { lead. G4 whole }
}
```

A setting is a percentage of its whole way, from 0% to 100%. A setting can only change over time if it stands in the `{ }` of the plugin, and only in `effects`.

**Before you allow a plugin, please read this.** A plugin is a program that someone else wrote.

- Musica never starts one that you did not allow on this computer. A piece or a package cannot allow it for you, so music from the internet cannot start a plugin by itself.
- If the file of the plugin changes, Musica stops using it and asks again. Musica checks the plugin file itself, but not other files that the plugin may load.
- An allowed plugin runs in a program of its own. If it crashes, hangs or sends broken sound, the music goes on without it, and Musica tells you. **This protects your music, not your computer.** An allowed plugin can do everything that you can do, such as read and change your files. Allow only plugins from people you trust.

If a plugin is missing, Musica says so. An effect is then left out, and an instrument plays its own sound: that of `like`, `tone` or `synth`. So other people can always hear your piece, but not exactly as you do.

What is not there: VST3, the windows of plugins, and sounds saved by a plugin. A plugin does not hear the tempo of the piece. At most 32 plugins run at the same time. An effect in `play` or `main` runs once for each room that the players are in, so that every player keeps their own room.

## What others see

Sheet music, MusicXML and MIDI have no effects and no synth sounds. The files hold the notes, and Musica reminds you when you write them.

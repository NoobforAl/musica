# Messages between musica and musica-engine

`musica` starts `musica-engine serve` and talks to it over its input and output. Each message is one JSON object on one line. This is protocol version 1.

## To the engine

| Message | Meaning |
|---|---|
| `{"type":"hello","protocol":1}` | Must come first |
| `{"type":"load","plan":{…}}` | Gives a [plan](plan.md) |
| `{"type":"play","from":0,"speakers":true}` | Plays from a time. Without speakers, everything runs but nothing is heard |
| `{"type":"pause"}`, `{"type":"resume"}`, `{"type":"seek","to":0}`, `{"type":"stop"}` | Control playback |
| `{"type":"volume","volume":0.5}` | How loud the music is heard, from 0 to 1, now and for later pieces. Files are not changed |
| `{"type":"render","file":"…","from":0,"rate":48000,"tags":{"title":"…"}}` | Writes a sound file. The ending chooses the format. Without `file`, the music is only measured |
| …`"loudness":-14` | In `render`: plays the piece several times until it is this loud, in LUFS (−50 to −5) |
| …`"players":{"Violin I":"…"}` | In `render`: also a WAV file for these players, by the name of the track. Together they are the whole piece |
| …`"apart":true` | In `render`: also measures each player alone |
| `{"type":"quit"}` | Ends the engine |

Times use the same unit as the plan.

## From the engine

| Message | Meaning |
|---|---|
| `{"type":"hello","protocol":1,"plan":2,"engine":"0.0.0"}` | The versions it knows |
| `{"type":"loaded"}`, `{"type":"playing"}`, `{"type":"stopped"}` | Done |
| `{"type":"position","at":0,"held":0,"dropouts":0}` | About ten times a second. `dropouts` counts samples that were not ready in time |
| `{"type":"ended",…}` | The same, once, after the last sound |
| `{"type":"trouble","message":"…"}` | While playing: a plugin has stopped working, and the music goes on without it |
| `{"type":"rendered","seconds":73.4,"peak":0.8,"held":0,"loudness":-17.2,"loudest":0,"players":[…]}` | The files are complete. `held` is how many decibels the loudest moment was turned down. `loudness` is `null` for silence. `loudest` is where the loudest 3 seconds begin. `players` has a `name` and a `loudness` for each. `troubles` are sentences about plugins that stopped working |
| `{"type":"error","message":"…","fatal":false}` | The request failed. After a `fatal` error the engine ends |

## When something goes wrong

- A damaged line, an unknown message or another protocol version is fatal: what follows cannot be trusted.
- If the engine ends, `musica` says so and ends with code 1.
- If `musica` ends, the engine sees the end of its input and ends too.
- `musica` gives the engine a new temporary file name, and renames the file when it is complete.
- The engine is only started from the folder of `musica` itself, or from the path in `MUSICA_ENGINE`.

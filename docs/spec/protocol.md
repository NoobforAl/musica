# Messages between muse and muse-engine

`muse` starts `muse-engine serve` and talks to it over its input and output. Each message is one JSON object on one line. This is protocol version 1.

## To the engine

| Message | Meaning |
|---|---|
| `{"type":"hello","protocol":1}` | Must come first |
| `{"type":"load","plan":{…}}` | Gives a [plan](plan.md) |
| `{"type":"play","from":0,"speakers":true}` | Plays from a time. Without speakers, everything runs but nothing is heard |
| `{"type":"pause"}`, `{"type":"resume"}`, `{"type":"seek","to":0}`, `{"type":"stop"}` | Control playback |
| `{"type":"render","file":"…","from":0,"rate":48000,"tags":{"title":"…"}}` | Writes a sound file. The ending chooses the format |
| `{"type":"quit"}` | Ends the engine |

Times use the same unit as the plan.

## From the engine

| Message | Meaning |
|---|---|
| `{"type":"hello","protocol":1,"plan":1,"engine":"0.0.0"}` | The versions it knows |
| `{"type":"loaded"}`, `{"type":"playing"}`, `{"type":"stopped"}` | Done |
| `{"type":"position","at":0,"peak":0.5,"dropouts":0}` | About ten times a second. `dropouts` counts samples that were not ready in time |
| `{"type":"ended",…}` | The same, once, after the last sound |
| `{"type":"rendered","seconds":73.4,"peak":0.8}` | The file is complete. A `peak` above 1 means that the loudest moments were cut off |
| `{"type":"error","message":"…","fatal":false}` | The request failed. After a `fatal` error the engine ends |

## When something goes wrong

- A damaged line, an unknown message or another protocol version is fatal: what follows cannot be trusted.
- If the engine ends, `muse` says so and ends with code 1.
- If `muse` ends, the engine sees the end of its input and ends too.
- `muse` gives the engine a new temporary file name, and renames the file when it is complete.
- The engine is only started from the folder of `muse` itself, or from the path in `MUSE_ENGINE`.

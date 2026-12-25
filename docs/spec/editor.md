# Help in Editors

`muse lsp` helps an editor: it checks while you type, completes words, explains them and plays music. It speaks the Language Server Protocol over standard input and output, so any editor with that protocol can use it. The [VS Code extension](../../editors/vscode/README.md) contains no musical logic of its own.

## What it offers

| Feature | Notes |
|---|---|
| Mistakes and playability warnings | The same as `muse check` and `muse lint`, about the text as it is now, saved or not |
| Help under the mouse | For a word: its meaning and an example, from [help](help.md). For an instrument: its range and an example. For a pattern: the comment above it and its notes. For a value such as `rhythm tap`: what it holds and how to use it. For a file after `use`: what is in it. For a note: when it sounds and how it is printed |
| Completion | Words, players, instruments, patterns, values that fit the place and the instrument, drums, files, allowed plugins. Also what the piece does not use yet: instruments and patterns from other files and packages, and new players. Muse then adds the `use` line itself |
| Go to definition, find uses, outline | Also across files |
| Rename | Across files. It is refused if the music would change |
| Quick fixes | "Did you mean", a missing `use` line for a name from another file, a missing `}`, move a note by an octave, accept a warning |
| Format | The same as `muse fmt` |

To document your own pattern or instrument, write a comment on the lines just above it.

## What the server adds

If the server has these, `capabilities.experimental` has `museMusic`, `museScore`, `musePlay`, `museSave` and `museDeep` as `true`.

| Request | Parameters | Answer |
|---|---|---|
| `muse/music` | `{textDocument}` | `{music}`: the same JSON as `muse ir`, or `null` if there are mistakes |
| `muse/score` | `{textDocument, print, hand, player}` | `{pages, notes, version, players, player, parts}`: sheet music as SVG pictures, and what it shows in another way. With `print`: `{page, pages}`, one HTML page, and each A4 page as an SVG picture with its paper and its size. The pages are the same as in the panel. With `hand`, it looks handwritten. With a `player`, only this one is drawn, with tablature or finger numbers, and `parts` tells step by step which strings, keys, valves or holes are used (the fields are explained in `internal/hands/hands.go`). An empty `player` shows everyone. Without it, a file for one player shows that player. `players` are the `{id, name}` to choose from. A newer request for the same file cancels the older one |
| `muse/styles` | `{textDocument}` | `{styles, usual}`: the styles for the [deep check](../deep-check.md), each `{name, about}`, and the one from `muse.toml`, or `general` |
| `muse/deep` | `{textDocument, style}` | The deep check of the text as it is now: `{version, style, pieces, findings, files}`. Without a `style`, the one from `muse.toml` counts. Each piece is `{piece, key, ratings, tension, sections, limits}`. A rating is `{subject, value, about}`; `value` is `null` if there is not enough music, and `about` then says what is missing. `tension` has one entry for each measure, with numbers from 0 to 1, the `place` of its first note, or of the pattern that it comes from, and `note`, the first byte of that note if it is in this file. `findings` have the form of LSP diagnostics. The server does not publish them: the editor decides how long it shows them. A change in one of `files` makes the result an old one. It can be cancelled, and a newer request for the same file cancels the older one |
| `muse/play` | `{textDocument, position, fromCursor}` | When the music starts: `{title, length, version, warnings, missing}`. `missing` has the `instruments` without recordings on this computer, and the download `size` |
| `muse/stop` | `{}` | `null` |
| `muse/volume` | `{volume}`, from 0 to 1 | None, it is a notification. How loud the music is heard, now and later. It changes no files |
| `muse/soundReady` | `{textDocument}` | What is needed to save sound: `{engine, pieces, missing}`. `engine` says why there is no engine, and is left out if there is one. `pieces` are the names to choose from, or empty if the file has `main`. `missing` is as in `muse/play` |
| `muse/saveSound` | `{textDocument, file, piece, streaming, players, replace}` | `{seconds, loudness, tooLoud, players, warnings}` when the sound file is written. `streaming` makes it as loud as on streaming services. `players` adds one WAV file for each player; if such files exist, the answer is only `{exist: [names]}` and nothing is written, until `replace` is true. `tooLoud` says that the loudest moments were turned down much. `file` is an address, `file:///...`; its ending chooses the format. The existing `file` itself is replaced, but only by a complete one. It can be cancelled |
| `muse/getSounds` | `{textDocument}` | `null` when the recordings are there. It can be cancelled |
| `muse/instruments` | `{}` | `{instruments, present}`: all recorded instruments, each `{name, large, ready, size, from}`. `size` is what must still be downloaded. An instrument with a large version is there twice. `present` is the size of what is on this computer |
| `muse/getInstruments` | `{names, large}` | `{}` when these whole instruments are there; those in `large` in the large version. It can be cancelled |
| `muse/updateInstruments` | `{}` | `{changed}`, the number of instruments that got new or repaired recordings. It can be cancelled |

| Message from the server | Contents |
|---|---|
| `muse/playback` | `{uri, state, title, measure, in, seconds, length, notes, problem}`. `in` is how far the music is into the measure, from 0 to 1. `state` is `playing` or `stopped`; `notes` are the places in the text that sound now |
| `muse/download` | `{instrument, percent}` |

In the pictures, the `id` of a note begins with `m`, then the first and last byte of its place in the text: `m120-125-3-1`. This is how a click finds the text, and how sounding notes are marked.

How strict the warnings are comes from [muse.toml](../design/06-linter-playability.md#controlling-the-linter). The setting `playability` (true or false) comes in `initializationOptions`, or later as `muse.playability` in `workspace/didChangeConfiguration`.

With `MUSE_SILENT=1`, everything works but nothing is heard. Tests use it.

## Neovim

For Neovim 0.11 or later, with `muse` on the path. Nobody has tried this setup yet.

```lua
vim.filetype.add({ extension = { muse = "muse" } })
vim.lsp.config("muse", { cmd = { "muse", "lsp" }, filetypes = { "muse" }, root_markers = { "muse.toml", ".git" } })
vim.lsp.enable("muse")
```

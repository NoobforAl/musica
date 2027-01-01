# Help in Editors

`musica lsp` helps an editor: it checks while you type, completes words, explains them and plays music. It speaks the Language Server Protocol over standard input and output, so any editor with that protocol can use it. The [VS Code extension](../../editors/vscode/README.md) contains no musical logic of its own.

## What it offers

| Feature | Notes |
|---|---|
| Mistakes and playability warnings | The same as `musica check` and `musica lint`, about the text as it is now, saved or not |
| Help under the mouse | For a word: its meaning and an example, from [help](help.md). For an instrument: its range and an example. For a pattern: the comment above it and its notes. For a value such as `rhythm tap`: what it holds and how to use it. For a file after `use`: what is in it. For a note: when it sounds and how it is printed |
| Completion | Words, players, instruments, patterns, values that fit the place and the instrument, drums, files, allowed plugins. Also what the piece does not use yet: instruments and patterns from other files and packages, and new players. Musica then adds the `use` line itself |
| Go to definition, find uses, outline | Also across files |
| Rename | Across files. It is refused if the music would change |
| Quick fixes | "Did you mean", a missing `use` line for a name from another file, a missing `}`, move a note by an octave, accept a warning |
| Format | The same as `musica fmt` |

To document your own pattern or instrument, write a comment on the lines just above it.

## What the server adds

If the server has these, `capabilities.experimental` has `musicaMusic`, `museScore`, `musicaPlay`, `musicaSave` and `musicaDeep` as `true`.

| Request | Parameters | Answer |
|---|---|---|
| `musica/music` | `{textDocument}` | `{music}`: the same JSON as `musica ir`, or `null` if there are mistakes |
| `musica/score` | `{textDocument, print, hand, player}` | `{pages, notes, version, players, player, parts}`: sheet music as SVG pictures, and what it shows in another way. With `print`: `{page, pages}`, one HTML page, and each A4 page as an SVG picture with its paper and its size. The pages are the same as in the panel. With `hand`, it looks handwritten. With a `player`, only this one is drawn, with tablature or finger numbers, and `parts` tells step by step which strings, keys, valves or holes are used (the fields are explained in `internal/hands/hands.go`). An empty `player` shows everyone. Without it, a file for one player shows that player. `players` are the `{id, name}` to choose from. A newer request for the same file cancels the older one |
| `musica/styles` | `{textDocument}` | `{styles, usual}`: the styles for the [deep check](../deep-check.md), each `{name, about}`, and the one from `muse.toml`, or `general` |
| `musica/deep` | `{textDocument, style}` | The deep check of the text as it is now: `{version, style, pieces, findings, files}`. Without a `style`, the one from `muse.toml` counts. Each piece is `{piece, key, ratings, tension, sections, limits}`. A rating is `{subject, value, about}`; `value` is `null` if there is not enough music, and `about` then says what is missing. `tension` has one entry for each measure, with numbers from 0 to 1, the `place` of its first note, or of the pattern that it comes from, and `note`, the first byte of that note if it is in this file. `findings` have the form of LSP diagnostics. The server does not publish them: the editor decides how long it shows them. A change in one of `files` makes the result an old one. It can be cancelled, and a newer request for the same file cancels the older one |
| `musica/play` | `{textDocument, position, fromCursor, piece, pattern}` | With `piece`, only this composition is played. With `pattern`, only this pattern: with the instrument, tempo and inputs of the first place that uses it, or else on a piano. When the music starts: `{title, length, version, warnings, missing}`. `missing` has the `instruments` without recordings on this computer, and the download `size` |
| `musica/stop` | `{}` | `null` |
| `musica/beats` | `{textDocument, position}` | How full the line with the cursor is: `{text, full}`, such as `3 of 4 beats`, or `null` if it has no notes |
| `musica/nextMeasure` | `{textDocument, position}` | A new measure with the next free number, and a line for each player of the measure before: `{position, text}`. `text` is a snippet, with `$1`, `$2` and `$0` where the cursor goes. Spaces at the start of its lines are added to those of the line where it goes |
| `musica/note` | `{textDocument, range, measure}` | What the notes of a selection are: `{title, hint, pitch, loud, marks, rest, range}`. `pitch` says why they cannot become higher or lower, or is empty. `marks` is a list of `{mark, on}` with the marks that the instrument can play. An empty range means the note at the cursor. `measure` is the number of the measure on the paper, if the user clicked there |
| `musica/change` | `{textDocument, range, action, measure}` | The text for a change: `{edits, from, to, range}`, with the new place of the same notes in bytes and as a range. `action` is `up`, `down` (a step in the key), `octaveUp`, `octaveDown`, `halfUp`, `halfDown`, `longer`, `shorter`, `louder`, `softer`, `rest`, or a mark, which goes on or off. Apart from a change of length, the server compiles the new text first. If any other note would change, it answers with an error that says why |
| `musica/settings` | `{textDocument}` | What a form for the settings shows, as it is written: `{version, pieces, players, mainTempo, project, choices}`. `pieces` are `{name, tempo, meter, key, instrument}`. `players` are `{of, name, instrument, label, volume, volumeOf, pan}`; `of` is the ensemble, `volumeOf` the name of a number, and `pan` goes from -100 (left) to 100. `project` has the values of `muse.toml`, with its address in `file`, and a mistake in `problem`. It is `null` for a file that was never saved. `choices` are the instruments, profiles, rules and styles |
| `musica/set` | `{textDocument, of, group, name, field, value}` | The change for one field: `{file, create, edits}`. `of` is `piece`, `player`, `newPlayer` or `project`, and `field` is such as `tempo`, `volume` or `lint.limits.breath`. An empty `value` takes the setting away. With `create`, the file `muse.toml` is not there yet. Comments stay. If Musica cannot make the change safely, it answers with an error that says what to write. The server reads `muse.toml` from the disk, so the editor saves it before and after |
| `musica/import` | `{file, tempo, meter}` | The same as `musica import`: `{file, notes}`, the address of the new piece and what to know about it. It never replaces a file. `tempo` and `meter` help with recordings and can be empty. It can be cancelled |
| `musica/volume` | `{volume}`, from 0 to 1 | None, it is a notification. How loud the music is heard, now and later. It changes no files |
| `musica/soundReady` | `{textDocument}` | What is needed to save sound: `{engine, pieces, missing}`. `engine` says why there is no engine, and is left out if there is one. `pieces` are the names to choose from, or empty if the file has `main`. `missing` is as in `musica/play` |
| `musica/saveSound` | `{textDocument, file, piece, streaming, players, replace}` | `{seconds, loudness, tooLoud, players, warnings}` when the sound file is written. `streaming` makes it as loud as on streaming services. `players` adds one WAV file for each player; if such files exist, the answer is only `{exist: [names]}` and nothing is written, until `replace` is true. `tooLoud` says that the loudest moments were turned down much. `file` is an address, `file:///...`; its ending chooses the format. The existing `file` itself is replaced, but only by a complete one. It can be cancelled |
| `musica/getSounds` | `{textDocument}` | `null` when the recordings are there. It can be cancelled |
| `musica/instruments` | `{}` | `{instruments, present, unused, folder}`: all recorded instruments, each `{name, large, ready, begun, size, whole, together, from, author, licence, page, changes}`. `size` is what must still be downloaded, `whole` the size of everything. `together` are other instruments with the same recordings. An instrument with a large version is there twice. `present` is the size of what is on this computer, and `unused` of what nothing needs any more |
| `musica/getInstruments` | `{names, large}` | `{}` when these whole instruments are there; those in `large` in the large version. It can be cancelled |
| `musica/updateInstruments` | `{}` | `{changed}`, the number of instruments that got new or repaired recordings. It can be cancelled |
| `musica/removeInstruments` | `{names}` | `{freed}`, when the recordings of these instruments are deleted, also the large versions. What another instrument needs stays |
| `musica/removeUnused` | `{}` | `{freed}`, when the files are deleted that older versions of Musica and stopped downloads left |
| `musica/models` | `{}` | `{models}`: each `{name, use, title, author, licence, page, changes, state, whole, size}`. `state` is `missing`, `begun`, `damaged` or `ready` |
| `musica/getModel`, `musica/removeModel` | `{name}` | `{}` when it is here, or `{freed}` when it is deleted. A download can be cancelled |
| `musica/packages` | `{textDocument}` | `{packages}`: the [packages](../packages.md) in the folder of this file, each `{name, version, state, asks, from, project, use, credits}`. `state` is `ready`, `missing` or `changed`. `asks` is another version that `muse.toml` asks for. `use` are the names that can stand after `use`. `credits` are `{about, authors, licence, page, recordings}` |
| `musica/addPackage` | `{textDocument, what}` | The same as `musica package add`: `{name, version, credits, left, size, use, before, same, moved}`. `before` is the version that it replaces, `same` says that nothing is different, `moved` that it comes from another place, and `left` is the number of files that were left out. It can be cancelled |
| `musica/fetchPackages`, `musica/removePackage` | `{textDocument}`, `{textDocument, name}` | `{}`, as `musica package fetch` and `musica package remove`. Getting them can be cancelled |
| `musica/usePackage` | `{textDocument, use}` | The LSP text edits that write this `use` line into the file, or none if it uses the package already |

| Message from the server | Contents |
|---|---|
| `musica/playback` | `{uri, state, title, measure, in, seconds, length, notes, problem}`. `in` is how far the music is into the measure, from 0 to 1. `state` is `playing` or `stopped`; `notes` are the places in the text that sound now |
| `musica/download` | `{instrument, percent}`, also for models and packages |

In the pictures, the `id` of a note begins with `m`, then the first and last byte of its place in the text: `m120-125-3-1`. This is how a click finds the text, and how sounding notes are marked.

How strict the warnings are comes from [muse.toml](../design/06-linter-playability.md#controlling-the-linter). With `playLinks: true` in `initializationOptions`, the server gives a code lens above each composition and pattern. Its command is `musica.playPart`, with the address of the file, `piece` or `pattern`, and the name. The setting `playability` (true or false) comes in `initializationOptions`, or later as `musica.playability` in `workspace/didChangeConfiguration`.

With `MUSICA_SILENT=1`, everything works but nothing is heard. Tests use it.

## Neovim

For Neovim 0.11 or later, with `musica` on the path. Nobody has tried this setup yet.

```lua
vim.filetype.add({ extension = { muse = "musica" } })
vim.lsp.config("musica", { cmd = { "musica", "lsp" }, filetypes = { "musica" }, root_markers = { "muse.toml", ".git" } })
vim.lsp.enable("musica")
```

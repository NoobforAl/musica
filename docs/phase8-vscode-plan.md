# Phase 8: VS Code Extension

| | |
|---|---|
| **Complexity** | Medium |
| **Relative effort** | About half of phase 8 |
| **Depends on** | Step 1: nothing. Steps 2 to 5: see below |
| **Unlocks** | Writing Muse without a terminal |

This page plans the extension in `editors/vscode`. The language server it talks to is planned in [phase 8](phase8-plan.md).

## Objective

A musician installs one extension, opens a `.muse` file, sees mistakes while typing, and presses a button to hear the music.

## Steps

Each step can be released alone.

| Step | The user gets | Needs |
|---|---|---|
| **1. Colours** | `.muse` files recognised, coloured, brackets matched, `//` comments, snippets | Nothing; can start now |
| **2. Check and format** | Mistakes underlined, format on save | `muse lsp` with diagnostics and formatting (phase 8, task 4) |
| **3. Help while writing** | Completion, hover, go to definition, rename, quick fixes | Phase 8, tasks 5 and 6 |
| **4. Sound** | Play, stop, play from the cursor, current note highlighted | Phase 3, and phase 8, task 7 |
| **5. Score** | Sheet music beside the text | Phase 7, and phase 8, task 8 |

## Technical tasks

| # | Task | Step | Needs |
|---|---|---|---|
| 1 | Extension manifest: language `muse`, file ending `.muse`, icon | 1 | |
| 2 | Bracket, comment and indentation rules in `language-configuration.json` | 1 | 1 |
| 3 | Colour grammar in `syntaxes/muse.tmLanguage.json` | 1 | 1 |
| 4 | Test that the grammar and `internal/syntax/words.go` know the same words | 1 | 3 |
| 5 | Snippets: `composition`, `measure`, `part`, `pattern` | 1 | 1 |
| 6 | Client that starts `muse lsp`, and restarts it after a crash | 2 | `muse lsp` |
| 7 | Settings and a clear message if the program is missing or too old | 2 | 6 |
| 8 | Colours from the server for names, such as instruments and patterns | 3 | 6 |
| 9 | Play and stop commands, title-bar buttons, status bar | 4 | 6 |
| 10 | Highlight the note being played | 4 | 9 |
| 11 | Score panel; clicking a note moves the cursor to its text | 5 | 6 |
| 12 | One package per system, containing `muse`, `muse-engine` and the FFmpeg files | 2, 4 | 6 |
| 13 | `make` targets for the extension, included in `build`, `test`, `lint` and `fix` | 1 | 1 |
| 14 | Publish to the VS Code Marketplace and Open VSX | 1 | 3 |

## Folder

```text
editors/vscode/
├── package.json                  manifest, commands, settings
├── language-configuration.json   brackets, comments, indentation
├── syntaxes/muse.tmLanguage.json
├── snippets/muse.json
├── src/
│   ├── extension.ts              joins the parts below
│   ├── program.ts                finds muse and asks what it can do
│   ├── server.ts                 starts and restarts muse lsp
│   ├── protocol.ts               our additions to the language server protocol
│   ├── result/                   result panel: place.ts (time), draw.ts (picture), panel.ts
│   └── view/                     the code that runs inside the panel
├── media/result.css
├── build.mjs                     bundles the code, makes the .vsix
└── tests/                        colours, pictures; editor/ runs in a real VS Code
```

## What the server must offer

The client is ready and tested against a small stand-in, `tests/fake-muse`. It switches to the real server when these are true:

1. `muse help` has a line that starts with `muse lsp`.
2. `muse lsp` talks over standard input and output. Nothing else may be printed there.
3. Mistakes, formatting, completion, hover, definition, rename and quick fixes are standard, so the extension needs no change for them.
4. For the result panel, `capabilities.experimental.museMusic` is `true`, and the server answers this request about the text as it is now, saved or not:

| Request | Parameters | Answer |
|---|---|---|
| `muse/music` | `{ "textDocument": { "uri": "…" } }` | `{ "music": … }`, the same JSON as `muse ir`, or `null` if there are mistakes |

Until then, the panel runs `muse ir` when a file is saved.

## Result panel

`Muse: Show Result` opens a picture of the compiled music beside the text: time goes right, higher notes are higher, and each player has a band. Clicking a note goes to its line, and the notes of the current line are outlined. `Muse: Save Result as Image` writes an SVG file.

It shows measures as written, without playing repeats out. Sheet music (step 5) will take its place in the same panel.

## What gets a colour

| In Muse | Example | Standard colour name | Dark theme |
|---|---|---|---|
| Comment | `// first theme` | `comment.line.double-slash` | Green |
| Text | `"Violin I"` | `string.quoted.double` | Orange |
| Block word | `composition`, `measure` | `keyword.control` | Purple |
| Setting or line word | `tempo`, `each`, `use` | `keyword.other` | Blue |
| Note or rest | `F#5`, `Mi4`, `rest` | `constant.other`, inside `variable.other.constant` | Bright blue |
| Length | `quarter.`, `q` | `support.type` | Teal |
| Loudness | `mf`, `cresc` | `constant.character.escape` | Gold |
| How to play | `staccato`, `trill` | `support.function` | Yellow |
| Choice | `minor`, `left`, `woman` | `support.constant.property-value` | Orange |
| Number or distance | `4/4`, `80%`, `perfectFifth` | `constant.numeric` | Pale green |
| Player's short name | `vi.` | `variable.other` | Light blue |

Each group has its own colour in VS Code's own themes, so a line shows at once what is a note, a length or a mark. The names are standard, so other themes work too. The word lists come from the [keywords](spec/keywords.md).

## Commands and settings

| Command | Action |
|---|---|
| `Muse: Play` | Play the piece, or from the cursor |
| `Muse: Stop` | Stop the sound |
| `Muse: Show Result` | Open the picture of the result; later, the score |
| `Muse: Save Result as Image` | Write the picture to an SVG file |
| `Muse: Restart Language Server`, `Muse: Show Log` | For solving problems |

| Setting | Meaning | Default |
|---|---|---|
| `muse.path` | Use another copy of `muse` | The included one |
| `muse.playability` | Show playability warnings | On |

## Architectural decisions

- **The extension contains no musical logic.** Everything comes from `muse lsp`, so other editors get the same results.
- **Colours come first from a simple grammar**, which works before the server starts. The server later adds what only it can know.
- **The programs are included**, one package per system, so users do not install anything else. Nothing is downloaded after installation.
- **Untrusted folders:** colours work, but a `muse.path` set by the folder is ignored. Otherwise a downloaded project could start any program.
- **The score panel** loads only its own files, never internet addresses.
- **No usage tracking.**

## Packages

Checked on 2026-12-24. Pin exact versions and add them to [dependencies](dependencies.md) when work starts.

| Package | Version | Licence | Used for |
|---|---|---|---|
| `vscode-languageclient` | 12.0.0 | MIT | Talking to `muse lsp`; needs VS Code 1.91 or later |
| `typescript` | 7.1.2 | Apache-2.0 | Checking the code |
| `esbuild` | 0.28.2 | MIT | Joining the code into one file |
| `@vscode/vsce` | 4.1.1 | MIT | Packaging and publishing |
| `ovsx` | 1.5.0 | EPL-2.0 | Publishing to Open VSX; a tool only, not included |
| `@vscode/test-electron` | 4.0.0 | MIT | Tests in a real VS Code; needs Node 24.5 |
| `vscode-textmate`, `vscode-oniguruma` | 9.4.1, 2.0.1 | MIT | Colour tests, with the libraries VS Code itself uses |

Only the first is part of the released extension. Step 1 needs no code, only the packaging and test tools.

## Testing strategy

- Colour tests over every file in `examples`, including `mistakes`.
- Tests in a real VS Code: open a file, see a mistake, fix it, see it disappear.
- The editor and `muse check` report the same problems for every example.
- Missing, old and crashing servers each give a clear message.
- Each system's package is installed on a clean machine before release.
- Dark, light and high-contrast themes are checked by eye.

## Acceptance and exit criteria

- [ ] Step 1: every example is coloured correctly, and an unknown word is not coloured as a keyword.
- [ ] Step 2: no terminal, Go or C++ tools are needed on a clean Windows, macOS or Linux machine.
- [ ] Step 4: a musician who has never used a code editor hears a piece within five minutes of installing.
- [ ] A crash of the server never loses text or freezes the editor.
- [ ] Opening an untrusted folder never starts a program chosen by that folder.
- [ ] The package includes every licence notice, following the [FFmpeg rules](dependencies.md#ffmpeg-rules).

## Risks

| Risk | Response |
|---|---|
| The language changes after the musician test | Keep step 1 small; task 4 finds words that differ |
| The name "Muse" changes, but a published extension's ID cannot | Choose the final name before publishing (task 14); until then, share the `.vsix` file |
| The FFmpeg files make the package large | Make the smaller sound-only build first |
| macOS and Windows warn about unsigned programs | Sign the programs before step 2 is released |

## Deferred

Playing inside the browser version of VS Code, a piano keyboard for entering notes, editing the score by mouse, extensions for other editors.

# Phase 8: Editor and Developer Experience

| | |
|---|---|
| **Complexity** | Medium |
| **Relative effort** | 2 |
| **Depends on** | Phase 4. Score preview needs phase 7 |
| **Unlocks** | A wider audience |

## Objective

Make writing Muse comfortable: immediate feedback, suggestions and sound from inside the editor.

## Scope

A language server that works in any editor supporting LSP, and one polished extension for VS Code. The extension has its own [plan](phase8-vscode-plan.md).

## Features

- Syntax highlighting.
- Live errors and playability warnings.
- Completion for instruments, articulations, patterns and parameters.
- Hover: note name, bar and beat, sounding and written pitch, instrument range.
- Go to definition, find uses, rename, format.
- Quick fixes, such as "move up an octave".
- Play from the cursor, with the current note highlighted.
- Preview of a pattern and of the score.

## Technical tasks

| # | Task | Folder | Needs |
|---|---|---|---|
| 1 | Highlighting grammar | `editors/vscode` | |
| 2 | Compare `glsp` with a small in-house protocol layer | `internal/lsp` | |
| 3 | Re-check only what changed, using cached IR | `sema`, `lsp` | 2 |
| 4 | Diagnostics, formatting, definition, uses, rename | `lsp` | 3 |
| 5 | Completion and hover | `lsp` | 3 |
| 6 | Quick fixes attached to diagnostics | `diag`, `lsp` | 4 |
| 7 | Playback commands and position | `lsp`, `internal/engine` | 4 |
| 8 | Score panel using Verovio SVG | `editors/vscode` | 4, phase 7 |
| 9 | Extension that includes the correct programs | `editors/vscode`, `tools` | 4 |

## Architectural decisions

- The server uses the same code as the command line, so results always match.
- Unfinished code is normal. The parser must give useful results while the user types.
- Slow playability checks run after the fast ones and can be cancelled.
- `sourceId` in the Performance Plan links sound to text.

## Recommended libraries

`tliron/glsp` (Apache-2.0; last updated June 2025) or an in-house layer; the VS Code extension API; tree-sitter later for other editors.

## Deliverables

- `muse lsp` and a VS Code extension.
- A setup guide for one other editor.
- An interactive tutorial that opens in the editor.

## Testing strategy

- Recorded editor sessions replayed against the server.
- Results after many small edits equal results from a fresh check.
- Rename never changes the music, confirmed by comparing IR.
- Response time measured on the largest reference score.
- Observation of musicians who have never used a code editor.

## Acceptance and exit criteria

- [ ] Feedback appears within 100 ms of a pause in typing on a 10,000-note piece; playability may take longer.
- [ ] The editor and the command line always report the same problems.
- [ ] A user installs one extension and hears music without opening a terminal.
- [ ] Rename works across files.
- [ ] No server crash during a long random-editing test.

## Milestones

1. Highlighting. 2. Live errors. 3. Completion. 4. Play from the cursor. 5. Score preview.

## Risks

| Risk | Response |
|---|---|
| A code editor intimidates musicians | Observe them; consider a small web editor later |
| Incremental results become wrong | Compare constantly with full checks |
| The protocol library is abandoned | Keep it behind a thin layer |

## Parallel work

Highlighting (1) can begin as early as phase 2. This phase can run beside 6 and 7.

## Deferred

A dedicated Muse application, a web editor, notation editing by mouse, collaboration, step-by-step debugging.

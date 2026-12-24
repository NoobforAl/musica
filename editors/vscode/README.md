# Muse for VS Code

For writing `.muse` files. Muse is a text language for composing music.

- **Play:** press the play button at the top right, or F5. The notes that sound are marked in the text. Ctrl+F5 plays from the cursor, Shift+F5 stops.
- **Help under the mouse:** hold the mouse over a word to see what it means, with an example. It works for keywords, instruments, patterns, files and notes.
- **Mistakes** are underlined while you type. Press Ctrl+. on one to see how to correct it.
- **Suggestions** appear while you type, or press Ctrl+Space.
- **Rename** a player or a pattern everywhere with F2. Go to where it is made with F12.
- **Snippets:** type `composition`, `measure`, `part` or `pattern` and press Tab.
- **Result:** press the preview button at the top right to see the music as sheet music while you type. Click a note to go to its place in the text. At the top of the panel, choose **Handwritten**, like a page someone wrote with a pen, **Printed**, or **Blocks**, notes over time. **Save Result as Image** at the top right makes a page to print.

The first time, you hear simple sounds. Muse offers to download recorded instruments, which sound much better.

To add help to your own pattern, write a comment just above it:

```muse
// Goes up a chord.
pattern Climb(root) {
    root quarter  root + majorThird quarter  root + perfectFifth half
}
```

## Settings

| Setting | Meaning |
|---|---|
| `muse.playability` | Warn about music that people cannot play. On at first. To say how good the player is, write a file `muse.toml` beside the music, with `[lint]` and `profile = "beginner"` |
| `muse.path` | Use another copy of `muse` |

## What the colours mean

The colours of VS Code's dark theme. Other themes use their own.

| Colour | Meaning | Examples |
|---|---|---|
| Purple | A block, followed by `{ }` | `composition`, `part`, `measure` |
| Blue | A setting, or a word that joins things | `tempo`, `meter`, `each`, `then` |
| Bright blue | A note, a drum or a rest | `C4`, `F#5`, `snare`, `rest` |
| Teal | How long | `half`, `quarter.`, `q` |
| Gold | How loud | `p`, `mf`, `cresc` |
| Yellow | How to play it, or a name you gave | `staccato`, `trill` |
| Light blue | Who plays | `vi.` |
| Pale green | A number or a distance | `4/4`, `80%`, `perfectFifth` |
| Orange | Text, or one of a few choices | `"Violin I"`, `minor`, `left` |
| Green | A comment | `// first theme` |

If something does not work, run `Muse: Show Log`.

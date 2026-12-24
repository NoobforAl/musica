# Muse for VS Code

For writing `.muse` files. Muse is a text language for composing music.

- **Colours** show what each word is.
- **Snippets:** type `composition`, `measure`, `part` or `pattern` and press Tab.
- **Result:** press the preview button at the top right to see the music as a picture. Click a note to go to its line. Save the file to update the picture.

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

This version does not play the music, or check it while you type.

If something does not work, run `Muse: Show Log`.

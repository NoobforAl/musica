# Musica for VS Code

For writing `.muse` files. Musica is a text language for composing music.

- **Play:** press the play button at the top right, or F5. The notes that sound are marked in the text. Ctrl+F5 plays from the cursor, Shift+F5 stops.
- **Go to another time:** while the music plays, drag the line above the paper, for example from 0:23 back to 0:10. The arrows beside the play button, or Ctrl+Alt+, and Ctrl+Alt+., go 5 seconds back or forward. **Musica: Play from a Time** asks for a time.
- **Volume:** the slider beside the play button makes the sound softer or louder while you listen, and the speaker turns it off. It does not change the music or saved files.
- **Help under the mouse:** hold the mouse over a word to see what it means, with an example. It works for keywords, instruments, patterns, files and notes.
- **Mistakes** show as soon as you open a file and while you type: underlined, with the message at the end of the line. The status bar says how many there are; click there to go to the next one. Press Ctrl+. on one to see how to correct it.
- **Next measure:** press Alt+Enter. Musica adds a measure with the next number and a line for each player. Press Tab to go from line to line.
- **Beats:** at the end of the line that you are writing, you see how full the measure is: `3 of 4 beats`. The setting `musica.showBeats` turns it off.
- **Play one part:** a small Play link stands above each composition and each pattern.
- **Change notes:** put the cursor on a note, or select several. These keys change them, and no other note:

  | Keys | What happens |
  |---|---|
  | Shift+Alt+Page Up, Page Down | One step higher or lower in the key |
  | Ctrl+Alt+Page Up, Page Down | One octave higher or lower |
  | Alt+. and Alt+, | Longer, shorter |

  **Musica: Change Notes** and the right-click menu have more: half steps, louder and softer, marks such as staccato, and rests.
- **Change notes on the paper:** click a printed note. A small bar with the same changes appears beside it.
- **Settings:** **Musica: Settings** is a form for your piece: tempo, meter, key, and for each player the instrument, the name on the paper, the volume and the place. It can also add a player. Below are the settings of the project, in the file `muse.toml`: name, authors, licence, how good the player is, and which warnings you want. Each change is written into your text at once.
- **Turn a warning off:** press Ctrl+. on it, and choose **Turn … off in the whole project**. In the settings you can turn it on again.
- **Import:** **Musica: Import Sheet Music, MIDI or a Recording** reads such a file (sheet music as MusicXML), and writes a new piece. **Musica: New Project** makes a folder ready for you.
- **Suggestions** appear while you type, or press Ctrl+Space. They also have instruments and patterns from your other files and packages, and players you do not have yet. Choose one, and Musica adds the `use` line for you.
- **Rename** a player or a pattern everywhere with F2. Go to where it is made with F12.
- **Snippets:** type `composition`, `measure`, `part` or `pattern` and press Tab.
- **Preview:** the button at the top right, or Ctrl+Shift+V, opens the notes on the right and keeps the code on the left. Press it again to close them. The paper changes while you type. Click a note to go to its place in the code. To see only the code or only the paper, use the buttons above the paper, or the `...` menu.
- **How the paper looks:** at the top of the paper, choose **Handwritten**, like a page someone wrote with a pen, **Printed**, or **Blocks**, notes over time. Ctrl and the mouse wheel change the size.
- **How to play it:** above the paper, choose one player. Its music stands alone, a guitar also gets tablature, and below you see the instrument: strings and frets, piano keys, valves, the slide, finger holes or drums, with the fingers for each note. It follows the music, the cursor and your clicks; the arrows beside it go note by note.
- **Mistakes on the paper:** a note with a mistake has a full ring, one with a warning a dashed ring. Hold the mouse over it to read why. The list at the top says how to correct each one; click a line to go there.
- **Deep check:** run `Musica: Deep Check` to see how your music is built, and choose a style to compare it with. Below the paper you see six ratings, how the tension rises and falls, and what Musica noticed. Click a measure or a finding to go there. The ratings say how usual the music is for the style, not how good it is.
- **Export:** save the paper as PNG (300 points per inch), PDF, SVG or a web page, or save the sound as WAV, MP3, FLAC, Ogg, Opus or M4A. A sound can be as loud as on streaming services, or come with one file for each player. Sound needs the audio engine `musica-engine`, which comes with this extension.

New here? Run `Musica: New Piece`, or open **Write Your First Music with Musica** on VS Code's Welcome page.

The first time, you hear simple sounds. Musica offers to download recorded instruments, which sound much better.

**Musica: Downloads** shows all of them, with their size, maker and licence. You can also delete them there, get the model that judges sound files, and add packages: instruments and patterns from other people, such as `github.com/anna/oud`. Nothing is downloaded before you press a button. All of it is in one folder, `musica` in your home folder, for all your projects.

To add help to your own pattern, write a comment just above it:

```musica
// Goes up a chord.
pattern Climb(root) {
    root quarter  root + majorThird quarter  root + perfectFifth half
}
```

## Settings

| Setting | Meaning |
|---|---|
| `musica.playability` | Warn about music that people cannot play. On at first. How good the player is, you choose in **Musica: Settings** |
| `musica.showBeats` | Say at the end of the line how full the measure is. On at first |
| `musica.showMistakesInText` | Write each mistake and warning at the end of its line. On at first |
| `musica.path` | Use another copy of `musica` |

## What the colours mean

The colours of VS Code's dark theme. Other themes use their own.

| Colour | Meaning | Examples |
|---|---|---|
| Purple | A block, followed by `{ }` | `composition`, `part`, `measure` |
| Blue | A setting, or a word that joins things | `tempo`, `meter`, `each`, `then` |
| Bright blue | A note, a drum or a rest | `C4`, `F#5`, `snare`, `rest` |
| Teal | How long | `half`, `quarter.`, `q` |
| Gold | How loud, and the pedal | `p`, `mf`, `cresc`, `pedal` |
| Yellow | How to play it, or a name you gave | `staccato`, `trill` |
| Light blue | Who plays | `vi.` |
| Pale green | A number or a distance | `4/4`, `80%`, `perfectFifth` |
| Orange | Text, or one of a few choices | `"Violin I"`, `minor`, `left` |
| Green | A comment | `// first theme` |

If something does not work, run `Musica: Show Log`.

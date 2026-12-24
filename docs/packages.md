# Packages

A package brings instruments, sounds or patterns from another person into your piece.

## Use a package

Open a terminal in the folder of your piece, and give the address of the package:

```text
muse package add https://example.org/anna-oud-1.0.0.zip
```

Muse shows who made it and under which licence, and then the line to write in your piece:

```text
use "anna/oud"

composition Song {
    instrument Oud
    measure 1 { D3 A3 G3 half }
}
```

- `use "anna/oud"` reads the file `oud.muse` of the package. Another file in it is `use "anna/oud/scales"`.
- The package is now in the folder `packages`. It works without internet, and it goes along when you copy the folder of your piece.
- A folder or a zip file on your computer works too: `muse package add my-oud`.
- On GitHub, use the address of the zip file of a *release* or a *tag*. The zip of a branch changes with every edit, and then Muse refuses it later.

| Command | What it does |
|---|---|
| `muse package list` | Shows the packages of this piece, and whether they are complete |
| `muse package credits` | Who made them, and under which licence. Read this before you publish your music |
| `muse package fetch` | Gets every package that the piece needs |
| `muse package remove anna/oud` | Takes a package away |
| `muse package add` and a new address | Changes to another version |

### The list in muse.toml

Muse writes each package into `muse.toml`, the settings of your piece. You can also write there yourself, and then run `muse package fetch`.

```toml
[project]
name = "Evening"
version = "0.1.0"
authors = ["Ben"]
license = "CC-BY-4.0"

[packages]
"anna/oud" = { version = "1.0.0", from = "https://example.org/anna-oud-1.0.0.zip" }
"me/patterns" = { version = "0.1.0", folder = "../my-patterns" }
```

| Word | Meaning |
|---|---|
| `version` | The version that you want. It must be the one at the address |
| `from` | The address of the zip file |
| `folder` | In place of `from`: a folder on this computer, counted from the piece. For a package that you are still writing: `muse package fetch` copies it again after each change |

Only the `muse.toml` beside the piece can have this list. `muse check` tells you when the list and the folder `packages` do not agree. Playing, checking and the editor never download anything.

Muse also writes the file `muse.lock`, with a checksum of each package. Do not change it, and keep it with your piece. If you share the piece without the big folder `packages`, others run `muse package fetch` and get exactly the same packages. If a package was changed at its address, Muse refuses it.

Do not change files inside `packages`. If you did, Muse notices, and does not delete your work. To change an instrument, write your own with `like`: see [making instruments](making-instruments.md).

## Make a package

**1. Start it.**

```text
muse package new my-oud
```

This makes a folder that works at once, with an instrument, a pattern and an example. Change what you like. Music files belong at the top, sounds in a folder. The file with the name of the package is the one that others get with the short name.

```text
my-oud/
├── package.toml
├── oud.muse          for a package called anna/oud
├── example.muse
├── README.md
├── LICENSE
└── sounds/
    ├── oud.sfz
    └── oud-d3.wav
```

**2. Fill in `package.toml`.** Write your own name in place of `me`.

```toml
name = "anna/oud"            # your name, then the name of the package
version = "1.0.0"
about = "An oud with six courses"
authors = ["Anna"]
license = "CC0-1.0"          # for the music and the texts
page = "https://example.org/oud"

[[recordings]]               # one part for each source of recordings
in = "sounds"                # a folder, a file, or "." for everything
author = "Ben"
license = "CC-BY-4.0"
page = "https://example.org/ben"
```

`about` and `page` can be left out. The rest is needed, and every recording needs its author and licence.

**3. Try it in a piece.** Go to the folder of the piece and run `muse package add ../my-oud`. After each change, run `muse package fetch`.

**4. Check and pack it.** Muse looks for mistakes, missing sounds and missing licences.

```text
muse package check my-oud
muse package pack my-oud
```

**5. Put the zip file on the web,** for example in a GitHub release. Share its address.

## Rules

- Share only what you may share. A recording that you found on the internet usually belongs to someone. `CC0-1.0` and `CC-BY-4.0` are good licences for sounds. Licences with `NC` do not allow others to sell their music.
- Never change a zip file that you shared. Give the new one a higher version: the last number for a correction, the middle one for something new, and the first one if existing music sounds different.
- A package has only `.muse` `.sfz` `.toml` `.txt` `.md` files, a `LICENSE`, and recordings: `.wav` `.flac` `.ogg` `.aif` `.aiff` `.mp3` `.sf2` `.sf3`. Everything else is left out, above all programs.
- A package cannot use other packages. Put what it needs inside.
- At most 2 GB to download, 4 GB after unpacking, and 20,000 files.
- If someone shares your recordings without permission, write to the owner of the web site. Muse does not store packages.

# Packages

A package brings instruments, sounds or patterns from another person into your piece.

## Use a package

Open a terminal in the folder of your piece, and give the address of the package:

```text
muse package add https://example.org/anna-oud-1.0.0.zip
```

Muse shows who made it and under which licence, and then the line to write in your piece:

```text
use "packages/anna/oud/oud"

composition Song {
    instrument Oud
    measure 1 { D3 A3 G3 half }
}
```

- The package is now in the folder `packages`. It works without internet, and it goes along when you copy the folder of your piece.
- A folder or a zip file on your computer works too: `muse package add my-oud`.
- On GitHub, use the address of the zip file of a *release* or a *tag*. The zip of a branch changes with every edit, and then Muse refuses it later.

| Command | What it does |
|---|---|
| `muse package list` | Shows the packages of this piece, and whether they are complete |
| `muse package credits` | Who made them, and under which licence. Read this before you publish your music |
| `muse package fetch` | Gets missing packages again |
| `muse package remove anna/oud` | Takes a package away |
| `muse package add` and a new address | Changes to another version |

Muse also writes the file `muse.lock`. Keep it with your piece. If you share the piece without the big folder `packages`, others run `muse package fetch` and get exactly the same packages. If a package was changed at its address, Muse refuses it.

Do not change files inside `packages`. If you did, Muse notices, and does not delete your work. To change an instrument, write your own with `like`: see [making instruments](making-instruments.md).

## Make a package

**1. Put everything into one folder.** Music files belong at the top, sounds in a folder.

```text
my-oud/
├── package.toml
├── oud.muse
└── sounds/
    ├── oud.sfz
    └── oud-d3.wav
```

**2. Write `package.toml`.**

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

**3. Pack it.** Muse looks for mistakes and missing sounds first.

```text
muse package pack my-oud
```

**4. Try it** in an empty folder: `muse package add` with the zip file, and play something.

**5. Put the zip file on the web,** for example in a GitHub release. Share its address.

## Rules

- Share only what you may share. A recording that you found on the internet usually belongs to someone. `CC0-1.0` and `CC-BY-4.0` are good licences for sounds. Licences with `NC` do not allow others to sell their music.
- Never change a zip file that you shared. Give the new one a higher version: the last number for a correction, the middle one for something new, and the first one if existing music sounds different.
- A package has only `.muse` `.sfz` `.toml` `.txt` `.md` files, a `LICENSE`, and recordings: `.wav` `.flac` `.ogg` `.aif` `.aiff` `.mp3` `.sf2` `.sf3`. Everything else is left out, above all programs.
- A package cannot use other packages. Put what it needs inside.
- At most 2 GB to download, 4 GB after unpacking, and 20,000 files.
- If someone shares your recordings without permission, write to the owner of the web site. Muse does not store packages.

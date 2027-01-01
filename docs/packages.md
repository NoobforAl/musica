# Packages

A package brings instruments, sounds or patterns from another person into your piece.

## Use a package

Open a terminal in the folder of your piece, and give the address of the package:

```text
musica package add github.com/anna/oud
```

Musica shows who made it and under which licence, and then the line to write in your piece:

```text
use "anna/oud"

composition Song {
    instrument Oud
    measure 1 { D3 A3 G3 half }
}
```

- `use "anna/oud"` reads the file `oud.muse` of the package. Another file in it is `use "anna/oud/scales"`.
- The package is now in the folder `packages`. It works without internet, and it goes along when you copy the folder of your piece.
- Musica also keeps the downloaded file in [its own folder](spec/playing.md#where-downloads-are). If another piece needs the same package, nothing is downloaded again.
- `github.com/anna/oud` gets the newest version of a project on GitHub, and `github.com/anna/oud@v1.2.0` exactly this one. Musica writes the address of that version into `muse.toml`, so everyone gets the same files.
- Any other address of a zip file works: `musica package add https://example.org/anna-oud-1.0.0.zip`.
- A folder or a zip file on your computer works too: `musica package add my-oud`.
- In VS Code, the page **Musica: Downloads** has buttons for all of this.
- A project on GitHub without a version is refused. Without one, its files change with every edit.

| Command | What it does |
|---|---|
| `musica package list` | Shows the packages of this piece, and whether they are complete |
| `musica package credits` | Who made them, and under which licence. Read this before you publish your music |
| `musica package fetch` | Gets every package that the piece needs |
| `musica package remove anna/oud` | Takes a package away |
| `musica package add` and a new address | Changes to another version |

### The list in muse.toml

Musica writes each package into `muse.toml`, the settings of your piece. You can also write there yourself, and then run `musica package fetch`.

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
| `folder` | In place of `from`: a folder on this computer, counted from the piece. For a package that you are still writing: `musica package fetch` copies it again after each change |

Only the `muse.toml` beside the piece can have this list. `musica check` tells you when the list and the folder `packages` do not agree. Playing, checking and the editor never download anything.

Musica also writes the file `muse.lock`, with a checksum of each package. Do not change it, and keep it with your piece. If you share the piece without the big folder `packages`, others run `musica package fetch` and get exactly the same packages. If a package was changed at its address, Musica refuses it.

Do not change files inside `packages`. If you did, Musica notices, and does not delete your work. To change an instrument, write your own with `like`: see [making instruments](making-instruments.md).

## Make a package

**1. Start it.**

```text
musica package new my-oud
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

**3. Try it in a piece.** Go to the folder of the piece and run `musica package add ../my-oud`. After each change, run `musica package fetch`.

**4. Check and pack it.** Musica looks for mistakes, missing sounds and missing licences.

```text
musica package check my-oud
musica package pack my-oud
```

**5. Share it.** The easy way is GitHub: put the files of the package, with `package.toml` at the top, into a public project. Give it a tag with the version, such as `v1.0.0`:

```text
git tag v1.0.0
git push origin v1.0.0
```

Now everyone can write `musica package add github.com/anna/oud`. For a new version, change `version` in `package.toml` and add a new tag. You can also put the zip file on any other web site, and share its address.

## Rules

- Share only what you may share. A recording that you found on the internet usually belongs to someone. `CC0-1.0` and `CC-BY-4.0` are good licences for sounds. Licences with `NC` do not allow others to sell their music.
- Never change a zip file that you shared. Give the new one a higher version: the last number for a correction, the middle one for something new, and the first one if existing music sounds different.
- A package has only `.muse` `.sfz` `.toml` `.txt` `.md` files, a `LICENSE`, and recordings: `.wav` `.flac` `.ogg` `.aif` `.aiff` `.mp3` `.sf2` `.sf3`. Everything else is left out, above all programs.
- A package cannot use other packages. Put what it needs inside.
- At most 2 GB to download, 4 GB after unpacking, and 20,000 files.
- If someone shares your recordings without permission, write to the owner of the web site. Musica does not store packages.

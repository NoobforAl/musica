<p align="center">
  <img src="docs/images/musica.svg" width="96" alt="">
</p>
<h1 align="center">Musica</h1>
<p align="center">Write music as text. Hear it, check it, and print it as sheet music.</p>
<p align="center">
  <a href="https://github.com/NoobforAl/musica/releases/latest"><img src="https://img.shields.io/github/v/release/NoobforAl/musica?color=555&label=release" alt="Latest release"></a>
  <a href="https://github.com/NoobforAl/musica/actions/workflows/check.yml"><img src="https://github.com/NoobforAl/musica/actions/workflows/check.yml/badge.svg?branch=main" alt="Checks"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/licence-Apache--2.0-555" alt="Licence: Apache 2.0"></a>
</p>
<p align="center">
  <a href="https://noobforal.github.io/musica/"><b>Website</b></a> ·
  <a href="https://noobforal.github.io/musica/editor.html">Try it in your browser</a> ·
  <a href="https://noobforal.github.io/musica/install.html">Install</a> ·
  <a href="https://noobforal.github.io/musica/learn.html">Learn</a> ·
  <a href="https://noobforal.github.io/musica/words.html">Words</a> ·
  <a href="https://noobforal.github.io/musica/examples.html">Examples</a>
</p>

Musica is a language for musicians, not for programmers. It uses the words you already know: `quarter`, `cresc`, `staccato`, `D minor`.

```text
use Violin as vi
use Piano as pf

composition "Evening Song" {
    key D minor
    meter 3/4
    tempo 92

    measure 1 {
        vi. mp A4 half  D5 quarter
        pf. p rest quarter  chord F4 A4 quarter  chord F4 A4 quarter
        also pf. D3 half.
    }

    measure 2 {
        vi. C5 quarter  Bb4 quarter  A4 quarter
        pf. rest quarter  chord D4 G4 quarter  chord D4 G4 quarter
        also pf. G2 half.
    }

    measure 3 {
        vi. cresc G4 half  E5 quarter
        pf. rest quarter  chord C#4 G4 quarter  chord C#4 G4 quarter
        also pf. A2 half.
    }

    measure 4 {
        vi. mf D5 half.
        pf. rest quarter  chord F4 A4 half
        also pf. D3 half.
    }
}
```

This text gives this page. On the [website](https://noobforal.github.io/musica/) you can hear music like this, and see its notes light up in the text:

<p align="center">
  <img src="docs/images/evening-song.png" width="640" alt="Sheet music for violin and piano, made from the text above">
</p>

## What it does

- **Plays** your music, with simple built-in sounds or with recorded instruments that you can download.
- **Tells you about mistakes** in plain words, and shows the corrected line.
- **Warns when nobody can play it:** a note too low for a violin, a chord too wide for one hand, no time to breathe.
- **Draws sheet music** to read and print, with tablature for guitar.
- **Saves** sound (WAV, MP3, FLAC and more), MIDI and MusicXML for MuseScore, Dorico and other programs.
- **Reads** MusicXML and MIDI, and guesses the notes of a recording.
- **Helps in VS Code** while you write: suggestions, explanations, and the paper beside the text.

## Install

| | Download | What to do |
|---|---|---|
| **Windows** | [Installer](https://github.com/NoobforAl/musica/releases/latest/download/musica-windows-setup.exe) | Run it, and choose: for all users, or only for you. Only *all users* needs an administrator |
| **Windows, without installing** | [Zip file](https://github.com/NoobforAl/musica/releases/latest/download/musica-windows-amd64.zip) | Unpack it, and open a terminal in the folder |
| **Linux** | [tar.gz file](https://github.com/NoobforAl/musica/releases/latest/download/musica-linux-amd64.tar.gz) | Unpack it. Made for Ubuntu 24.04 or newer systems |
| **VS Code** | For [Windows](https://github.com/NoobforAl/musica/releases/latest/download/musica-vscode-windows.vsix) or [Linux](https://github.com/NoobforAl/musica/releases/latest/download/musica-vscode-linux.vsix) | In VS Code: Extensions, the menu `…`, *Install from VSIX* |

The VS Code extension brings everything it needs, so it is enough alone. There is no download for macOS yet.

Windows may say that it does not know the program, because it is not signed. Choose *More info*, then *Run anyway*. The file `SHA256SUMS.txt` of each [release](https://github.com/NoobforAl/musica/releases) lets you check a download.

## First steps

After the Windows installer, open a terminal and write:

```sh
musica init my-song              # makes a folder with a small piece
musica play my-song/song.muse    # plays it
musica score my-song/song.muse   # writes the sheet music
musica help                      # shows everything else
```

- **From the zip or tar.gz file:** open the terminal in the unpacked folder, and write `.\musica` on Windows or `./musica` on Linux in place of `musica`.
- **With only the extension:** in VS Code press Ctrl+Shift+P, choose `Musica: New Piece`, and press F5 to hear it.

Go on with the [tutorial](docs/tutorial.md) and the [examples](examples/README.md). You can also [make your own instrument](docs/making-instruments.md), or [share one](docs/packages.md).

Musica is young. The language can still change, and your opinion helps: [write what is missing or wrong](https://github.com/NoobforAl/musica/issues/new/choose).

## Build it yourself

Needs Go 1.27+. The audio engine also needs CMake 3.28+, Ninja and a C++20 compiler. Every package used is listed in [docs/dependencies.md](docs/dependencies.md).

```sh
make build   # the musica command, the audio engine and the VS Code extension
make test    # all tests
make lint    # check all code, changing nothing
make fix     # fix and format all code, then report what is left
```

Add `-go` or `-cpp` for one language, such as `make test-go`. The VS Code extension needs Node.js 24.5+; use `make build-vscode`, `make test-vscode`, `make lint-vscode` and `make fix-vscode`; its linter, Biome, is installed for you. `make test-vscode-app` also tries it in a real VS Code window. The first C++ build downloads its libraries and takes several minutes, mostly for Verovio, which draws the sheet music.

`lint` and `fix` also need [golangci-lint](https://golangci-lint.run) 2, clang-format and clang-tidy. On Windows, the engine is built with Clang.

### Folders

| Folder | Contents |
|---|---|
| `cmd/musica` | Command-line tool |
| `internal` | Compiler, analysis and exporters (Go) |
| `engine` | Audio engine (C++) |
| `editors/vscode` | VS Code extension |
| `schema` | Data format shared by Go and C++ |
| `examples` | Example music |
| `testdata` | Test inputs and expected results |
| `docs` | Language, tutorial and design |
| `site`, `tools/site` | The website, which is made from `docs` |
| `editors/web`, `cmd/musica-web` | The editor on the website: Musica without its audio engine, in the browser |

## Licence

Musica is open source under [Apache-2.0](LICENSE). Everyone may use it, change it and build it into any product, also a commercial one. If you pass Musica on, keep the licence and its notices with it.

**The music you write is yours.** Two things have licences of their own:

- **Recorded instruments** are downloaded separately. Some, under CC BY, ask you to name their authors when you publish the sound. `musica sounds` shows the licence of each.
- **The model for `musica compare`** is downloaded only if you ask for it. `musica models` shows its author and licence.
- **Programs from others** that come with the finished packages, such as FFmpeg and Verovio (LGPL), keep their licences. They are listed in [docs/dependencies.md](docs/dependencies.md).

**There is no warranty.** Musica comes as it is, and you use it at your own risk. The [licence](LICENSE) says this in full.

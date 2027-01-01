# Install Musica

Musica is free, and it works without an account. Choose one way. You can add the others later.

**Only want to try it?** The [editor in your browser](https://noobforal.github.io/musica/editor.html) needs no installation. It checks your music, prints it and plays the notes with simple sounds. The audio engine and the recorded instruments come only with the ways below.

## VS Code

The easiest way to write music. The extension brings everything it needs, so you install nothing else.

1. Install [VS Code](https://code.visualstudio.com), if you do not have it. It is a free editor.
2. Download the extension for [Windows](https://github.com/NoobforAl/musica/releases/latest/download/musica-vscode-windows.vsix) or [Linux](https://github.com/NoobforAl/musica/releases/latest/download/musica-vscode-linux.vsix).
3. In VS Code open *Extensions*, then the menu `…`, then *Install from VSIX*. Choose the file.
4. Press Ctrl+Shift+P, choose `Musica: New Piece`, and press F5 to hear it.

The [guide to VS Code](../editors/vscode/README.md) shows what else it can do.

## Windows

1. Download the [installer](https://github.com/NoobforAl/musica/releases/latest/download/musica-windows-setup.exe) and run it.
2. Choose if it is for all users, or only for you. Only *all users* needs an administrator.
3. Open a **new** terminal and write:

```sh
musica version
```

**Windows may warn you** that it does not know the program. The reason is that Musica has no paid signature. Choose *More info*, then *Run anyway*. Do this only if the file comes from the address above.

Without installing: unpack the [zip file](https://github.com/NoobforAl/musica/releases/latest/download/musica-windows-amd64.zip), open a terminal in that folder, and write `.\musica` in place of `musica`.

## Linux

Made for Ubuntu 24.04 and newer systems. Download the [tar.gz file](https://github.com/NoobforAl/musica/releases/latest/download/musica-linux-amd64.tar.gz), and write:

```sh
tar -xzf musica-linux-amd64.tar.gz
cd musica-linux-amd64
./musica version
```

## macOS

There is no download for macOS yet. If you can build programs, the [project page](../README.md#build-it-yourself) says how to try it. Nobody has tested that.

## Your first sound

```sh
musica init my-song              # makes a folder with a small piece
musica play my-song/song.muse    # plays it
```

Now [learn to write your own](tutorial.md).

## Better sounds

Musica has simple sounds of its own. Recorded instruments sound much better, and you choose which ones you want:

```sh
musica sounds get Piano Violin       # only these two
musica sounds get my-song/song.muse  # only what this piece needs
musica sounds get all                # everything, about 4 GB
```

In VS Code, use `Musica: Downloads`. Nothing is downloaded before you ask for it.

## Where your files are

| What | Where |
|---|---|
| Your music | Where you save it. Musica never moves it |
| Recorded sounds, models and packages | The folder `musica` in your home folder, [for all your pieces](spec/playing.md#where-downloads-are) |

## Check a download

Each [release](https://github.com/NoobforAl/musica/releases/latest) has a file `SHA256SUMS.txt`. On Windows, compare its line with what this command says:

```sh
certutil -hashfile musica-windows-setup.exe SHA256
```

On Linux, write `sha256sum -c SHA256SUMS.txt --ignore-missing` in the folder with both files.

## Remove it

- **Windows:** *Settings*, *Apps*, *Installed apps*, then Musica.
- **Linux or the zip file:** delete the folder that you unpacked.
- **VS Code:** *Extensions*, then Musica, then *Uninstall*.

The recorded sounds stay, because you may want them later. To remove them too, delete the folder `musica` in your home folder. Look first that no file of your own is in it.

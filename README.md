# Musica

A text language for composing music. Early development: it plays music, checks it, draws sheet music, and saves it as sound, MIDI or MusicXML.
The language was called Muse before. Files still end in `.muse`.

New here? Start with the [tutorial](docs/tutorial.md) and the [examples](examples/README.md), or [make an instrument](docs/making-instruments.md), or [share one](docs/packages.md). See [docs/README.md](docs/README.md) for the design and roadmap.

## Build

Needs Go 1.27+. The audio engine also needs CMake 3.28+, Ninja and a C++20 compiler. Every package used is listed in [docs/dependencies.md](docs/dependencies.md).

```sh
make build   # the musica command, the audio engine and the VS Code extension
make test    # all tests
make lint    # check all code, changing nothing
make fix     # fix and format all code, then report what is left
```

Add `-go` or `-cpp` for one language, such as `make test-go`. The VS Code extension needs Node.js 24.5+; use `make build-vscode`, `make test-vscode`, `make lint-vscode` and `make fix-vscode`; its linter, Biome, is installed for you. `make test-vscode-app` also tries it in a real VS Code window. The first C++ build downloads its libraries and takes several minutes, mostly for Verovio, which draws the sheet music.

`lint` and `fix` also need [golangci-lint](https://golangci-lint.run) 2, clang-format and clang-tidy. On Windows, the engine is built with Clang.

## Layout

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

## License

Musica is open source under [Apache-2.0](LICENSE). Everyone may use it, change it and build it into any product, also a commercial one. If you pass Musica on, keep the licence and its notices with it.

**The music you write is yours.** Two things have licences of their own:

- **Recorded instruments** are downloaded separately. Some, under CC BY, ask you to name their authors when you publish the sound. `musica sounds` shows the licence of each.
- **Programs from others** that come with the finished packages, such as FFmpeg and Verovio (LGPL), keep their licences. They are listed in [docs/dependencies.md](docs/dependencies.md).

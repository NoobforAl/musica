# Muse

A text language for composing music. Early development: it plays music, checks it, and saves it as sound or MIDI.
"Muse" is a working title and will change.

New here? Start with the [tutorial](docs/tutorial.md) and the [examples](examples/README.md). See [docs/README.md](docs/README.md) for the design and roadmap.

## Build

Needs Go 1.27+. The audio engine also needs CMake 3.28+, Ninja and a C++20 compiler. Every package used is listed in [docs/dependencies.md](docs/dependencies.md).

```sh
go test ./...
go run ./cmd/muse version

cmake -S engine -B engine/build/release -G Ninja -DCMAKE_BUILD_TYPE=Release
ninja -C engine/build/release
```

## Layout

| Folder | Contents |
|---|---|
| `cmd/muse` | Command-line tool |
| `internal` | Compiler, analysis and exporters (Go) |
| `engine` | Audio engine (C++) |
| `schema` | Data format shared by Go and C++ |
| `examples` | Example music |
| `testdata` | Test inputs and expected results |
| `docs` | Design and phase plans |

## License

[Apache-2.0](LICENSE)

# Muse

A text language for composing music. Early development: nothing plays yet.
"Muse" is a working title and will change.

See [docs/README.md](docs/README.md) for the design and roadmap.

## Build

Needs Go 1.27+. The audio engine also needs CMake 3.24+ and a C++20 compiler.

```sh
go test ./...
go run ./cmd/muse version

cmake -S engine -B engine/build
cmake --build engine/build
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

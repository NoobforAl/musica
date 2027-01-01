# Helping with Musica

You do not need to be a programmer. The most useful help is to write music, and to [tell what was hard](https://github.com/NoobforAl/musica/issues/new/choose).

## Changing the code

1. Build it as the [README](README.md#build-it-yourself) says.
2. Run `make fix` and `make test` before a pull request. GitHub runs the same linters first, and the tests only when they find nothing.
3. Keep a pull request to one subject, and add a test for what you change.

A few rules of the project:

- Words come from musicians, not from programming. There are few signs, and never `|`.
- A message says what is wrong in plain words, and shows the corrected line.
- The same music always gives the same result.
- Comments in the code are in English.
- Sounds and music in this project must be free for every use: CC0, CC BY or public domain.

What you send is under the [Apache License 2.0](LICENSE), like the rest.

## Changing the website

The [website](https://noobforal.github.io/musica/) is made from the documents, so change the document: `docs/install.md`, `docs/tutorial.md`, `docs/spec/help.md` for the words, `docs/spec/messages.md` for the messages, and so on. `make site` makes the pages in `dist/site`, and `make site-show` opens them. After each change on `main`, GitHub publishes them.

How the pages look is in `site/style.css`. The icons are in `site/icons.svg`, and `tools/site/icons.go` says which title gets which icon. The pieces that people can hear are in `site/pieces.toml`. If you change one of them, run `make site-music`; it needs the audio engine and the recorded sounds.

The editor in the browser is in `editors/web`. It needs [Node.js](https://nodejs.org). `make site-show` builds everything and opens it, and `make test-web lint-web` checks it. Musica itself runs there as WebAssembly, from `cmd/musica-web`, so a change in the language arrives by itself.

## A new version

The VS Code extension has a version of its own. If it changed, raise it in `editors/vscode/package.json` first, because VS Code offers an update only for a higher number.

A tag starts the release. GitHub then runs the linters, the tests and the builds, and publishes the downloads:

```sh
git tag v0.1.0
git push origin v0.1.0
```

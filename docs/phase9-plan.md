# Phase 9: Package Ecosystem

| | |
|---|---|
| **Complexity** | High |
| **Relative effort** | 2 to 3 |
| **Depends on** | Phase 5 |
| **Unlocks** | Community content |

## Objective

Let people share instruments, sounds and patterns safely and reproducibly.

## Scope

Remote packages with a static public index first. A hosted service only if usage justifies it. See the [package design](design/05-instruments-packages.md).

## Features

- Package layout and manifest (`package.toml`, with a licence and a sum for each file), moved here from phase 5. Until then, a folder with a `.muse` file and its sounds can be copied into a piece: `use "folder/file"`.
- `muse package add`, `remove`, `update`, `fetch`, `list`, `licenses`, `publish`.
- `muse.lock` with exact versions and SHA-256.
- Sounds downloaded separately, per instrument, with the size shown first.
- One shared cache; offline use after fetching.
- Licence reports and a credits list.
- Signatures.

## Technical tasks

| # | Task | Needs |
|---|---|---|
| 1 | Finalise the package manifest and naming rules | |
| 2 | Minimal version selection and lockfile | 1 |
| 3 | Shared content-addressed cache | |
| 4 | Safe archive extraction with limits | 3 |
| 5 | Downloads over HTTPS and OCI, with resume | 3 |
| 6 | Static index, reviewed through pull requests | 1 |
| 7 | Publishing checks: licence, size, names, contents | 6 |
| 8 | Signing and verification | 6 |
| 9 | Licence and credits reports | 1 |
| 10 | Publish the official library as ordinary packages | 2, 5, 6 |

Code goes in `internal/pkgmgr` and `internal/project`.

## Architectural decisions

- Packages contain data only, with no scripts or programs.
- Metadata and audio are separate downloads.
- Published versions never change. A faulty version is marked as withdrawn, not deleted.
- A licence is required for definitions and for every asset.
- Checking and linting never download audio.

## Recommended libraries

`oras-go` v3 (Apache-2.0), `sigstore-go` (Apache-2.0), a maintained Zstandard library, Go's standard hashing.

## Deliverables

- Package commands and a public index.
- Publishing guide and content policy, including takedown requests.
- Official packages.

## Testing strategy

- A local fake registry with slow, broken and tampered downloads.
- The same lockfile gives the same files on every platform.
- Malicious archives: path escapes, links, extreme compression.
- Interrupted downloads and two processes sharing the cache.
- Version selection compared with worked examples.

## Acceptance and exit criteria

- [ ] A project builds identically on a clean machine from its lockfile.
- [ ] A changed file is rejected with a clear message.
- [ ] All malicious archives in the test set are rejected.
- [ ] A project works offline after `fetch`.
- [ ] Someone outside the team publishes a package using only the guide.
- [ ] A package without licence information cannot be published.

## Milestones

1. Lockfile with local packages. 2. Remote download. 3. Public index. 4. Official library published. 5. Signatures.

## Risks

| Risk | Response |
|---|---|
| Hosting costs for large audio | Authors host files; the index stores hashes |
| Copyrighted samples uploaded | Licence rules, review and a takedown process |
| Misleading package names | Owner prefixes and reserved names |
| Few contributors | Publish good official packages first; delay the hosted service |
| Hosted files disappear | Hashes allow mirrors |

## Parallel work

Cache and downloads (3 to 5) are separate from the index and publishing (6, 7).

## Deferred

Hosted search site, user accounts, ratings, paid packages, private registries.

# AGENTS.md — Coding Agent Guide for `go-rmscene`

`go-rmscene` is a **pure-Go, zero-dependency** library and CLI (`cmd/rmscene`) for reading and writing reMarkable `.rm` v6 (CRDT scene graph) files, reading legacy `.rm` v5 files, performing bidirectional Markdown ↔ `.rm` conversion, safely merging named layers (`UpsertLayer` / `RemoveLayer`, strokes + positioned `0x0E`/`0x0F` PNG cards), and rendering standalone SVG.

## Architectural Boundary

- **`go-rmscene` (`rmscene`):** Owns single-page `.rm` v5/v6 binary codecs, CRDT sequences, typed text/highlights, Markdown ↔ `.rm`, named-layer merge primitives, and SVG rendering.
- **`../remarkable` (`remtool` / `rem-bridge`):** Owns tablet SSH/rsync mirroring, xochitl `.metadata`/`.content` trees, `.rmdoc` notebook packaging, SQLite catalogs, Typst PDF rendering, and live tablet push. When `rem-bridge` merges `0x0E`/`0x0F` image cards via `rmscene.UpsertLayer`, `go-rmscene` writes the `.rm` placement metadata while `rem-bridge` writes the backing PNG files into `<docUUID>/<pageUUID>/<filename>`.

See [`docs/explanation/rmscene-vs-remtool.md`](docs/explanation/rmscene-vs-remtool.md) for the full comparison matrix.

## Non-Negotiable Invariants

1. **Zero external dependencies:** `go.mod` must remain Go stdlib-only (`0` direct or indirect dependencies).
2. **Never commit `.rm` binary fixtures or private tablet data:** `testdata/corpus/` is gitignored. Use `make fetch-corpus` to download the 34 pinned MIT public fixtures (`scripts/fetch-corpus.sh`), or point `RMS_CORPUS_DIR` at `../remarkable/cache/xochitl` or `../remarkable/cache/fixtures/...`.
3. **Lossless preservation on write/merge paths:** `WriteBlocks`, `UpsertLayer`, and `RemoveLayer` must preserve `UnreadableBlock` entries with their original `(MinVersion, CurrentVersion)`, unread `ExtraData`, `SceneInfo.CurrentLayer`, user-owned `0x0E` images, PDF highlights (`0x03`), and Layer 1 handwriting.
4. **Go readability standards:** Follow `gofmt -s`, short 1–2 letter receiver names, early-return error flow, `%q` for quoted strings, and diagnostic test failures naming the function under test and its inputs.

## Issue Tracking (`bd`)

Tasks for `go-rmscene` are tracked in `../remarkable/.beads/` under assignee **`agents:rm:go-rmscene`**:

```bash
cd ../remarkable
bd list --assignee agents:rm:go-rmscene
BD_ACTOR=agents:rm:go-rmscene bd update <id> --status in_progress
BD_ACTOR=agents:rm:go-rmscene bd close <id> --reason "..."
```

Hand off device/packaging/push follow-ups to **`agents:rm:rmtool`**.

## Verification Before Committing

```bash
gofmt -s -w .
go vet ./...
go test -race -count=1 ./...
golangci-lint run ./...
govulncheck ./...
make build

# Reproducible public corpus sweep (34 pinned MIT fixtures incl. Image_v3.28.rm)
make fetch-corpus
make test-corpus

# Optional live mirror sweep for parser/writer changes (435+ real firmware 3.29 v6 pages)
RMS_CORPUS_DIR=../remarkable/cache/xochitl go test -v -run 'TestCorpus|TestWriteBlocks_CorpusRoundTrip' .
```

## Releases & Homebrew

Pushing a semver tag (`git tag -a vX.Y.Z -m "vX.Y.Z" && git push origin main vX.Y.Z`) triggers `.github/workflows/release.yml` to publish multi-platform archives and `checksums.txt`. Update `CHANGELOG.md` beforehand, and bump `Formula/rmscene.rb` in `ghchinoy/homebrew-tap` when CLI behavior changes.

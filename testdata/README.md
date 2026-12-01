# Stress-Test Corpus & Benchmarks (`testdata/`)

Binary `.rm` test fixtures are **not** committed to git history (`testdata/corpus/` is gitignored). Instead, use the reproducible fetch script to pull pinned, MIT-licensed community fixtures from [`ricklupton/rmscene`](https://github.com/ricklupton/rmscene) (including PR `#54`'s firmware 3.28 `Image_v3.28.rm`) and [`ricklupton/rmc`](https://github.com/ricklupton/rmc):

```bash
# 1. Fetch 34 pinned public .rm fixtures into testdata/corpus/
make fetch-corpus

# 2. Run the corpus sweep (read, Markdown, SVG, WriteBlocks round-trip, and UpsertLayer)
make test-corpus

# 3. Run throughput benchmarks (read, write, SVG render, Markdown round-trip, UpsertLayer)
make bench

# 4. Run Go native fuzzing (seeded with testdata/corpus/ when present)
make fuzz
```

You can also point `RMS_CORPUS_DIR` at your own local reMarkable mirror (e.g., from `remtool mirror`):

```bash
RMS_CORPUS_DIR=../remarkable/cache/xochitl go test -v -run 'TestCorpus|TestWriteBlocks_CorpusRoundTrip' .
```

## Reference Results (`v0.4.0`, 2026-12-01)

Measured on **Apple M5 (`darwin/arm64`)**, Go `1.27.4`, against the 34 pinned public fixtures (`scripts/fetch-corpus.sh`):

### Public Corpus Sweep (`make test-corpus`)

| Metric | Value |
| :--- | :--- |
| Total `.rm` files | `34` (`v6=34`, `1,780` blocks) |
| Parse / SVG / Unreadable errors | `0` / `0` / `0` |
| Firmware 3.27+ `SceneInfo` hits | `2` (`0` unread `ExtraData`) |
| Firmware 3.28 image blocks (`0x0E`/`0x0F`) | `4` (`Image_v3.28.rm`) |
| Typed-text pages formatted to Markdown | `15` |
| `WriteBlocks` + `UpsertLayer` round-trip mismatches | `0` / `34` (`1` image round-tripped, `0.03s`) |

### Throughput Benchmarks (`make bench`)

| Benchmark | Time / op | Throughput | Allocations |
| :--- | :--- | :--- | :--- |
| `BenchmarkCorpusReadTree-10` (34 files) | `3.21 ms/op` | `243.78 MB/s` (~10,600 pages/s) | `2.85 MB/op` (`315,556` allocs) |
| `BenchmarkCorpusWriteBlocks-10` (34 files) | `2.64 ms/op` | `295.89 MB/s` (~12,900 pages/s) | `4.33 MB/op` (`322,223` allocs) |
| `BenchmarkCorpusRenderSVG-10` (34 files) | `5.16 ms/op` | ~6,590 pages/s | `4.08 MB/op` (`147,749` allocs) |
| `BenchmarkMarkdownRoundTrip-10` | `89.2 µs/op` | ~11,200 round-trips/s | `214 KB/op` (`3,581` allocs) |
| `BenchmarkUpsertLayer-10` (`UpsertLayer` + `WriteBlocks`) | `122.2 µs/op` | ~8,180 upserts/s | `227 KB/op` (`15,397` allocs) |

### Native Fuzzing (`5s` sanity pass)

- `FuzzReadTree` (seeded with public `.rm` corpus): `1,181` executions, `0` crashes/panics
- `FuzzParseMarkdown`: `46,594` executions (`46` new coverage paths), `0` crashes/panics

# Stress-Test Corpus & Benchmarks (`testdata/`)

Binary `.rm` test fixtures are **not** committed to git history (`testdata/corpus/` is gitignored). Instead, use the reproducible fetch script to pull pinned, MIT-licensed community fixtures from [`ricklupton/rmscene`](https://github.com/ricklupton/rmscene) (including PR `#54`'s firmware 3.28 `Image_v3.28.rm`) and [`ricklupton/rmc`](https://github.com/ricklupton/rmc):

```bash
# 1. Fetch 34 pinned public .rm fixtures into testdata/corpus/
make fetch-corpus

# 2. Run the corpus sweep (parsing, summarization, Markdown, and SVG rendering)
make test-corpus

# 3. Run throughput benchmarks (read, SVG render, Markdown round-trip)
make bench

# 4. Run Go native fuzzing (seeded with testdata/corpus/ when present)
make fuzz
```

You can also point `RMS_CORPUS_DIR` at your own local reMarkable mirror (e.g., from `remtool mirror`):

```bash
RMS_CORPUS_DIR=../remarkable/cache/xochitl go test -v -run TestCorpus .
```

## Reference Results (`v0.3.0`, 2026-11-29)

Measured on **Apple M5 (`darwin/arm64`)**, Go `1.27.4`, against the 34 pinned public fixtures (`scripts/fetch-corpus.sh`):

### Public Corpus Sweep (`make test-corpus`)

| Metric | Value |
| :--- | :--- |
| Total `.rm` files | `34` (`v6=34`, `1,780` blocks) |
| Parse / SVG / Unreadable errors | `0` / `0` / `0` |
| Firmware 3.27+ `SceneInfo` hits | `2` (`0` unread `ExtraData`) |
| Firmware 3.28 image blocks (`0x0E`/`0x0F`) | `4` (`Image_v3.28.rm`) |
| Typed-text pages formatted to Markdown | `15` |
| Total sweep wall time | `0.03s` |

### Throughput Benchmarks (`make bench`)

| Benchmark | Time / op | Throughput | Allocations |
| :--- | :--- | :--- | :--- |
| `BenchmarkCorpusReadTree-10` (34 files) | `3.30 ms/op` | `236.86 MB/s` (~10,300 pages/s) | `2.85 MB/op` (`315,556` allocs) |
| `BenchmarkCorpusRenderSVG-10` (34 files) | `5.11 ms/op` | ~6,650 pages/s | `4.08 MB/op` (`147,749` allocs) |
| `BenchmarkMarkdownRoundTrip-10` | `88.4 µs/op` | ~11,300 round-trips/s | `214 KB/op` (`3,581` allocs) |

### Native Fuzzing (`5s` sanity pass)

- `FuzzReadTree` (seeded with public `.rm` corpus): `1,181` executions, `0` crashes/panics
- `FuzzParseMarkdown`: `46,594` executions (`46` new coverage paths), `0` crashes/panics

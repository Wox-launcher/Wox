# Scoring scattered matches in short Unicode names

**Decision.** Keep one record per query prefix. Each record stores the last
endpoint for consecutive matches and the best score adjusted for a future
gap. The scorer visits at most one state per query rune per text rune.
It used to scan all earlier positions for each possible match. Reject misses
without borrowing an index buffer that only the long-text heuristic needs.

**Setup.** WIN-R53600-01, desktop Ryzen 5 3600, 32 GiB, Windows 11 Pro
26300 amd64, AC, 1920 × 1080 at 143 Hz. Go 1.26.12, standard test build.
Compare `3502a1e9bfe8` with this change. Both builds use the same
[synthetic fixtures](../util/fuzzymatch/unicode_alignment_test.go).
Each timed operation calls `FuzzyMatchPattern` for one candidate with a
prepared query and pinyin enabled. No index, UI or disk access is timed.

**Reproduce.** From `wox.core`, build once per revision, using the same
test files on both. Run the binaries from `util/fuzzymatch`.

```sh
go test -c -o matcher.test ./util/fuzzymatch
(cd util/fuzzymatch && ../../matcher.test -test.run='^$' -test.bench='^BenchmarkFuzzyMatchUnicodeAlignment$' -test.benchmem -test.benchtime=200ms -test.cpu=1)
```

Discard one warm-up per build. Alternate the order of the two binaries
for ten pairs. Times are medians in ns/op with the minimum and maximum
in brackets. All cases reported zero allocations per operation.

| Case | Before | After | Faster pairs |
| --- | ---: | ---: | ---: |
| Short | 448.3 [389.9, 499.1] | 363.15 [320.9, 446.4] | 9/10 |
| Accents | 1081 [944.2, 1341] | 865.4 [806.6, 1254] | 10/10 |
| Han | 709.15 [627.9, 1504] | 624.6 [539.4, 846.8] | 10/10 |
| Sparse | 1554 [1346, 1876] | 823.95 [753.1, 1130] | 10/10 |
| Repeated | 15387.5 [14121, 19216] | 3270 [2654, 3494] | 10/10 |
| Miss | 589.3 [508.8, 819] | 572.8 [495.2, 691.3] | 6/10 |
| Contiguous | 563.9 [515.6, 1098] | 566.3 [530.6, 732.4] | 2/10 |
| ASCII | 383.05 [336.9, 526.6] | 394.45 [330.7, 616.2] | 6/10 |

**Tradeoffs.** Repeated and Sparse exercise the 64-rune text and 8-rune
query limits. Neither represents typical launcher traffic. Short and Accents
use Czech names. Han matches literal characters. Miss, Contiguous and ASCII
are controls. Their medians changed by about 3% or less in either direction. These measurements do not establish end-to-end search latency.

An earlier two-row version reduced the repeated-letter cost but spent
extra work on sparse matches. Bounding the rows helped sparse matches.
A busy-host run varied widely even on the controls. The prefix version
used less state and took less time on all five isolated alignment cases
in a local comparison. With the old index buffer, Miss still took 512
vs 480 ns/op and 552 vs 510 ns/op in two separate comparisons. The
first of those runs gave the 13.12 µs baseline for Repeated in #4949. The final
version checks for a subsequence directly before scoring short inputs.

**Correctness.** The [exhaustive recurrence](../util/fuzzymatch/query_bound_test.go)
checks both scoring paths. The Unicode test covers 5,000 seeded inputs
and explicit boundary cases. A separate local comparison found identical
results on 20,000 synthetic pairs with pinyin on and off across five calls
per pair, including cutoffs at and above the full score.

**Next check.** Replay a mixed index on the same host to measure how often
short scattered matches contribute to query latency.

# Copied accents can lose matches

**Decision.** Compose only Latin accent pairs that Wox already folds. A
synthetic decomposed query for Česká pošta missed its precomposed name
entirely. In reverse it scored 97 instead of 200. The scorer now returns
the same exact score for both. Across five names in three forms each,
23 of 45 name/query combinations had mismatches on the base, zero after.

**Setup.** WIN-R53600-01, Ryzen 5 3600, 32 GiB, Windows 11 Pro 26300 amd64,
AC, 1920 × 1080 at 143 Hz. Go 1.26.12, standard test build. Compare
`3502a1e9bfe8` with this change. Each operation scores one synthetic name
with a prepared query and pinyin enabled. No index or UI is involved.

**Reproduce.** Copy just [BenchmarkAccentSearch](../util/fuzzymatch/accent_test.go)
to a test file in the original package. From `wox.core`, build one test
binary for each version, then run each from `util/fuzzymatch`.

```sh
go test -c -o matcher.test ./util/fuzzymatch
(cd util/fuzzymatch && ../../matcher.test -test.run='^$' -test.bench='^BenchmarkAccentSearch$' -test.benchmem -test.benchtime=140ms -test.cpu=1)
```

**Evidence.** After one warm-up per binary, alternate the order for eight
pairs. The table shows median ns/op [min, max]. All six fixtures reported
zero allocations/op. Whole-string NFC conversion in an early experiment
cost 616 B and three allocations per decomposed name.

| Case | Base | Change | Faster pairs |
| --- | ---: | ---: | ---: |
| ASCII | 47.67 [25.43, 475.7] | 40.19 [25.98, 151.7] | 4/8 |
| Precomposed | 437.9 [243.7, 1540] | 411.05 [258.4, 921] | 5/8 |
| Decomposed | 1641.5 [855.4, 31326] | 396.85 [214.1, 1080] | 8/8 |
| CopiedQuery | 550.75 [241.2, 10858] | 442.1 [261, 1186] | 6/8 |
| Miss | 950 [474.8, 20150] | 931.7 [515.3, 1545] | 4/8 |
| Pinyin | 982.75 [613, 12229] | 900.2 [587.2, 2049] | 5/8 |

**Limits.** Host load varied substantially. Treat these numbers as a check
on allocation and the cost of entering scattered scoring for an exact match.
They do not establish a typical speedup. CopiedQuery previously returned a
miss. Building the accent table at package initialization is outside the timer.

**Next check.** Replay a mixed directory index on an idle host before
drawing conclusions about search latency.
